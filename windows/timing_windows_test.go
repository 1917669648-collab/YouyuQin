package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

type recorder struct {
	start time.Time
	got   []Event
}

func (r *recorder) Ready() bool { return true }
func (r *recorder) Close()      {}
func (r *recorder) Apply(k string, d bool) error {
	r.got = append(r.got, Event{time.Since(r.start), k, d})
	return nil
}
func TestTiming(t *testing.T) {
	if os.Getenv("TRACE") == "" {
		t.Skip()
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	id, _, _ := user32.NewProc("SetTimer").Call(0, 0, 10, 0)
	if id == 0 {
		t.Fatal("timer")
	}
	defer user32.NewProc("KillTimer").Call(0, id)
	tid, _, _ := kernel32.NewProc("GetCurrentThreadId").Call()
	var c playbackClock
	pulse := user32.NewProc("PostThreadMessageW")
	c.run(true, func() bool { ok, _, _ := pulse.Call(tid, wmPulse, 0, 0); return ok != 0 })
	defer c.run(false, nil)
	paths, _ := filepath.Glob("testdata/*.json")
	short, _ := filepath.Glob("../示例/*.json")
	paths = append(paths, short...)
	for _, path := range paths {
		s, err := load(path)
		if err != nil {
			t.Fatal(err)
		}
		r := &recorder{start: time.Now()}
		p := play(s, r, 100, r.start)
		for {
			var m msg
			user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, wmPulse, wmPulse)
			c.pending.Store(false)
			done, e := p.step(time.Now())
			if e != nil {
				t.Fatal(e)
			}
			if done || time.Since(r.start) > 6*time.Second {
				break
			}
		}
		var worst time.Duration
		for i, v := range r.got {
			want := p.score.Events[i]
			eq(t, v.Key, want.Key)
			eq(t, v.Down, want.Down)
			worst = max(worst, v.At-want.At)
			if strings.Contains(path, "示例") {
				t.Log(want, v.At)
			}
		}
		t.Log(path, len(r.got), worst)
	}
}
func TestRapid(t *testing.T) {
	s, e := parse([]byte(`{"type":"midi","ticks":500,"notes":"DAQ0~Q:200|UAQ100|DQ0|UQ100"}`))
	if e != nil {
		t.Fatal(e)
	}
	p := play(s, &fakeOut{available: true}, 100, time.Now())
	t.Log(fmt.Sprint(p.score.Events))
	var off time.Duration
	for _, v := range p.score.Events {
		if strings.Contains(v.Key, "A") && !v.Down {
			eq(t, v.At, 100*time.Millisecond)
		}
		if strings.Contains(v.Key, "Q") {
			if !v.Down {
				off = v.At
			} else if v.At > 0 {
				eq(t, v.At, 100*time.Millisecond)
				if v.At-off < 30*time.Millisecond {
					t.Fatal("missing gap")
				}
			}
		}
	}
}
func TestClockCoalesces(t *testing.T) {
	var c playbackClock
	wake := make(chan bool, 8)
	c.run(true, func() bool { wake <- true; return true })
	defer c.run(false, nil)
	for i := 0; i < 2; i++ {
		select {
		case <-wake:
		case <-time.After(time.Second):
			t.Fatal("no clock pulse")
		}
		time.Sleep(12 * time.Millisecond)
		if len(wake) != 0 {
			t.Fatal("stale pulses queued")
		}
		c.pending.Store(false)
	}
}
func TestDenseRepeats(t *testing.T) {
	s, e := parse([]byte(`{"type":"midi","ticks":500,"notes":"DAQW0|UAQW100|DQW0|UQW100"}`))
	if e != nil {
		t.Fatal(e)
	}
	for _, speed := range []int{75, 100, 125} {
		p := play(s, &fakeOut{available: true}, speed, time.Now())
		eq(t, s.Events[1].Key, "AQW")
		eq(t, p.score.Events[1].At, 100*time.Millisecond-30*time.Millisecond*time.Duration(speed)/100)
		eq(t, p.score.Events[2].At, p.score.Events[1].At)
		eq(t, p.score.Events[3], Event{100 * time.Millisecond, "A", false})
		eq(t, p.score.Events[4], Event{100 * time.Millisecond, "QW", true})
	}
}
