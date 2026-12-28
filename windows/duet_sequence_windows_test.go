package main

import (
	"context"
	"math/rand"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestDuetTwoWindowStress(t *testing.T) {
	rng := rand.New(rand.NewSource(20261228))
	ctx := context.Background()
	// Two repeated blocks. Each alone has two equally good locations.
	// Only one pair has the observed spacing. Include jitter, distractors and
	// a counterexample where both pairs have identical spacing.
	pattern := func() []strikePoint {
		var x []strikePoint
		for i := 0; i < 30; i++ {
			x = append(x, strikePoint{120 + i*390 + rng.Intn(90), rng.Intn(21), 1})
		}
		return x
	}
	for i := 0; i < 120; i++ {
		rate := 70 + rng.Intn(61)
		gap := 12700 + rng.Intn(2800)
		a, b := pattern(), pattern()
		off := 32000 + gap*rate/100
		var hits []strikePoint
		add := func(obs []strikePoint, at int) {
			for _, p := range obs {
				p.ms = at + p.ms*rate/100 + rng.Intn(17) - 8
				hits = append(hits, p)
			}
		}
		add(a, 32000)
		add(a, 132000)
		add(b, off)
		add(b, off+157000)
		sort.Slice(hits, func(i, j int) bool { return hits[i].ms < hits[j].ms })
		lib := []duetSong{{hits: hits}}
		if _, e := fitDuet(ctx, lib, a); e != errDuetRepeat {
			t.Fatal(i, "unresolved first", e)
		}
		if _, e := fitDuet(ctx, lib, b); e != errDuetRepeat {
			t.Fatal(i, "unresolved second", e)
		}
		f, e := fitSequence(ctx, lib, b, -1, a, gap)
		if e != nil || f.rate != rate || absMS(f.offset-off) > 15 {
			t.Fatal(i, rate, gap, f, e)
		}
		add(b, off+100000)
		sort.Slice(hits, func(i, j int) bool { return hits[i].ms < hits[j].ms })
		lib[0].hits = hits
		if _, e = fitSequence(ctx, lib, b, -1, a, gap); e == nil {
			t.Fatal(i, "repeat falsely accepted")
		}
		if _, e = fitSequence(ctx, lib, b, -1, pattern(), gap); e == nil {
			t.Fatal(i, "unrelated segment")
		}
	}
}
func TestDuetSecondListenState(t *testing.T) {
	old, prev := ui, home
	defer func() { cancelDuet(); ui, home = old, prev }()
	home = front{}
	ui = app{sideVK: 6, armed: true}
	only := &duetTarget{index: 5, item: song{name: "test"}}
	d := &duetSession{only: only, game: &gameOut{pid: 17, window: 123}, cancel: func() {}, results: make(chan duetResult, 1)}
	duet = d
	now := time.Now()
	first := &duetEvidence{end: now}
	d.results <- duetResult{err: errDuetRepeat, evidence: first}
	d.follow(now, false)
	if d.prior != first || d.results != nil || !strings.Contains(d.message(), "第二段") || ui.active != nil {
		t.Fatal(d.message())
	}
	d.results = make(chan duetResult, 1)
	d.results <- duetResult{err: errDuetRepeat, evidence: first}
	d.follow(now, false)
	if d.failure == "" || d.prior != nil || ui.active != nil {
		t.Fatal("retry unbounded")
	}
	d.relisten(now)
	if d.failure != "" || d.only != only || !d.join.IsZero() || d.result.fit.rate != 0 || ui.active != nil {
		t.Fatal("unexpected playback")
	}
	d.prior = first
	d.tick(now)
	if d.prior != nil || d.game != nil || d.only != only {
		t.Fatal("stale history on focus loss")
	}
}
func TestDuetPreviewDoesNotReplaceStable(t *testing.T) {
	for _, test := range []bool{false, true} {
		got, e := findPC(test, func(url string, _ int64) ([]byte, error) {
			if url != releaseIndex {
				t.Fatal(url)
			}
			return []byte(`[{"tag_name":"resonance-0.5.0-test","prerelease":true,"assets":[{"name":"yyq-windows-Studio.json"},{"name":"yyq-windows-Play.json"}]}]`), nil
		}, publicKey)
		if got != nil || e != nil {
			t.Fatal(got, e)
		}
	}
}
