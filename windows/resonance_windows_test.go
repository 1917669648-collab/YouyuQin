package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDuetLocal(t *testing.T) {
	dir := os.Getenv("YYQ_DUET")
	if dir == "" {
		t.Skip()
	}
	l := library{dir: os.Getenv("YOUYU_SCORES")}
	l.scan()
	ctx := context.Background()
	var lib []duetSong
	for _, v := range l.songs {
		b, _ := readScoreFile(v.path)
		s, _ := parse(b)
		lib = append(lib, duetSong{v, indexSong(s)})
	}
	if len(lib) == 0 {
		t.Fatal("empty library")
	}
	t.Log(len(lib))
	check := func(label string, buf []int16) duetFit {
		now := time.Now()
		obs := hearNotes(buf)
		fit, e := fitDuet(ctx, lib, obs)
		name := "未定位"
		if fit.rate != 0 {
			name = lib[fit.index].item.name
		}
		t.Log(label, len(obs), name, fit, e, time.Since(now))
		if e == errDuetRepeat || e == errDuetConflict {
			extra, err := os.Open(dir + "/next/" + strings.TrimSuffix(label, "s") + ".pcm")
			if err == nil {
				defer extra.Close()
				buf2 := make([]int16, len(buf))
				if err = binary.Read(extra, binary.LittleEndian, buf2); err != nil {
					t.Fatal(err)
				}
				f2, e2 := fitSequence(ctx, lib, hearNotes(buf2), -1, obs, 13000)
				t.Log("second", label, f2, e2)
				if e2 == nil && (f2.index != fit.index || f2.rate != 100 || absMS(f2.offset-map[string]int{"285s": 39230, "340s": 94230}[label]) > 120) {
					t.Fatal("inconsistent recording timeline")
				}
			}
		}
		return fit
	}
	b, e := readBank(os.Getenv("YYQ_CHECK_BANKS"), timbres[1])
	if e != nil {
		t.Fatal(e)
	}
	data, _ := readScoreFile(os.Getenv("YYQ_CUE_SCORE"))
	s, _ := parse(data)
	for _, rate := range []int{100, 85, 115} {
		buf := make([]int16, 12*sampleRate)
		planSamples(s, rate, b, false).from(frameAt(53*time.Second, rate)).render(buf)
		check(fmt.Sprint(rate), buf)
	}
	for _, ss := range []string{"85", "125", "175", "235", "285", "340", "410", "slow", "fast"} {
		f, e := os.Open(dir + "/" + ss + ".pcm")
		if e != nil {
			continue
		}
		buf := make([]int16, 12*sampleRate)
		if binary.Read(f, binary.LittleEndian, buf[:len(buf)-1]) == nil {
			fit := check(ss+"s", buf)
			if want := map[string]int{"slow": 85, "fast": 115}[ss]; want != 0 && absMS(fit.rate-want) > 1 {
				t.Error("tempo", ss, fit)
			}
		}
		f.Close()
	}
}
