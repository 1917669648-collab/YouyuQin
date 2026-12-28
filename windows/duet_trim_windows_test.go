package main

import (
	"fmt"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestDuetPhaseClock(t *testing.T) {
	start := time.Unix(12, 0)
	ms := time.Millisecond
	for _, rate := range []int{70, 100, 130} {
		p := play(Score{Length: time.Minute}, &fakeOut{available: true}, rate, start)
		p.adjustPhase(start, 100*ms)
		eq(t, p.phase.target, time.Duration(0))
		p.duet = true
		p.adjustPhase(start, 100*ms)
		eq(t, p.pos(start), time.Duration(0))
		eq(t, p.pos(start.Add(500*ms)), 600*ms*time.Duration(rate)/100)
		p.adjustPhase(start.Add(500*ms), -200*ms)
		eq(t, p.pos(start.Add(1500*ms)), 1400*ms*time.Duration(rate)/100)
		p.adjustPhase(start.Add(1500*ms), 0)
		eq(t, p.pos(start.Add(2*time.Second)), 2*time.Second*time.Duration(rate)/100)
		p.adjustPhase(start.Add(2*time.Second), 2*time.Second)
		eq(t, p.phase.target, time.Second)
		eq(t, p.pause(start.Add(2100*ms)), nil)
		frozen := p.pos(start.Add(2100 * ms))
		p.adjustPhase(start.Add(2200*ms), 0)
		eq(t, p.phase.target, time.Second)
		eq(t, p.pos(start.Add(5600*ms)), frozen)
		eq(t, p.pause(start.Add(5600*ms)), nil)
		eq(t, p.pos(start.Add(5600*ms)), frozen)
		p.adjustPhase(start.Add(5600*ms), -3*time.Second)
		eq(t, p.phase.target, -time.Second)
		p.locate(time.Second, start.Add(6*time.Second))
		eq(t, p.phase, duetPhase{})
	}
}
func TestDuetPhaseDenseRepeats(t *testing.T) {
	var events []Event
	for i := 0; i < 100; i++ {
		at := time.Duration(i) * 80 * time.Millisecond
		events = append(events, Event{at, "AQ", true}, Event{at + 75*time.Millisecond, "AQ", false})
	}
	start := time.Unix(10, 0)
	for _, rate := range []int{70, 100, 130} {
		out := &fakeOut{available: true}
		p := play(Score{Events: events, Length: 8 * time.Second}, out, rate, start)
		p.duet = true
		var prev time.Duration
		for tick := 0; tick < 15000; tick++ {
			now := start.Add(time.Duration(tick) * time.Millisecond)
			if tick%111 == 0 {
				p.adjustPhase(now, []time.Duration{100, 20, -100, -20, 0}[tick/111%5]*time.Millisecond)
			}
			pos := p.pos(now)
			if pos < prev || pos-prev > 2*time.Millisecond {
				t.Fatal("clock discontinuity", tick, pos, prev)
			}
			prev = pos
			done, err := p.step(now)
			if err != nil {
				t.Fatal(err)
			}
			if done {
				break
			}
		}
		eq(t, len(out.actions), len(p.score.Events))
		for i, e := range p.score.Events {
			eq(t, out.actions[i], fmt.Sprintf("%s:%v", e.Key, e.Down))
		}
		eq(t, p.heldKeys(), "")
	}
}
func TestDuetTrimWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old, oldStrip, sc := ui, strip, scale
	defer func() { ui, strip, scale = old, oldStrip, sc }()
	w := win("GetForegroundWindow")
	if w == 0 {
		t.Skip("no foreground window")
	}
	var pid uint32
	winPID.Call(w, uintptr(unsafe.Pointer(&pid)))
	g := &gameOut{window: w, pid: pid, inject: func(in []kinput) uintptr { return uintptr(len(in)) }}
	inst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	strip = gameStrip{}
	strip.init(inst)
	h := strip.h
	if h == 0 {
		t.Fatal("strip creation failed")
	}
	defer win("DestroyWindow", h)
	now := time.Now()
	p := play(Score{Events: []Event{{0, "AQ", true}, {time.Minute, "AQ", false}}, Length: time.Minute}, g, 100, now)
	ui = app{active: p, mode: "游戏演奏", score: p.score}
	strip.owner = p
	p.step(now)
	eq(t, g.remaining(), "AQ")
	eq(t, strip.height(), 34)
	eq(t, strip.trimHit(px(40), px(50)), 0)
	p.duet = true
	eq(t, strip.height(), 80)
	eq(t, win("SendMessageW", h, 0x21, 0, 0), uintptr(3))
	click := func(x, to int) {
		win("SendMessageW", h, 0x201, 0, uintptr(px(x)|px(54)<<16))
		win("SendMessageW", h, 0x202, 0, uintptr(px(to)|px(54)<<16))
	}
	for _, scale = range []float64{1, 1.25, 1.5} {
		click(40, 40)
		click(112, 112)
		eq(t, p.phase.target, 120*time.Millisecond)
		click(300, 300)
		eq(t, p.phase.target, 100*time.Millisecond)
		click(370, 370)
		click(370, 370)
		eq(t, p.phase.target, -100*time.Millisecond)
		click(40, 370)
		eq(t, p.phase.target, -100*time.Millisecond)
		click(200, 200)
		eq(t, p.phase.target, time.Duration(0))
		eq(t, p.pausedAt.IsZero(), true)
		eq(t, g.remaining(), "AQ")
		eq(t, p.idx, 1)
		eq(t, win("GetForegroundWindow"), w)
	}
	p.stop()
	eq(t, g.remaining(), "")
}
