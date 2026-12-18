package main

import (
	"bytes"
	"image/png"
	"path/filepath"
	"testing"
)

func TestQizhiTheme(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	f := front{config: path}
	f.prefs.load(path)
	if !f.prefs.qizhiArt() {
		t.Fatal("missing default art")
	}
	q := skinIndex("祁栀")
	eq(t, f.prefs.skin(), q)
	eq(t, hudThemes[q+1], "祁栀")
	if skins[q].glow == skins[0].glow {
		t.Fatal("missing HUD palette")
	}
	f.click(mini)
	f.click(option + 1)
	eq(t, f.prefs.skin(), 0)
	f.click(theme)
	f.click(option)
	eq(t, f.prefs.qizhiArt(), false)
	f.click(theme)
	f.click(option + q)
	var restored preferences
	restored.load(path)
	eq(t, restored.qizhiArt(), true)
	eq(t, restored.skin(), 0)
	restored.Background = true
	eq(t, restored.qizhiArt(), false)
	cfg, e := png.DecodeConfig(bytes.NewReader(qizhiPNG))
	if e != nil || cfg.Width <= cfg.Height {
		t.Fatal("invalid illustration", e)
	}
}
