package main

import (
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestSeekBoundaries(t *testing.T) {
	ms := time.Millisecond
	s := Score{Events: []Event{{0, "AQ", true}, {200 * ms, "A", false}, {400 * ms, "Q", false}, {600 * ms, "Q", true}, {700 * ms, "Q", false}}, Length: 700 * ms}
	start := time.Unix(2, 0)
	for _, test := range []struct {
		at   int
		held string
	}{{0, "AQ"}, {100, "AQ"}, {200, "Q"}, {399, "Q"}, {400, ""}, {560, ""}, {600, "Q"}, {700, ""}} {
		f := &fakeOut{available: true}
		p := play(s, f, 100, start)
		p.locate(time.Duration(test.at)*ms, start)
		eq(t, len(f.actions), 0)
		p.step(start)
		eq(t, p.heldKeys(), test.held)
		if test.held != "" {
			eq(t, len(f.actions), 1)
			eq(t, f.actions[0], test.held+":true")
		} else {
			eq(t, len(f.actions), 0)
		}
		done, err := p.step(start.Add(time.Second))
		eq(t, err, nil)
		eq(t, done, true)
		eq(t, p.heldKeys(), "")
	}
	eq(t, trackTime(-1, 0, 100, time.Second), time.Duration(0))
	eq(t, trackTime(50, 0, 100, time.Second), 500*ms)
	eq(t, trackTime(110, 0, 100, time.Second), 999*ms)
}
func TestSeekRepeatGapPauseAndFocus(t *testing.T) {
	ms := time.Millisecond
	start := time.Unix(1, 0)
	s := Score{Events: []Event{{0, "Q", true}, {198 * ms, "Q", false}, {200 * ms, "Q", true}, {300 * ms, "Q", false}}, Length: 300 * ms}
	f := &fakeOut{available: true}
	p := play(s, f, 125, start)
	p.step(start)
	eq(t, p.pause(start), nil)
	eq(t, f.actions[1], "Q:false")
	p.locate(180*ms, start)
	eq(t, p.heldKeys(), "")
	p.step(start.Add(time.Second))
	eq(t, len(f.actions), 2)
	eq(t, p.pause(start.Add(time.Second)), nil)
	p.step(start.Add(time.Second + 15*ms))
	eq(t, len(f.actions), 2)
	p.step(start.Add(time.Second + 16*ms))
	eq(t, f.actions[2], "Q:true")
	eq(t, p.pause(start.Add(2*time.Second)), nil)
	p.locate(110*ms, start.Add(3*time.Second))
	f.available = false
	if p.pause(start.Add(4*time.Second)) == nil {
		t.Fatal("resumed after focus loss")
	}
	eq(t, len(f.actions), 4)
}
func TestStripDragNoGameInput(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old, oldStrip := ui, strip
	defer func() { ui, strip = old, oldStrip }()
	w := win("GetForegroundWindow")
	if w == 0 {
		t.Skip("no window")
	}
	var pid uint32
	winPID.Call(w, uintptr(unsafe.Pointer(&pid)))
	g := &gameOut{window: w, pid: pid, inject: func(in []kinput) uintptr { return uintptr(len(in)) }}
	inst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	strip.init(inst)
	h := strip.h
	if h == 0 {
		t.Fatal("strip not created")
	}
	defer win("DestroyWindow", h)
	ui = app{speed: 100, mode: "游戏演奏", cue: time.Second, score: Score{Length: 10 * time.Second, Events: []Event{{0, "AQ", true}, {3 * time.Second, "A", false}, {9 * time.Second, "Q", false}}}}
	now := time.Now()
	ui.launch(g, now)
	ui.active.step(now)
	eq(t, g.remaining(), "AQ")
	eq(t, ui.cue, time.Duration(0))
	strip.owner = ui.active
	msg := func(m, x int) { win("SendMessageW", h, uintptr(m), 0, uintptr(px(x)|px(15)<<16)) }
	eq(t, win("SendMessageW", h, 0x21, 0, 0), uintptr(3))
	msg(0x201, 21)
	eq(t, g.remaining(), "")
	msg(0x200, 105)
	msg(0x202, 145)
	eq(t, ui.active.pos(time.Now()), 5*time.Second)
	eq(t, g.remaining(), "")
	msg(0x201, 390)
	msg(0x202, 390)
	eq(t, g.remaining(), "Q")
	ui.active.stop()
	eq(t, g.remaining(), "")
	eq(t, win("GetForegroundWindow"), w)
}
func TestSeekCollection(t *testing.T) {
	dir := os.Getenv("YOUYU_SCORES")
	if dir == "" {
		t.Skip()
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.json*"))
	if len(paths) == 0 {
		t.Fatal("no scores")
	}
	rng := rand.New(rand.NewSource(9))
	start := time.Unix(1, 0)
	for _, path := range paths {
		score, err := load(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, rate := range []int{75, 100, 125} {
			p := play(score, &simulatedOutput{}, rate, start)
			for i := 0; i < 100; i++ {
				at := time.Duration(rng.Int63n(int64(score.Length)))
				p.locate(at, start)
				var seen, want [256]bool
				for j := p.idx - 1; j >= 0; j-- {
					e := p.score.Events[j]
					for k := range e.Key {
						b := e.Key[k]
						if !seen[b] {
							seen[b] = true
							want[b] = e.Down
						}
					}
				}
				if p.held != want || p.idx < len(p.score.Events) && p.score.Events[p.idx].At <= at {
					t.Fatal(path, rate, at)
				}
				p.step(start)
				if p.held != want {
					t.Fatal("changed at seek")
				}
			}
		}
	}
	t.Log("positions", len(paths)*300)
}
