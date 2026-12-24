package main

import (
	"strings"
	"testing"
)

func TestMobileChecks(t *testing.T) {
	isolatedStudio(t, false)
	var notes []rollNote
	for i := 0; i < 11; i++ {
		notes = append(notes, rollNote{key: keys[i], end: 120})
	}
	if len(scanTouch(ui.edit, notes[:10], 2).marks) != 0 || !strings.Contains(scanTouch(ui.edit, notes, 2).marks[0], "11") {
		t.Fatal("polyphony")
	}
	duo := []rollNote{{key: 'Q', end: 100}, {key: 'Q', start: 132, end: 180}}
	if len(scanTouch(ui.edit, duo, 2).marks) != 0 || len(scanTouch(ui.edit, duo, 3).marks) != 1 {
		t.Fatal("speed")
	}
	home.click(studioOpen)
	home.click(studioCheck)
	if !home.roll.mobileCheck || ui.dirty {
		t.Fatal("toggle")
	}
	home.click(studioCheck)
	if home.roll.mobileCheck {
		t.Fatal("off")
	}
}
func TestEditionIsolation(t *testing.T) {
	isolatedStudio(t, false)
	home.click(studioOpen)
	if home.roll.open != (edition == "Studio") || editionManifest() != "yyq-windows-"+edition+".json" {
		t.Fatal("edition")
	}
	for _, target := range []string{"Studio", "Play"} {
		if canUpgrade(&updateInfo{Version: "1.0.4", Build: 1004, Min: 10, Asset: "YouyuQin-" + target + ".exe"}) != (target == edition) {
			t.Fatal(target)
		}
	}
}
