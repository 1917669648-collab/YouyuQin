package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeOut struct {
	available, closed bool
	actions           []string
}

func (f *fakeOut) Ready() bool { return f.available }
func (f *fakeOut) Apply(k string, down bool) error {
	f.actions = append(f.actions, fmt.Sprintf("%s:%v", k, down))
	return nil
}
func (f *fakeOut) Close() { f.closed = true }
func eq(t *testing.T, got, want any) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v; want %v", got, want)
	}
}
func TestParsingTempoChordAndRest(t *testing.T) {
	s, e := parse([]byte("{\"type\":\"midi\",\"bpm\":\"120\",\"ticks\":480,\"notes\":\"D@480|DAQ0|UA240|*60|UQ240\"}"))
	if e != nil {
		t.Fatal(e)
	}
	eq(t, s.Length, 1250*time.Millisecond)
	eq(t, len(s.Events), 3)
	eq(t, s.Events[0], Event{500 * time.Millisecond, "AQ", true})
	eq(t, s.Events[1], Event{750 * time.Millisecond, "A", false})
	eq(t, s.Events[2], Event{1250 * time.Millisecond, "Q", false})
}
func TestRejectsInvalidAndOutOfScope(t *testing.T) {
	for _, data := range []string{
		`{"type":"keyboard","notes":"D!0"}`, `{"type":"midi","notes":"DI0"}`,
		`{"type":"midi","notes":"DA-2"}`, `{"type":"midi","bpm":"NaN","notes":"DA0"}`,
		`{"type":"midi","notes":"DA4000000000"}`, `{"type":"midi","notes":"DA0|*0|UA90"}`,
	} {
		if _, err := parse([]byte(data)); err == nil {
			t.Errorf("parsed invalid: %s", data)
		}
	}
}
func TestCleanupAndDuplicateSuppression(t *testing.T) {
	s, e := parse([]byte("\xef\xbb\xbf" + `{"type":"midi","notes":"DAA0|DA80"}`))
	if e != nil {
		t.Fatal(e)
	}
	eq(t, len(s.Events), 2)
	eq(t, s.Events[0].Key, "A")
	eq(t, s.Events[1].Key, "A")
	eq(t, s.Events[1].Down, false)
}
func TestPauseClockAndNoLateKeys(t *testing.T) {
	s := Score{Events: []Event{{0, "AQ", true}, {time.Second, "AQ", false}, {2 * time.Second, "W", true}}, Length: 2 * time.Second}
	when := time.Unix(100, 0)
	f := &fakeOut{available: true}
	p := play(s, f, 100, when)
	if d, e := p.step(when); d || e != nil {
		t.Fatalf("%v %v", d, e)
	}
	if err := p.pause(when.Add(400 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if d, e := p.step(when.Add(4 * time.Second)); d || e != nil {
		t.Fatalf("%v %v", d, e)
	}
	if err := p.pause(when.Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if d, e := p.step(when.Add(4600 * time.Millisecond)); d || e != nil {
		t.Fatalf("%v %v", d, e)
	}
	f.available = false
	if _, e := p.step(when.Add(7 * time.Second)); e == nil {
		t.Fatal("focus loss was ignored")
	}
	p.stop()
	eq(t, f.closed, true)
	eq(t, strings.Join(f.actions, ","), "AQ:true,AQ:false,AQ:true,AQ:false")
}
func TestBundledScores(t *testing.T) {
	paths, e := filepath.Glob("../release/scores/*.json")
	if e == nil && len(paths) == 0 {
		paths, e = filepath.Glob("testdata/*.json")
	}
	if e != nil || len(paths) == 0 {
		t.Fatalf("no scores: %v", e)
	}
	for _, p := range paths {
		t.Run(filepath.Base(p), func(t *testing.T) {
			score, e := load(p)
			if e != nil {
				t.Fatal(e)
			}
			f := &fakeOut{available: true}
			start := time.Unix(200, 0)
			player := play(score, f, 100, start)
			d, e := player.step(start.Add(score.Length + time.Second))
			if !d || e != nil {
				t.Fatalf("%v %v", d, e)
			}
			eq(t, len(f.actions), len(score.Events))
			eq(t, player.heldKeys(), "")
			if score.Length < time.Minute {
				t.Fatal("incomplete song")
			}
		})
	}
}
func TestFileSizeLimit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "huge.json")
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.Truncate(maxBytes + 1); e != nil {
		t.Fatal(e)
	}
	_ = f.Close()
	if _, e = load(p); e == nil {
		t.Fatal("oversize read accepted")
	}
}

type simulatedOutput struct {
	now    time.Duration
	events []Event
}

func (o *simulatedOutput) Ready() bool { return true }
func (o *simulatedOutput) Close()      {}
func (o *simulatedOutput) Apply(k string, d bool) error {
	o.events = append(o.events, Event{o.now, k, d})
	return nil
}
func TestFullScoreSchedule(t *testing.T) {
	paths, _ := filepath.Glob("testdata/*.json")
	for _, path := range paths {
		s, e := load(path)
		if e != nil {
			t.Fatal(e)
		}
		for _, speed := range []int{75, 100, 125} {
			start := time.Unix(1, 0)
			o := new(simulatedOutput)
			p := play(s, o, speed, start)
			const interval = 2 * time.Millisecond
			for ; o.now <= s.Length*100/time.Duration(speed)+interval; o.now += interval {
				done, err := p.step(start.Add(o.now))
				if err != nil {
					t.Fatal(err)
				}
				if done {
					break
				}
			}
			eq(t, len(o.events), len(s.Events))
			for i, v := range o.events {
				want := s.Events[i]
				eq(t, v.Key, want.Key)
				eq(t, v.Down, want.Down)
				late := v.At - want.At*100/time.Duration(speed)
				if late < 0 || late > interval {
					t.Fatalf("%s event %d late by %s", path, i, late)
				}
			}
			eq(t, p.heldKeys(), "")
			t.Log(path, speed, len(o.events))
		}
	}
}
