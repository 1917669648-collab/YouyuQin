package main

import (
	"os"
	"strings"
	"testing"
)

// Neither gameplay entry point may require or register a global keyboard hotkey.
func TestNoGlobalHotkeyPrerequisite(t *testing.T) {
	source, e := os.ReadFile("main_windows.go")
	if e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{"RegisterHotKey", "WM_HOTKEY", "wmHotkey", "registerGameHotkeys", "hasF8", "hasF9"} {
		if strings.Contains(string(source), bad) {
			t.Fatalf("Windows player reintroduced a global shortcut dependency: %s", bad)
		}
	}
}
