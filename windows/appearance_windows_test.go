package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSingleIconAndLegacyPreference(t *testing.T) {
	icons, e := filepath.Glob("appicons/*.ico")
	if e != nil || len(icons) != 1 || filepath.Base(icons[0]) != "qizhi.ico" {
		t.Fatal(icons, e)
	}
	eq(t, binary.LittleEndian.Uint16(iconData[4:]), uint16(7))
	f := filepath.Join(t.TempDir(), "preferences.json")
	if e := os.WriteFile(f, []byte(`{"Icon":3,"MainSkin":"青夜","Selected":"原谱.json"}`), 0600); e != nil {
		t.Fatal(e)
	}
	var prefs preferences
	prefs.load(f)
	eq(t, prefs.Selected, "原谱.json")
	eq(t, prefs.Theme, skinIndex("晴岚"))
	eq(t, themes[prefs.Theme], "晴岚")
	b, _ := json.Marshal(prefs)
	if bytes.Contains(b, []byte(`"Icon"`)) {
		t.Fatal("obsolete icon preference")
	}
}
func TestEditingViewRouting(t *testing.T) {
	old := ui
	defer func() { ui = old }()
	ui = app{edit: &editor{}}
	f := front{}
	f.click(edit)
	eq(t, f.editing, true)
	f.click(settingsID)
	eq(t, f.settings, true)
	f.click(settingsID)
	eq(t, f.editing, true)
	f.click(edit)
	eq(t, f.editing, false)
}
