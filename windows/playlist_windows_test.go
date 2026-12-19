package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFilterPlaylist(t *testing.T) {
	f := front{selected: 0}
	f.lib.songs = []song{{instrument: "风物之诗琴, 谐律键琴", name: "夏"}, {instrument: "晚风圆号", name: "夏"}, {instrument: "谐律键琴", name: "冬"}}
	f.instrument = "谐律键琴"
	labels, i := f.instruments()
	eq(t, labels[i], f.instrument)
	eq(t, len(labels), 4)
	eq(t, len(f.matches()), 2)
	f.query = "夏"
	eq(t, len(f.matches()), 1)
	f.query = ""
	eq(t, f.upcoming(false), 2)
	eq(t, f.upcoming(true), -1)
	f.selected = 2
	eq(t, f.upcoming(false), 0)
	f.prefs.Order = sequential
	eq(t, f.upcoming(true), -1)
	f.prefs.Order = loopList
	eq(t, f.upcoming(true), 0)
	f.selected = 1
	eq(t, f.upcoming(false), 0)
	f.query = "空"
	eq(t, f.upcoming(true), -1)
	f.prefs.Order = loopOne
	eq(t, f.upcoming(true), 1)
	eq(t, f.upcoming(false), 1)
	f.click(queueBase + 2)
	f.click(queueBase)
	eq(t, f.upcoming(true), 2)
	f.click(queueBase + 2)
	eq(t, f.upcoming(false), 0)
	f.click(clearQueueID)
	eq(t, f.upcoming(true), 1)
}
func TestNextKeyMigration(t *testing.T) {
	old := ui
	defer func() { ui = old }()
	path := filepath.Join(t.TempDir(), "preferences.json")
	for _, v := range []struct {
		data    string
		side, k int
	}{
		{`{"Bindings":[38,40,27,32,5]}`, 5, 'K'},
		{`{"Bindings":[38,40,27,32,75]}`, 75, 0},
		{`{"Bindings":[38,40,27,32,0,0],"Order":50}`, 0, 0},
	} {
		if e := os.WriteFile(path, []byte(v.data), 0600); e != nil {
			t.Fatal(e)
		}
		f := front{config: path}
		f.prefs.load(path)
		f.restoreBindings()
		eq(t, f.prefs.Order, 0)
		eq(t, f.prefs.Bindings[4], v.side)
		eq(t, f.prefs.Bindings[5], v.k)
	}
	f := front{config: path}
	f.prefs.Bindings = defaultKeys
	f.recording = 6
	for _, k := range []int{119, 120, 'Q', 27, 32} {
		f.bind(k)
		eq(t, f.recording, 6)
	}
	f.bind(5)
	eq(t, f.prefs.Bindings[5], 5)
	f.recording = 6
	f.bind(46)
	f.prefs.load(path)
	f.restoreBindings()
	eq(t, f.prefs.Bindings[5], 0)
}
func TestNextFailureKeepsQueue(t *testing.T) {
	old, monitorBefore := ui, hud
	defer func() { ui, hud = old, monitorBefore }()
	f := front{selected: 0, queue: []int{1}}
	f.lib.songs = []song{{}, {path: filepath.Join(t.TempDir(), "missing.json")}}
	ui = app{dirty: true}
	eq(t, f.advance(nil, false), false)
	eq(t, f.selected, 0)
	ui.dirty = false
	out := &fakeOut{available: true}
	ui.active = play(Score{}, out, 100, time.Now())
	f.advance(nil, false)
	eq(t, out.closed, true)
	eq(t, ui.active == nil, true)
	eq(t, f.selected, 0)
	eq(t, len(f.queue), 1)
	g := &gameOut{inject: func([]kinput) uintptr { return 1 }}
	if err := g.send("Q", true); err != nil {
		t.Fatal(err)
	}
	g.inject = func([]kinput) uintptr { return 0 }
	ui.active = play(Score{}, g, 100, time.Now())
	f.advance(g, false)
	eq(t, g.remaining(), "Q")
	eq(t, ui.active == nil, true)
	eq(t, len(f.queue), 1)
}
func TestStopAndLossNeverAdvance(t *testing.T) {
	old, prev := ui, home
	defer func() { ui, home = old, prev }()
	home = front{queue: []int{1}, lib: library{songs: []song{{}, {}}}}
	home.prefs.Order = loopList
	for _, manualStop := range []bool{true, false} {
		out := &fakeOut{}
		ui = app{active: play(Score{}, out, 100, time.Now())}
		if manualStop {
			ui.halt("已停止")
		} else {
			ui.tick()
		}
		eq(t, out.closed, true)
		eq(t, ui.active == nil, true)
		eq(t, len(home.queue), 1)
		eq(t, home.selected, 0)
	}
}
