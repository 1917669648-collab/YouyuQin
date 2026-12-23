package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

const sampleRate = 44100
const highFirst = "QWERTYUASDFGHJZXCVBNM"

// Rows, not piano pitches, select recordings. Timings are preview envelopes
// based on the capture notes, not a claim about game input latency.
type timbre struct {
	id, name                   string
	rows, minimumMS, releaseMS int
}

var timbres = []timbre{
	{"", "跟随曲谱", 0, 0, 0},
	{"Lyre", "风物之诗琴", 3, 0, 0},
	{"Zither", "镜花之琴", 3, 0, 0},
	{"Vintage-Lyre", "老旧的诗琴", 3, 0, 0},
	{"NightwindHorn", "晚风圆号", 2, 200, 300},
	{"Ukulele", "悠可琴", 3, 0, 0},
	{"LingeringEuphonia", "余音", 3, 0, 0},
	{"LeapingSpiritPiano", "跃律琴", 3, 100, 300},
	{"HarmonicKey", "谐律键琴", 3, 100, 500},
	{"Vodyanitsa", "沃雅妮莎", 2, 100, 800},
	{"midi", "系统 MIDI", 0, 0, 0},
}

func timbreIndex(id string) int {
	for i, t := range timbres {
		if id == t.id {
			return i
		}
	}
	return 0
}
func resolveTimbre(id, instrument string, available func(timbre) bool) timbre {
	if i := timbreIndex(id); i != 0 {
		return timbres[i]
	}
	for _, name := range splitInstruments(instrument) {
		for _, t := range timbres {
			if t.rows > 0 && (strings.Contains(name, t.name) || strings.EqualFold(name, t.id)) && available(t) {
				return t
			}
		}
	}
	if available(timbres[1]) {
		return timbres[1]
	}
	return timbres[len(timbres)-1]
}
func (t timbre) slot(key byte, fold bool) int {
	n := strings.IndexByte(highFirst, key)
	if n < 0 {
		return -1
	}
	if t.rows == 2 && fold {
		// Keep pitches where possible: horn covers C3-B4, voice covers C4-B5.
		if t.id == "NightwindHorn" {
			return max(n/7-1, 0)*7 + n%7
		}
		return min(n/7, 1)*7 + n%7
	}
	if n >= 7*t.rows {
		return -1
	}
	return n
}

type soundBank struct {
	tone   timbre
	sounds [][]int16
}

var badBank = errors.New("音源不完整或损坏，请重新解压试听包")

