package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDuetSelectedAfterReconnect(t *testing.T) {
	old, prev, monitorBefore := ui, home, hud
	defer func() { cancelDuet(); ui, home, hud = old, prev, monitorBefore }()
	path := filepath.Join(t.TempDir(), "chosen.json")
	data := []byte(`{"name":"chosen","type":"midi","bpm":"120","ticks":480,"notes":"D@37440|DQ0|UQ240|DA480|UA1440"}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	v, e := describe(path, data)
	if e != nil {
		t.Fatal(e)
	}
	home = front{selected: 1, lib: library{songs: []song{{name: "chosen", path: "other"}, v}}}
	ui = app{sideVK: 6, score: Score{Events: []Event{{0, "Q", true}}}}
	home.click(singleDuetID)
	if duet == nil || duet.only == nil || !strings.Contains(duet.message(), "chosen") {
		t.Fatal(ui.last)
	}
	now := time.Now()
	duet.game = &gameOut{window: 123, pid: 17}
	duet.tick(now)
	if duet == nil || duet.only == nil {
		t.Fatal("lost selection on switch")
	}
	duet.game = &gameOut{window: 123, pid: 17}
	duet.begin(now, func(ctx context.Context, pid uint32, items []song, p int, c chan time.Time) duetResult {
		if len(items) != 1 || items[0] != v || p != 0 {
			t.Error("wrong search scope")
		}
		return duetResult{item: v, end: now.Add(-24 * time.Second), fit: duetFit{rate: 100}, lastAttack: 39 * time.Second}
	})
	select {
	case r := <-duet.results:
		duet.results <- r
	case <-time.After(time.Second):
		t.Fatal("missing result")
	}
	duet.follow(now, false)
	if duet.result.index != 1 || duet.failure != "" || ui.active != nil || !strings.Contains(ui.last, "00:36") {
		t.Fatal(duet.message())
	}
	duet.follow(now.Add(400*time.Millisecond), true)
	if duet.at != 39*time.Second || home.selected != 1 || ui.active != nil || duet.join.IsZero() {
		t.Fatal(duet.message())
	}
	duet.follow(now.Add(500*time.Millisecond), true)
	if duet.failure == "" || ui.active != nil {
		t.Fatal("cancel while waiting")
	}
}
func TestDuetPositionWhileWaiting(t *testing.T) {
	now := time.Now()
	for _, rate := range []int{70, 85, 100, 115, 130} {
		r := duetResult{end: now, fit: duetFit{offset: 5000, rate: rate}}
		confirm := now.Add(28 * time.Second)
		pos := 5*time.Second + 40*time.Second*time.Duration(rate)/100
		eq(t, r.position(confirm), pos)
		at := pos + time.Second*time.Duration(rate)/100
		s := Score{Length: at + time.Second, Events: []Event{{pos - time.Second, "A", true}, {pos + 100*time.Millisecond, "Q", true}, {at, "W", true}}}
		got, join, e := r.entry(s, confirm)
		if e != nil || got != at || join.Sub(confirm) != time.Second {
			t.Fatal(got, join, e)
		}
		if _, _, e = r.entry(s, confirm.Add(time.Second)); e == nil {
			t.Fatal("past last attack")
		}
	}
}
