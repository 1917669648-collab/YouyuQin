package main

import (
	"strings"
	"testing"
	"time"
)

func TestBetterFormats(t *testing.T) {
	for _, tc := range []struct {
		data  string
		ms    int
		first string
	}{
		{`{"notes":"(qa)[4] | @[8]e[8-*]"}`, 1125, "QA"},
		{`{"type":"yuanqin","notes":"Q[4-8.3]W[4-8.3]E[4-8.$]"}`, 500, "Q"},
		{`{"type":"yuanqin","notes":"Q[4]D[4-#]E[4]"}`, 1000, "Q"},
		{`{"type":"yuanqin","notes":"%[60-%]Q[4]"}`, 1000, "Q"},
		{`{"type":"keyboard","bpm":500,"notes":"(AQ)- [WE]/T"}`, 600, "AQ"},
		{`{"type":"keyboard","notes":"Q-Q[AW] "}`, 2500, "Q"},
		{`{"type":"midi","notes":"DK0|UK480|DQ0|UQ480"}`, 1000, "Q"},
		{`{"notes":"(1Z)[4]()[8]2[8]"}`, 1000, "Z"},
	} {
		ed, s, e := newEditor([]byte(tc.data))
		if e != nil {
			t.Fatal(tc.data, e)
		}
		eq(t, s.Length, time.Duration(tc.ms)*time.Millisecond)
		eq(t, s.Events[0].Key, tc.first)
		for _, v := range s.Events {
			for _, k := range v.Key {
				if !strings.ContainsRune(keys, k) {
					t.Fatal(k)
				}
			}
		}
		flat, e := ed.scoreJSON(ed.tokens, "test")
		if e != nil {
			t.Fatal(e)
		}
		out, e := parseBase(flat)
		if e != nil {
			t.Fatal(e)
		}
		eq(t, out.Length, s.Length)
	}
	for _, raw := range []string{`{"notes":"Q[0]"}`, `{"type":"keyboard","notes":"[AQ"}`, `{"notes":"(Q)[4-8.3]"}`} {
		if _, e := parse([]byte(raw)); e == nil {
			t.Fatal(raw)
		}
	}
}
