package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestLibraryImports(t *testing.T) {
	root := t.TempDir()
	lib := library{dir: filepath.Join(root, "songs")}
	a := filepath.Join(root, "琴谱.JSON")
	one := []byte(`{"type":"midi","name":"曲一","notes":"DQ0~200|UQ240"}`)
	if err := os.WriteFile(a, one, 0600); err != nil {
		t.Fatal(err)
	}
	i, newly, err := lib.add(a)
	if err != nil || !newly || i != 0 {
		t.Fatal(i, err)
	}
	eq(t, lib.songs[0].duration, 450*time.Millisecond)
	_, newly, err = lib.add(a)
	if err != nil || newly {
		t.Fatal("duplicate")
	}
	os.WriteFile(a, []byte(`{"type":"midi","name":"曲二","notes":"DW0|UW240"}`), 0600)
	i, newly, err = lib.add(a)
	if err != nil || !newly || i != 1 {
		t.Fatal(i, err)
	}
	b, _ := os.ReadFile(lib.songs[0].path)
	eq(t, string(b), string(one))
	os.WriteFile(a, []byte(`{"type":"midi","notes":"DI0"}`), 0600)
	for _, p := range []string{a, a + ".exe", `\\server\share\x.json`, `C:\x:bad.json`} {
		if _, _, e := lib.add(p); e == nil {
			t.Fatal(p)
		}
	}
	eq(t, lib.scan(), 0)
	eq(t, len(lib.songs), 2)
}
func TestCustomSkinAndPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	before := len(skins)
	defer func() { skins = skins[:before]; themes = themes[:before]; hudThemes = hudThemes[:before+1] }()
	loadSkins("../themes")
	i := skinIndex("紫霄")
	if i < 0 {
		t.Fatal("missing theme")
	}
	p := preferences{Theme: i, Selected: "曲一.json"}
	eq(t, p.skin(), i)
	p.Overlay = 1
	eq(t, p.skin(), 0)
	if e := p.save(path); e != nil {
		t.Fatal(e)
	}
	var q preferences
	q.load(path)
	eq(t, q.Theme, i)
	eq(t, q.skin(), 0)
	eq(t, q.Selected, p.Selected)
	if _, _, ok := parseSkin([]byte(`{"name":"无效"}`)); ok {
		t.Fatal("accepted missing colors")
	}
}
func TestDropMessageAndSwitch(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old, player, monitor := home, ui, hud
	defer func() { home = old; ui = player; hud = monitor }()
	root := t.TempDir()
	home = front{selected: -1, config: filepath.Join(root, "prefs.json"), lib: library{dir: filepath.Join(root, "songs")}}
	var data []uint16
	for _, key := range []string{"Q", "W", "E", "R", "Y","U","T"} {
		path := filepath.Join(root, "测试 "+key+".json")
		if e := os.WriteFile(path, []byte(`{"type":"midi","name":"`+key+`","notes":"D`+key+`0|U`+key+`240"}`), 0600); e != nil {
			t.Fatal(e)
		}
		data = append(data, syscall.StringToUTF16(path)...)
	}
	data = append(data, 0)
	h, _, _ := kernel32.NewProc("GlobalAlloc").Call(0x42, uintptr(20+2*len(data)))
	if h == 0 {
		t.Fatal("HDROP allocation")
	}
	header := [5]uint32{20, 0, 0, 0, 1}
	ptr, _, _ := kernel32.NewProc("GlobalLock").Call(h)
	kernel32.NewProc("RtlMoveMemory").Call(ptr, uintptr(unsafe.Pointer(&header)), 20)
	kernel32.NewProc("RtlMoveMemory").Call(ptr+20, uintptr(unsafe.Pointer(&data[0])), uintptr(2*len(data)))
	kernel32.NewProc("GlobalUnlock").Call(h)
	frontProc(0, 0x233, h, 0)
	eq(t, len(home.lib.songs), 7)
	eq(t, home.page, 1)
	eq(t, ui.score.Name, "T")
	home.click(previous)
	eq(t, home.page, 0)
	home.click(row + 1)
	eq(t, ui.score.Name, "W")
	eq(t, home.selected, 1)
	home.click(perform)
	eq(t, ui.armed, true)
	home.click(row)
	eq(t, ui.armed, false)
	eq(t, ui.score.Name, "Q")
	var prefs preferences
	prefs.load(home.config)
	if !strings.Contains(prefs.Selected, "Q.json") {
		t.Fatal(prefs)
	}
}
func TestSkinMenus(t *testing.T) {
	f := front{config: filepath.Join(t.TempDir(), "prefs.json")}
	f.click(theme)
	f.click(option + 1)
	eq(t, f.prefs.Theme, 1)
	eq(t, f.prefs.skin(), 1)
	f.click(mini)
	f.click(option + 1)
	eq(t, f.prefs.Theme, 1)
	eq(t, f.prefs.skin(), 0)
	f.click(mini)
	f.click(option)
	eq(t, f.prefs.skin(), 1)
}
