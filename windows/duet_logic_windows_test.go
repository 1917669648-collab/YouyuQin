package main

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDuetFitAndRefuse(t *testing.T) {
	ctx := context.Background()
	rng := rand.New(rand.NewSource(79))
	var obs []strikePoint
	for i := 0; i < 36; i++ {
		obs = append(obs, strikePoint{300*i + 100 + rng.Intn(125), rng.Intn(21), 1})
	}
	for _, rate := range []int{70, 83, 100, 111, 130} {
		var hits []strikePoint
		for _, p := range obs {
			hits = append(hits, strikePoint{51230 + p.ms*rate/100 + rng.Intn(15) - 7, p.k, 1})
		}
		f, e := fitDuet(ctx, []duetSong{{hits: hits}}, obs)
		if e != nil || f.rate != rate || absMS(f.offset-51230) > 15 {
			t.Fatal(rate, f, e)
		}
		for _, h := range hits {
			h.ms += 30000
			hits = append(hits, h)
		}
		if _, e = fitDuet(ctx, []duetSong{{hits: hits}}, obs); e == nil {
			t.Fatal("ambiguous repeat")
		}
	}
	if _, e := fitDuet(ctx, nil, hearNotes(make([]int16, 12*sampleRate))); e == nil {
		t.Fatal("silence")
	}
}
func TestDuetEntryAndRelease(t *testing.T) {
	end := time.Now()
	r := duetResult{end: end, fit: duetFit{offset: 10000, rate: 80}}
	now := end.Add(3 * time.Second)
	eq(t, r.position(now), 22*time.Second)
	s := Score{Length: 30 * time.Second, Events: []Event{{21 * time.Second, "A", true}, {22400 * time.Millisecond, "Q", true}, {22600 * time.Millisecond, "AQ", false}}}
	at, join, e := r.entry(s, now)
	if e != nil {
		t.Fatal(e)
	}
	eq(t, join.Sub(now), 500*time.Millisecond)
	if _, _, e = r.entry(s, end.Add(9*time.Second)); e == nil {
		t.Fatal("no future attack")
	}
	o := &fakeOut{available: true}
	p := play(s, o, 80, join)
	p.duet = true
	p.idx = 1
	p.offset = at
	p.step(join)
	p.step(join.Add(250 * time.Millisecond))
	eq(t, fmt.Sprint(o.actions), "[Q:true Q:false]")
}
func TestDuetCancel(t *testing.T) {
	old, prev := ui, home
	defer func() { cancelDuet(); ui, home = old, prev }()
	ui = app{sideVK: 6, score: Score{Events: []Event{{0, "Q", true}}}}
	home = front{lib: library{songs: []song{{}}}}
	home.click(resonanceID)
	if !ui.armed || duet == nil || !strings.Contains(hud.text(&ui, nil), "共鸣") {
		t.Fatal(ui.last)
	}
	duet.game = &gameOut{window: 123, pid: 0}
	ui.tick()
	if duet != nil || ui.armed || ui.active != nil {
		t.Fatal("focus loss")
	}
	home.click(resonanceID)
	home.click(perform)
	if duet != nil || ui.armed || ui.active != nil {
		t.Fatal("cancel")
	}
}
func TestDuetConfirmation(t *testing.T) {
	old, prev, monitorBefore := ui, home, hud
	defer func() { cancelDuet(); ui, home, hud = old, prev, monitorBefore }()
	path := filepath.Join(t.TempDir(), "probe.json")
	data := []byte(`{"name":"probe","type":"midi","bpm":"120","ticks":480,"notes":"D@12480|DQ0|UQ240|DA480|UA1440"}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	v, e := describe(path, data)
	if e != nil {
		t.Fatal(e)
	}
	home = front{lib: library{songs: []song{v}}}
	ui = app{armed: true, sideVK: 6}
	d := &duetSession{results: make(chan duetResult, 1), cancel: func() {}}
	duet = d
	now := time.Now()
	d.results <- duetResult{end: now.Add(-400 * time.Millisecond), item: v, fit: duetFit{rate: 100}}
	d.follow(now, false)
	if !strings.Contains(d.message(), "probe") {
		t.Fatal(d.message())
	}
	d.follow(now.Add(100*time.Millisecond), true)
	if !d.join.IsZero() || ui.active != nil {
		t.Fatal("early join")
	}
	d.follow(now.Add(350*time.Millisecond), true)
	if d.join.IsZero() || ui.active != nil || ui.score.Name != "probe" {
		t.Fatal(d.message())
	}
	d.follow(now.Add(360*time.Millisecond), true)
	if d.failure == "" || ui.active != nil {
		t.Fatal("cancel before join")
	}
}
func TestDuetLibraryButton(t *testing.T) {
	prev, player, sc := home, ui, scale
	defer func() { home, ui, scale = prev, player, sc; cancelDuet() }()
	home = front{lib: library{songs: []song{{name: "probe"}}}}
	ui = app{sideVK: 6, score: Score{Events: []Event{{0, "Q", true}}}}
	for _, v := range []float64{1, 1.25, 1.5} {
		scale = v
		pic := bitmap(px(clientWidth), px(600+top))
		home.draw(pic.dc)
		pic.close()
		eq(t, home.hit(px(160), px(562)), singleDuetID)
		id := home.hit(px(300), px(562))
		eq(t, id, resonanceID)
		home.click(id)
		eq(t, ui.armed, true)
		home.click(id)
		eq(t, ui.armed, false)
	}
}
