package main

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPrivilegeCheck(t *testing.T) {
	if localLevel == 0 {
		t.Fatal("cannot query own integrity level")
	}
	eq(t, checkLevel(8192, 12288), lower)
	eq(t, checkLevel(12288, 12288), nil)
	eq(t, checkLevel(12288, 8192), nil)
}
func TestLiveIdentityReadOnly(t *testing.T) {
	s := os.Getenv("YOUYU_TEST_HWND")
	if s == "" {
		t.Skip()
	}
	h, e := strconv.ParseUint(s, 10, 64)
	if e != nil {
		t.Fatal(e)
	}
	w, pid, err := inspectGame(uintptr(h))
	t.Log(w, pid, localLevel, err)
	if w == 0 || pid == 0 || (err != nil && err != lower) {
		t.Fatal("game identity check failed")
	}
}
func TestMonitorCounts(t *testing.T) {
	g := &gameOut{inject: func(in []kinput) uintptr { return 1 }}
	if g.send("AQ", true) == nil {
		t.Fatal("short write")
	}
	m := monitor{output: g, presses: 2}
	a := app{sideVK: 5}
	s := m.text(&a, nil)
	for _, part := range []string{"侧键 后退  2 次", "1/2", "持键 A"} {
		if !strings.Contains(s, part) {
			t.Fatal(s)
		}
	}
	g.Close()
	if !strings.Contains(m.text(&a, lower), "权限不足") {
		t.Fatal("missing warning")
	}
}
func TestMonitorWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	inst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	font, _, _ := gdi32.NewProc("GetStockObject").Call(17)
	m := monitor{}
	m.init(inst, font)
	if m.window == 0 {
		t.Fatal("no monitor")
	}
	defer user32.NewProc("DestroyWindow").Call(m.window)
	a := app{armed: true, score: Score{Events: []Event{{0, "Q", true}}}, last: "倒计时测试（不发送）"}
	m.refresh(&a, time.Now())
	style, _, _ := user32.NewProc("GetWindowLongW").Call(m.window, ^uintptr(19))
	eq(t, style&0x080800a8, uintptr(0x080800a8))
	v, _, _ := user32.NewProc("IsWindowVisible").Call(m.window)
	if v == 0 {
		t.Fatal("hidden")
	}
	w, _, _ := fore.Call()
	if w == m.window {
		t.Fatal("monitor took focus")
	}
}