func readBank(root string, t timbre) (*soundBank, error) {
	if t.rows < 2 || t.rows > 3 || timbres[timbreIndex(t.id)] != t {
		return nil, badBank
	}
	f, err := os.Open(filepath.Join(root, "preview-banks", t.id+".yyqpcm"))
	if err != nil {
		return nil, fmt.Errorf("找不到%s音源，请检查 preview-banks 或选择系统 MIDI", t.name)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() < 48 || st.Size() > 32<<20 {
		return nil, badBank
	}
	data := make([]byte, st.Size())
	if _, err = io.ReadFull(f, data); err != nil {
		return nil, badBank
	}
	end := len(data) - 32
	sum := sha256.Sum256(data[:end])
	if !bytes.Equal(data[end:], sum[:]) || string(data[:8]) != "YYQPCM01" || binary.LittleEndian.Uint32(data[8:]) != sampleRate || int(binary.LittleEndian.Uint32(data[12:])) != t.rows*7 {
		return nil, badBank
	}
	data = data[16:end]
	if !bytes.HasPrefix(data, []byte(t.id+"\x00")) {
		return nil, badBank
	}
	data = data[len(t.id)+1:]
	b := &soundBank{tone: t}
	for i := 0; i < t.rows*7; i++ {
		if len(data) < 4 {
			return nil, badBank
		}
		n := int(binary.LittleEndian.Uint32(data))
		data = data[4:]
		if n < sampleRate/10 || n > sampleRate*16 || n > len(data)/2 {
			return nil, badBank
		}
		pcm := make([]int16, n)
		for j := range pcm {
			pcm[j] = int16(binary.LittleEndian.Uint16(data[2*j:]))
		}
		b.sounds = append(b.sounds, pcm)
		data = data[2*n:]
	}
	if len(data) != 0 {
		return nil, badBank
	}
	return b, nil
}
func frameAt(d time.Duration, speed int) int {
	return int((d.Microseconds()*sampleRate*100 + 500000*int64(speed)) / (1000000 * int64(speed)))
}
func atFrame(n, speed int) time.Duration {
	return time.Duration(int64(n)*int64(speed)*1000000/sampleRate) * 10
}

type voice struct {
	start, end, fade, cutEnd int
	samples                  []int16
}

func (v voice) until() int {
	if v.cutEnd > 0 {
		return min(v.end, v.cutEnd)
	}
	return v.end
}

type mixPlan struct {
	voices               []voice
	end, skipped, folded int
}

func planSamples(s Score, speed int, b *soundBank, fold bool) *mixPlan {
	p := &mixPlan{end: frameAt(s.Length, speed)}
	t := b.tone
	var last [21]int
	var down [256]int
	for _, e := range s.Events {
		at := frameAt(e.At, speed)
		for i := range e.Key {
			k := e.Key[i]
			if !e.Down {
				j := down[k]
				down[k] = 0
				if j != 0 && t.releaseMS > 0 && !slices.Contains(down[:], j) {
					v := &p.voices[j-1]
					release := max(at, v.start+sampleRate*t.minimumMS/1000)
					v.fade = min(v.fade, release)
					v.end = min(v.end, release+sampleRate*t.releaseMS/1000)
				}
				continue
			}
			slot := t.slot(k, fold)
			if slot < 0 {
				p.skipped++
				continue
			}
			if slot != t.slot(k, false) {
				p.folded++
			}
			if j := last[slot]; j != 0 {
				// Collapse duplicate attacks when two octaves land on one recording.
				v := &p.voices[j-1]
				if v.start == at {
					down[k] = j
					continue
				}
				if v.end > at {
					// Fade the previous attack without shifting the next beat.
					v.cutEnd = at + sampleRate/125
				}
			}
			pcm := b.sounds[slot]
			p.voices = append(p.voices, voice{at, at + len(pcm), at + len(pcm), 0, pcm})
			last[slot] = len(p.voices)
			down[k] = len(p.voices)
		}
	}
	for _, v := range p.voices {
		p.end = max(p.end, v.until())
	}
	return p
}

// Render any window of the score at native sample speed, including the
// correct phase of a held note or decay when seeking or switching instruments.
type renderer struct {
	loopA, loopB int
	plan         *mixPlan
	frame, first int
	mix          []float32
}

func (p *mixPlan) from(n int) *renderer {
	return &renderer{plan: p, frame: n, first: sort.Search(len(p.voices), func(i int) bool { return p.voices[i].start >= n-sampleRate*16 })}
}
func (r *renderer) render(dst []int16) int {
	if r.loopB <= r.loopA {
		return r.linear(dst)
	}
	written := 0
	for written < len(dst) {
		if r.frame >= r.loopB {
			r.frame = r.loopA
			r.first = r.plan.from(r.loopA).first
		}
		start := r.frame
		count := r.linear(dst[written : written+min(len(dst)-written, r.loopB-start)])
		if count == 0 {
			break
		}
		// A very short envelope suppresses discontinuities at arbitrary loop cuts.
		const ramp = sampleRate / 500
		for i := 0; i < count; i++ {
			k := min(start+i-r.loopA, r.loopB-1-start-i)
			if k < ramp {
				dst[written+i] = int16(int(dst[written+i]) * max(k, 0) / ramp)
			}
		}
		written += count
	}
	return written
}
func (r *renderer) linear(dst []int16) int {
	n := min(len(dst), r.plan.end-r.frame)
	if n <= 0 {
		return 0
	}
	if cap(r.mix) < n {
		r.mix = make([]float32, n)
	}
	mix := r.mix[:n]
	clear(mix)
	until := r.frame + n
	vs := r.plan.voices
	for r.first < len(vs) && vs[r.first].until() <= r.frame {
		r.first++
	}
	for _, v := range vs[r.first:] {
		if v.start >= until {
			break
		}
		for j := max(r.frame, v.start); j < min(v.until(), until); j++ {
			y := float32(v.samples[j-v.start])
			if j >= v.fade {
				y *= float32(v.end-j) / float32(v.end-v.fade)
			}
			if v.cutEnd > 0 && j > v.cutEnd-sampleRate/125 {
				y *= float32(v.cutEnd-j) / float32(sampleRate/125)
			}
			mix[j-r.frame] += y
		}
	}
	for i, y := range mix {
		x := float64(y) / 32768 * .79
		if math.Abs(x) > .78 {
			x = math.Copysign(.78+.21*math.Tanh((math.Abs(x)-.78)/.21), x)
		}
		dst[i] = int16(math.Round(x * 32767))
	}
	r.frame = until
	return n
}
