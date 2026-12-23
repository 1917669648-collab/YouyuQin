package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"unsafe"
)

func TestAdditionalControls(t *testing.T) {
	isolatedStudio(t, false)
	h := win("CreateWindowExW", 0, pptr(unsafe.Pointer(u("COMBOBOX"))), 0, 3, 0, 0, 120, 100, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal("speed control")
	}
	defer win("DestroyWindow", h)
	ui.speedBox = h
	for _, s := range speeds {
		sendMessage.Call(h, cbAddString, 0, pptr(unsafe.Pointer(u(s))))
	}
	home.popup = speed
	home.selectOption(option + 2)
	eq(t, ui.getSpeed(), 125)
	home.click(studioOpen)
	home.popup = speed
	home.selectOption(option)
	eq(t, ui.getSpeed(), 125)
	eq(t, home.studioSpeed, 1)
	home.click(studioBack)
	eq(t, ui.getSpeed(), 125)
	var pref preferences
	pref.load(home.config)
	eq(t, pref.MainRate, 3)
	eq(t, pref.StudioRate, 1)
	home.click(studioOpen)
	home.keyDown('K')
	eq(t, home.roll.open, true)
	home.popup = toneID
	home.keyDown(46)
	eq(t, ui.dirty, false)
	home.keyDown(27)
	eq(t, home.popup, 0)
	home.click(settingsID)
	home.keyDown(46)
	eq(t, ui.dirty, false)
	home.click(settingsID)
	home.click(studioOld)
	eq(t, home.editing, true)
	ui.start(true)
	eq(t, ui.armed, false)
}
func TestAdditionalDuration(t *testing.T) {
	isolatedStudio(t, false)
	e, s, err := newEditor([]byte("{\"type\":\"midi\",\"ticks\":500,\"bpm\":120,\"author\":\"原作\",\"notes\":\"DAQ0|UA200|*60|UQ500|D@400\"}"))
	if err != nil {
		t.Fatal(err)
	}
	ui.edit, ui.score = e, s
	home.click(studioOpen)
	r := &home.roll
	for i := 0; i < 20; i++ {
		if err = r.commit(&ui, -1, &rollNote{key: 'X', start: 30000, end: 30500}); err != nil {
			t.Fatal(err)
		}
		if err = r.commit(&ui, r.selected, nil); err != nil {
			t.Fatal(err)
		}
		r.undo(&ui, -1)
		r.undo(&ui, 1)
		eq(t, ui.score.Length, s.Length)
		path := filepath.Join(t.TempDir(), "out.json")
		if err = ui.edit.exportCopy(path, "out"); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		var fields map[string]json.RawMessage
		json.Unmarshal(data, &fields)
		eq(t, string(fields["author"]), "\"原作\"")
		_, got, err := newEditor(data)
		if err != nil || !reflect.DeepEqual(got.Events, s.Events) || got.Length != s.Length {
			t.Fatal(i, err)
		}
	}
}
func TestAdditionalLongLoop(t *testing.T) {
	start := time.Now()
	r := (&mixPlan{end: sampleRate * 4}).from(128)
	r.loopA = 128
	r.loopB = sampleRate + 200
	buf := make([]int16, 512)
	total := 0
	for total < sampleRate*3600 {
		eq(t, r.render(buf), 512)
		total += 512
	}
	eq(t, r.frame, r.loopA+total%(r.loopB-r.loopA))
	t.Log("one hour simulated silent output", total, "frames", time.Since(start))
}
