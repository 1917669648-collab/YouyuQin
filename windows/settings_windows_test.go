package main

import (
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestSearchAndBindings(t *testing.T) {
	f := front{config: filepath.Join(t.TempDir(), "prefs.json")}
	f.lib.songs = []song{{name: "卡农", instrument: "琴"}, {name: "Canon", path: "卡农.json"}, {name: "月"}}
	f.query = "卡农"
	eq(t, len(f.matches()), 1)
	f.query = "卡农 CAN"
	eq(t, len(f.matches()), 0)
	f.query = "CAN on"
	eq(t, f.matches()[0], 1)
	f.prefs.Bindings = defaultKeys
	f.recording = 5
	defer func() { ui.sideVK = 0 }()
	for _, vk := range []int{119, 120, 81, 38} {
		f.bind(vk)
		eq(t, f.recording, 5)
	}
	f.bind(117)
	eq(t, f.prefs.Bindings[4], 117)
	var p preferences
	p.load(f.config)
	eq(t, p.Bindings[4], 117)
	f.recording = 5
	f.bind(46)
	eq(t, f.prefs.Bindings[4], 0)
}
func TestLocalPictures(t *testing.T) {
	for _, jpg := range []bool{true, false} {
		file, e := os.CreateTemp(t.TempDir(), "pic")
		if e != nil {
			t.Fatal(e)
		}
		m := image.NewRGBA(image.Rect(0, 0, 90, 130))
		if jpg {
			e = jpeg.Encode(file, m, nil)
		} else {
			e = saveImage(file, m)
		}
		file.Close()
		if e != nil {
			t.Fatal(e)
		}
		im, e := loadBackground(file.Name())
		if e != nil {
			t.Fatal(e)
		}
		eq(t, im.Bounds(), m.Bounds())
	}
}
