package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalCollection(t *testing.T) {
	dir := os.Getenv("YOUYU_SCORES")
	if dir == "" {
		t.Skip()
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json*"))
	failed := 0
	for _, file := range files {
		b, e := readScoreFile(file)
		if e != nil {
			t.Fatal(e)
		}
		ed, s, e := newEditor(b)
		if e != nil {
			failed++
			if e.Error() != "此版只支持 AutoYuanQin 导出的 MIDI 型 JSON（type: midi）" {
				t.Log(filepath.Base(file), e)
			}
			continue
		}
		if ed.fields["youyu_warning"] != nil {
			t.Log("limited", filepath.Base(file))
		}
		o := &simulatedOutput{}
		start := time.Unix(1, 0)
		p := play(s, o, 100, start)
		for _, ev := range p.score.Events {
			o.now = ev.At
			if _, err := p.step(start.Add(ev.At)); err != nil {
				t.Fatal(err)
			}
		}
		for i, v := range o.events {
			eq(t, v, p.score.Events[i])
		}
		if p.heldKeys() != "" || len(o.events) != len(p.score.Events) {
			t.Fatal(file)
		}
	}
	t.Log("files", len(files), "failed", failed)
	if failed != 0 || len(files) == 0 {
		t.Fail()
	}
}
