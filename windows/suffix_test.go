package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSuffixOnlySelectedKeysInChord(t *testing.T) {
	data := []byte(`{"name":"后缀","type":"midi","bpm":120,"ticks":480,"notes":"DAQ0~Q:200|UAQ240|DW120|UW240"}`)
	e, s, err := newEditor(data)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, e.annotated, true)
	var q, w, a []time.Duration
	for _, v := range s.Events {
		if strings.Contains(v.Key, "Q") {
			q = append(q, v.At)
		}
		if strings.Contains(v.Key, "A") {
			a = append(a, v.At)
		}
		if strings.Contains(v.Key, "W") {
			w = append(w, v.At)
		}
	}
	eq(t, q[0], time.Duration(0))
	eq(t, q[1], 450*time.Millisecond)
	eq(t, a[1], 250*time.Millisecond)
	eq(t, w[0], 375*time.Millisecond)
	eq(t, w[1], 625*time.Millisecond)
	flat, err := e.scoreJSON(e.tokens, "兼容版")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(flat), "~") {
		t.Fatal("export retained nonstandard suffix")
	}
	ordinary, err := parseBase(flat)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, fmt.Sprint(ordinary.Events), fmt.Sprint(s.Events))
}
func TestSuffixTempoAndSameKeyClamp(t *testing.T) {
	data := []byte(`{"type":"midi","bpm":120,"ticks":480,"notes":"DQ0~500|UQ240|*60|DQ240|UQ240"}`)
	s, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, s.Events[0].At, 0*time.Millisecond)
	eq(t, s.Events[2].At, 750*time.Millisecond)
	d := s.Events[2].At - s.Events[1].At
	if d < 30*time.Millisecond || d > 33*time.Millisecond {
		t.Fatalf("bad gap: %s", d)
	}
}
func TestSuffixRejectsMalformedAndUnpaired(t *testing.T) {
	for _, s := range []string{"DAQ0~200|UAQ20", "DQ0~200", "UQ0~200", "DQ0~-200|UQ20", "DQ0~W:200|UQ20", "DQ0~Q:200,Q:200|UQ20", "DQ0|DQ100~200|UQ20", "DQ0~5001|UQ20"} {
		if _, err := parse([]byte(fmt.Sprintf(`{"type":"midi","notes":%q}`, s))); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}
func TestSuffixNoAutomaticChangeToLegacyScores(t *testing.T) {
	b := []byte(`{"type":"midi","name":"~ title","notes":"DQ0|UQ240"}`)
	flat, annotated, e := compileSustain(b)
	if e != nil {
		t.Fatal(e)
	}
	eq(t, annotated, false)
	eq(t, string(b), string(flat))
}
