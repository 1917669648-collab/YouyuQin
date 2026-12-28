package main

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
)

const hearMS = 12000

type strikePoint struct {
	ms, k  int
	weight float64
}
type duetSong struct {
	item song
	hits []strikePoint
}
type duetFit struct {
	index, offset, rate int
	quality             float64
}

func indexSong(s Score) []strikePoint {
	var hits []strikePoint
	for _, e := range s.Events {
		if e.Down {
			for _, k := range e.Key {
				if j := strings.IndexRune(keys, k); j >= 0 {
					hits = append(hits, strikePoint{int(e.At.Milliseconds()), j, 1})
				}
			}
		}
	}
	return hits
}

// Positive spectral change in the 21 natural-note bands, in 20 ms steps.
// Keep attacks instead of counting a sustained note on every frame.
func hearNotes(samples []int16) []strikePoint {
	const hop = 882
	const n = 1103
	var coeff [21]float64
	for k := range coeff {
		semi := 12*(k/7) + [...]int{0, 2, 4, 5, 7, 9, 11}[k%7]
		hz := 130.81278 * math.Exp2(float64(semi)/12)
		coeff[k] = 2 * math.Cos(2*math.Pi*hz/11025)
	}
	var window, buf [n]float64
	for j := range window {
		window[j] = .5 - .5*math.Cos(2*math.Pi*float64(j)/(n-1))
	}
	var prev [21]float64
	var peaks []strikePoint
	var high float64
	for p := 0; p+4*n <= len(samples); p += hop {
		for j, w := range window {
			b := samples[p+4*j:][:4]
			buf[j] = w * (float64(b[0]) + float64(b[1]) + float64(b[2]) + float64(b[3])) / 4
		}
		for k, c := range coeff {
			a, b := 0., 0.
			for _, x := range buf {
				a, b = x+c*a-b, a
			}
			level := math.Sqrt(max(0, a*a+b*b-c*a*b)) / n
			diff := level - prev[k]
			prev[k] = level
			if p != 0 && diff > 1.5 && diff > level*.18 {
				peaks = append(peaks, strikePoint{p/hop*20 + 25, k, diff})
				high = max(high, diff)
			}
		}
	}
	sort.Slice(peaks, func(i, j int) bool { return peaks[i].weight > peaks[j].weight })
	var out []strikePoint
	for _, v := range peaks {
		if v.weight < high*.055 || len(out) >= 50 {
			break
		}
		reject := false
		for _, q := range out {
			gap := absMS(v.ms - q.ms)
			if (v.k == q.k && gap < 110) || (gap < 55 && (absMS(v.k-q.k) <= 1 || v.weight < q.weight*.38)) {
				reject = true
				break
			}
		}
		if !reject {
			v.weight = math.Sqrt(v.weight / high)
			out = append(out, v)
		}
	}
	return out
}
func absMS(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// For each tempo, vote for the score offset with matching pitch attacks.
// Refine the best distinct locations against the original millisecond times.
func fitDuet(ctx context.Context, lib []duetSong, obs []strikePoint) (duetFit, error) {
	return fitPreferred(ctx, lib, obs, -1)
}

// Remove only trailing arrangement labels. The library and filenames stay intact.
func duetTitle(item song) string {
	name := strings.ToLower(songTitle(item))
	for _, p := range [][2]string{{"（", "）"}, {"(", ")"}, {"【", "】"}, {"[", "]"}} {
		if i := strings.LastIndex(name, p[0]); i > 0 && strings.HasSuffix(name, p[1]) {
			suffix := name[i:]
			for _, label := range []string{"版", "适配", "转谱", "编配", "改编", "移调", "电脑", "手机", "原琴"} {
				if strings.Contains(suffix, label) {
					return strings.TrimSpace(name[:i])
				}
			}
		}
	}
	return name
}
func fitPreferred(ctx context.Context, lib []duetSong, obs []strikePoint, preferred int) (duetFit, error) {
	return fitSequence(ctx, lib, obs, preferred, nil, 0)
}

var errDuetRepeat = errors.New("同一份谱有重复段落，请换一段")
var errDuetConflict = errors.New("不同曲名的谱都很接近，请换一段")

// On ambiguous matches the two recordings have separate time origins.
// Require both windows to agree at the observed distance, including the gap
// while the first comparison ran. Never infer continuity after a focus change.
func fitSequence(ctx context.Context, lib []duetSong, obs []strikePoint, preferred int, previous []strikePoint, gapMS int) (duetFit, error) {
	var prior [21][]strikePoint
	var priorTotal float64
	if len(previous) > 0 {
		if gapMS < hearMS-100 || gapMS > 25000 {
			return duetFit{}, errors.New("两次聆听间隔过长")
		}
		for _, p := range previous {
			prior[p.k] = append(prior[p.k], p)
			priorTotal += p.weight
		}
	}
	var best duetFit
	var candidates []duetFit
	var bins [21][]strikePoint
	var total float64
	first, last, distinct := hearMS, 0, 0
	for _, p := range obs {
		if len(bins[p.k]) == 0 {
			distinct++
		}
		bins[p.k] = append(bins[p.k], p)
		total += p.weight
		first = min(first, p.ms)
		last = max(last, p.ms)
	}
	if len(obs) < 9 || distinct < 4 || last-first < 6500 || last < hearMS-1800 {
		return best, errors.New("有效音符不足，请在连续演奏时重试")
	}
	type peak struct {
		off, rate int
		votes     float64
	}
	for idx, song := range lib {
		hits := song.hits
		if len(hits) < 9 {
			continue
		}
		if ctx.Err() != nil {
			return best, ctx.Err()
		}
		var top []peak
		// One sparse histogram per tempo. Spread each vote across two bins.
		hist := make([]float64, max(1, hits[len(hits)-1].ms/100+8))
		var touched []int
		for speed := 70; speed <= 130; speed += 2 {
			if err := ctx.Err(); err != nil {
				return best, err
			}
			for _, h := range hits {
				for _, p := range bins[h.k] {
					delta := h.ms - p.ms*speed/100
					if delta < -150 {
						continue
					}
					b := (delta + 200) / 100
					frac := float64((delta+200)%100) / 100
					for j, w := range [2]float64{1 - frac, frac} {
						if w == 0 {
							continue
						}
						if hist[b+j] == 0 {
							touched = append(touched, b+j)
						}
						hist[b+j] += w * p.weight
					}
				}
			}
			for _, b := range touched {
				v := hist[b]
				hist[b] = 0
				if v >= total*.20 {
					top = append(top, peak{b*100 - 200, speed, v})
				}
			}
			touched = touched[:0]
		}
		sort.Slice(top, func(i, j int) bool { return top[i].votes > top[j].votes })
		var locations []duetFit
		for _, guess := range top {
			covered := false
			for _, loc := range locations {
				if absMS(loc.offset-guess.off+60*(loc.rate-guess.rate)) < 450 && absMS(loc.rate-guess.rate) <= 4 {
					covered = true
					break
				}
			}
			if covered {
				continue
			}
			// Remember a searched location even when the first window rules it out.
			fit := duetFit{index: idx, offset: guess.off, rate: guess.rate}
			for rate := max(70, guess.rate-2); rate <= min(130, guess.rate+2); rate++ {
				mid := guess.off + 60*(guess.rate-rate)
				for off := mid - 80; off <= mid+80; off += 10 {
					score := duetScore(hits, bins[:], total, off, rate)
					if priorTotal > 0 {
						if score < .52 {
							continue
						}
						earlier := off - gapMS*rate/100
						if earlier < -150 {
							continue
						}
						firstScore := duetScore(hits, prior[:], priorTotal, earlier, rate)
						if firstScore < .52 {
							continue
						}
						score = (score + firstScore) / 2
					}
					if score > fit.quality {
						fit = duetFit{idx, off, rate, score}
					}
				}
			}
			locations = append(locations, fit)
			if fit.quality > 0 {
				candidates = append(candidates, fit)
				if fit.quality > best.quality {
					best = fit
				}
			}
			if len(locations) >= 8 {
				break
			}
		}
	}
	if best.quality < .52 {
		return best, errors.New("未可靠识别曲谱，请靠近演奏者再试")
	}
	// Rank each arrangement independently, so a duplicate cannot hide
	// a third song or a repeated passage in the chosen arrangement.
	title := duetTitle(lib[best.index].item)
	chosen := best
	for _, f := range candidates {
		if best.quality-f.quality >= .055 || f.index == best.index {
			continue
		}
		if title == "" || duetTitle(lib[f.index].item) != title {
			return best, errDuetConflict
		}
		if f.index == preferred && (chosen.index != preferred || f.quality > chosen.quality) && f.quality >= .52 && best.quality-f.quality <= .01 {
			chosen = f
		}
	}
	for _, f := range candidates {
		if f.index == chosen.index && chosen.quality-f.quality < .055 && absMS(chosen.offset-f.offset+120*(chosen.rate-f.rate)) >= 420 {
			return chosen, errDuetRepeat
		}
	}
	return chosen, nil
}
func duetScore(hits []strikePoint, bins [][]strikePoint, total float64, off, rate int) float64 {
	j := sort.Search(len(hits), func(j int) bool { return hits[j].ms >= off })
	var used [21]uint64
	value, count := 0., 0
	for ; j < len(hits) && hits[j].ms < off+hearMS*rate/100; j++ {
		h := hits[j]
		count++
		if count > 300 {
			return 0
		}
		var high float64
		bit := uint64(0)
		for n, q := range bins[h.k] {
			if used[h.k]&(1<<n) != 0 {
				continue
			}
			d := float64(h.ms-off-q.ms*rate/100) / float64(rate)
			w := q.weight / (1 + d*d*4)
			if w > high && math.Abs(d) < 1 {
				high = w
				bit = 1 << n
			}
		}
		used[h.k] |= bit
		value += high
	}
	return value / total * math.Min(1, math.Sqrt(2.5*total/float64(max(count, 1))))
}
