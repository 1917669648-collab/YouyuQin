//go:build windows

package main

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestRealDuplicateDuet(t *testing.T) {
	if os.Getenv("YYQ_DUPLICATES") == "" {
		t.Skip()
	}
	l := library{dir: os.Getenv("YOUYU_SCORES")}
	l.scan()
	var lib []duetSong
	var idx []int
	for i, v := range l.songs {
		data, e := readScoreFile(v.path)
		if e != nil {
			t.Fatal(e)
		}
		s, e := parse(data)
		if e != nil {
			t.Fatal(e)
		}
		lib = append(lib, duetSong{v, indexSong(s)})
		if strings.HasPrefix(v.name, "水面の満月") && strings.Contains(v.name, "风物之诗琴") {
			idx = append(idx, i)
		}
	}
	if len(idx) < 2 {
		t.Fatal(idx)
	}
	hits := lib[idx[0]].hits
	for _, offset := range []int{10000, 34000, 56000, 78000, 101000, 124000} {
		var obs []strikePoint
		for _, h := range hits {
			if h.ms >= offset && h.ms < offset+hearMS && len(obs) < 60 {
				h.ms -= offset
				obs = append(obs, h)
			}
		}
		for _, i := range idx[:2] {
			fit, e := fitPreferred(context.Background(), lib, obs, i)
			t.Log(len(lib), offset, i, fit, e)
			if e != nil {
				break
			}
			if fit.index != i || absMS(fit.offset-offset) > 20 || fit.rate != 100 {
				t.Fatal(fit)
			}
			if i == idx[1] {
				return
			}
		}
	}
	t.Fatal("no unique segment")
}
