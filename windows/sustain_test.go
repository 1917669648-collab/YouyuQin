package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestSustainOneChordNoteAndTempo(t *testing.T) {
	e, _, err := newEditor([]byte(`{"name":"练习","instrument":"晚风圆号","type":"midi","bpm":120,"ticks":480,"description":"保留","custom":[1,2],"notes":"DAQ0|UAQ480|*60|DW240|UW240"}`))
	if err != nil {
		t.Fatal(err)
	}
	score, err := e.extend('A', 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, len(score.Events), 5)
	eq(t, score.Events[1], Event{500 * time.Millisecond, "Q", false})
	eq(t, score.Events[2], Event{time.Second, "W", true})
	eq(t, score.Events[3], Event{1500 * time.Millisecond, "W", false})
	eq(t, score.Events[4], Event{1500 * time.Millisecond, "A", false})
	b, err := e.scoreJSON(e.tokens, "练习（延音）")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	eq(t, string(fields["custom"]), "[\n    1,\n    2\n  ]")
	eq(t, string(fields["name"]), `"练习（延音）"`)
}
func TestSustainRespectsNextPress(t *testing.T) {
	e, _, err := newEditor([]byte(`{"type":"midi","notes":"DA0|UA480|DA240|UA480"}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.extend('A', 0, 250)
	if err == nil {
		t.Fatal("accepted sustain into the next strike")
	}
	eq(t, e.spans('A')[0].to, uint64(480))
}
func TestLongKeyIsHeldUntilRelease(t *testing.T) {
	e, _, err := newEditor([]byte(`{"type":"midi","bpm":120,"notes":"DQ0|UQ480"}`))
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.extend('Q', 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	fake := &fakeOut{available: true}
	p := play(s, fake, 100, now)
	p.step(now)
	p.step(now.Add(time.Second))
	eq(t, len(fake.actions), 1)
	eq(t, p.heldKeys(), "Q")
	p.step(now.Add(1500 * time.Millisecond))
	eq(t, len(fake.actions), 2)
	eq(t, fake.actions[1], "Q:false")
	eq(t, p.heldKeys(), "")
}

func TestSustainMillisecondsThroughTempoChange(t *testing.T) {
	e, _, err := newEditor([]byte(`{"type":"midi","bpm":120,"notes":"DAQ0|UA480|UQ96|*60|DW96|UW240"}`))
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.extend('A', 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range s.Events {
		if n.Key == "A" && !n.Down {
			eq(t, n.At, 800*time.Millisecond)
			return
		}
	}
	t.Fatal("did not find moved release")
}
func TestSustainRemovesDuplicateRelease(t *testing.T) {
	e, _, err := newEditor([]byte(`{"type":"midi","bpm":120,"notes":"DA0|UA480|UA48|D@48"}`))
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.extend('A', 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, len(s.Events), 2)
	eq(t, s.Events[1].At, 700*time.Millisecond)
}

func TestBundledScoreSustainMovesOnlyOneRelease(t *testing.T) {
	files, err := filepath.Glob("../release/scores/*.json")
	if err == nil && len(files) == 0 {
		files, err = filepath.Glob("testdata/*.json")
	}
	if err != nil || len(files) == 0 {
		t.Fatal("missing scores")
	}
	keyEvents := func(s Score) map[string][]time.Duration {
		got := map[string][]time.Duration{}
		for _, ev := range s.Events {
			for _, key := range ev.Key {
				id := string(key)
				if ev.Down {
					id += " down"
				} else {
					id += " up"
				}
				got[id] = append(got[id], ev.At)
			}
		}
		return got
	}
	for _, p := range files {
		b, err := readScoreFile(p)
		if err != nil {
			t.Fatal(err)
		}
		e, before, err := newEditor(b)
		if err != nil {
			t.Fatal(err)
		}
		target := byte('A')
		idx := len(e.spans(target)) - 1
		if idx < 0 {
			t.Fatal("no editable A")
		}
		after, err := e.extend(target, idx, 100)
		if err != nil {
			t.Fatal(err)
		}
		orig, changed := keyEvents(before), keyEvents(after)
		eq(t, len(orig), len(changed))
		for k, oldTimes := range orig {
			eq(t, len(oldTimes), len(changed[k]))
			for i, oldTime := range oldTimes {
				if k == "A up" && i == idx {
					diff := changed[k][i] - oldTime
					if diff < 98*time.Millisecond || diff > 102*time.Millisecond {
						t.Fatalf("wrong sustain: %v", diff)
					}
				} else {
					eq(t, oldTime, changed[k][i])
				}
			}
		}
	}
}
