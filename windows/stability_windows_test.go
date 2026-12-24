package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func isolatedStudio(t *testing.T, dev bool) {
	runtime.LockOSThread()
	prev, a := home, ui
	t.Cleanup(func() { ui.halt("end"); home, ui = prev, a; runtime.UnlockOSThread() })
	dir := t.TempDir()
	if dev {
		silentBank(t, dir, timbres[1])
		silentBank(t, dir, timbres[2])
	}
	home = front{config: filepath.Join(dir, "preferences.json")}
	ui = *rollFixture(t)
	home.scanBanks()
}
func TestFixCue(t *testing.T) {
	isolatedStudio(t, false)
	for _, cue := range []time.Duration{0, 250 * time.Millisecond} {
		ui.cue = cue
		home.click(studioOpen)
		home.roll.chooseLoop(400*time.Millisecond, 800*time.Millisecond, ui.score.Length)
		home.click(stop)
		home.click(studioBack)
		now := time.Now()
		ui.launch(&simulatedOutput{}, now)
		if ui.active.pos(now) != cue || ui.active.loopB != 0 {
			t.Errorf("wanted %v got %v", cue, ui.active.pos(now))
		}
		ui.halt("stop")
	}
}
func TestFixBlockedGame(t *testing.T) {
	isolatedStudio(t, false)
	home.click(studioOpen)
	ui.start(true)
	if ui.armed {
		t.Fatal("armed in studio")
	}
}
func TestFixTail(t *testing.T) {
	a := rollFixture(t)
	var r rollState
	r.reset(a)
	before := a.score.Length
	for i := 0; i < 100; i++ {
		for j, n := range []*rollNote{{key: 'Z', start: 30000, end: 30500}, {key: 'Z', start: 2000, end: 2500}, {key: 'Z', start: 2000, end: 2100}, nil} {
			if err := r.commit(a, r.selected, n); err != nil {
				t.Fatal(err)
			}
			want := before
			if n != nil {
				want = a.edit.atTick(n.end)
			}
			if a.score.Length != want {
				t.Errorf("op%d %v != %v", j, a.score.Length, want)
				if n == nil {
					return
				}
			}
		}
		r.undo(a, -1)
		r.undo(a, 1)
		eq(t, a.score.Length, before)
	}
}
func TestFixName(t *testing.T) {
	isolatedStudio(t, false)
	home.click(studioOpen)
	r := &home.roll
	for _, name := range []string{"副本 B", "另存 · C"} {
		dst := filepath.Join(t.TempDir(), name+".json")
		if err := ui.edit.exportCopy(dst, name); err != nil {
			t.Fatal(err)
		}
		ui.adoptCopy(name)
		if err := r.commit(&ui, 0, nil); err != nil {
			t.Fatal(err)
		}
		for _, delta := range []int{0, -1, 1} {
			if delta != 0 {
				r.undo(&ui, delta)
			}
			var got string
			json.Unmarshal(ui.edit.fields["name"], &got)
			if got != name || ui.score.Name != name || ui.dirty != (delta != -1) || home.selected != -1 {
				t.Errorf("identity %q %q dirty %v", got, ui.score.Name, ui.dirty)
			}
		}
		if ui.edit.exportCopy(dst, "bad") == nil {
			t.Fatal("overwritten")
		}
	}
}
func TestFixPause(t *testing.T) {
	if os.Getenv("YYQ_CHECK_DEVICE") != "1" {
		t.Skip()
	}
	isolatedStudio(t, true)
	home.click(studioOpen)
	r := &home.roll
	r.chooseLoop(120*time.Millisecond, 800*time.Millisecond, ui.score.Length)
	home.click(listen)
	time.Sleep(120 * time.Millisecond)
	home.click(listen)
	if ui.active == nil {
		t.Fatal(ui.last)
	}
	at := ui.active.pos(time.Now())
	for _, id := range []int{studioLoop, studioLoop, studioClear} {
		home.click(id)
		if ui.active == nil || ui.active.pausedAt.IsZero() {
			t.Fatal("lost pause")
		}
		if d := ui.active.pos(time.Now()) - at; d > time.Millisecond || d < -time.Millisecond {
			t.Fatal(d)
		}
	}
}
func TestFixCancelResize(t *testing.T) {
	isolatedStudio(t, false)
	home.click(studioOpen)
	r := &home.roll
	n := r.notes[0]
	r.span = 1000
	_, x := r.bounds(n)
	x -= 2
	pt := func(x int) uintptr { return uintptr(px(x+shift)) | uintptr(px(top+rowTop+13*rowHeight+6))<<16 }
	home.rollMouse(0, 0x201, 0, pt(x))
	home.rollMouse(0, 0x200, 0, pt(x+80))
	home.rollMouse(0, 0x202, 0, pt(x))
	if !reflect.DeepEqual(r.notes[0], n) || ui.dirty {
		t.Fatal("drag back still changed note")
	}
}
func TestFixStaleLibrary(t *testing.T) {
	root := t.TempDir()
	l := library{dir: filepath.Join(root, "lib")}
	src := filepath.Join(root, "copy.json")
	a := rollFixture(t)
	if e := a.edit.exportCopy(src, "A"); e != nil {
		t.Fatal(e)
	}
	i, _, e := l.add(src)
	if e != nil {
		t.Fatal(e)
	}
	other := l.songs[i].path
	if e = os.WriteFile(other, []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	j, _, e := l.add(src)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = load(l.songs[j].path); e != nil {
		t.Fatal("reused stale library entry", e)
	}
}
func TestFixSpeedIsolation(t *testing.T) {
	isolatedStudio(t, false)
	ui.speed = 125
	home.click(studioOpen)
	home.popup = speed
	home.selectOption(option)
	home.click(studioBack)
	eq(t, ui.speed, 125)
	home.click(studioOpen)
	home.popup = speed
	_, i, _, _ := home.options()
	eq(t, i, 0)
}
func TestFixPopupGuard(t *testing.T) {
	isolatedStudio(t, false)
	home.popup = toneID
	ui.start(true)
	if ui.armed {
		t.Fatal("armed inside popup")
	}
}

type usageSample struct {
	GDI, Handles, Workers int
	HeapKiB               uint64
}

func usage() usageSample {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	var handles uint32
	kernel32.NewProc("GetProcessHandleCount").Call(^uintptr(0), pptr(unsafe.Pointer(&handles)))
	return usageSample{int(win("GetGuiResources", ^uintptr(0), 0)), int(handles), runtime.NumGoroutine(), m.HeapAlloc / 1024}
}
func TestStressDevice100(t *testing.T) {
	if os.Getenv("YYQ_CHECK_DEVICE") != "1" {
		t.Skip()
	}
	isolatedStudio(t, true)
	dir := filepath.Dir(home.config)
	for _, tone := range timbres[3:10] {
		silentBank(t, dir, tone)
	}
	home.scanBanks()
	var base usageSample
	start := time.Now()
	for i := 0; i <= 100; i++ {
		home.click(studioOpen)
		r := &home.roll
		r.chooseLoop(time.Duration(i+1)*time.Millisecond, time.Duration(112+i*3)*time.Millisecond, ui.score.Length)
		home.prefs.PreviewTone = timbres[1+i%9].id
		home.click(listen)
		if ui.active == nil {
			t.Fatal(i, ui.last)
		}
		home.click(listen)
		prev := ui.active.out.(*sampleOut)
		home.changeTone(timbres[1+(i+1)%9].id, false)
		if prev.handle != 0 || prev.ring != nil {
			t.Fatal("old device retained")
		}
		if err := ui.retime(&home, []int{75, 100, 125}[i%3]); err != nil {
			t.Fatal(err)
		}
		home.click(studioClear)
		if ui.active == nil || ui.active.pausedAt.IsZero() || ui.active.loopB != 0 {
			t.Fatal(i)
		}
		home.click(listen)
		prev = ui.active.out.(*sampleOut)
		home.click(stop)
		home.click(studioBack)
		if prev.handle != 0 || prev.ring != nil || ui.active != nil || clock.quit != nil || r.open || len(failedAudioBuffers) > 0 {
			t.Fatal("leak", i)
		}
		if i == 0 {
			time.Sleep(100 * time.Millisecond)
			base = usage()
		}
		if i%25 == 0 {
			t.Logf("%d %+v", i, usage())
		}
	}
	time.Sleep(300 * time.Millisecond)
	end := usage()
	t.Logf("elapsed=%v start=%+v end=%+v", time.Since(start), base, end)
	if end.Workers > base.Workers+3 || end.Handles > base.Handles+16 || end.GDI > base.GDI+3 || end.HeapKiB > base.HeapKiB+12288 {
		t.Fatal("unexpected resource growth")
	}
}
func TestStressStudioUI(t *testing.T) {
	isolatedStudio(t, false)
	old := scale
	defer func() { scale = old }()
	start := time.Now()
	for i := 0; i < 100; i++ {
		home.click(studioOpen)
		home.click(studioBack)
		if ui.active != nil || home.roll.open || home.editing {
			t.Fatal("stale")
		}
	}
	t.Log("100 enter/leave", time.Since(start))
	home.click(studioOpen)
	for _, sc := range []float64{1, 1.25, 1.5, 1.75, 2} {
		scale = sc
		pic := bitmap(px(clientWidth), px(top+600))
		gd("SetViewportOrgEx", uintptr(pic.dc), arg(px(shift)), arg(px(top)), 0)
		for j := 0; j < 3; j++ {
			home.prefs.Theme = j
			home.draw(pic.dc)
			eq(t, home.hit(px(730), px(20)), studioExport)
			eq(t, home.hit(px(128), px(490)), studioLoop)
			home.popup = toneID
			home.draw(pic.dc)
			eq(t, home.hit(px(432), px(79)), option)
			home.popup = 0
		}
		for _, m := range []uint32{8, 0x215, 0x1f} {
			pt := uintptr(px(shift+132)) | uintptr(px(top+rowTop+5))<<16
			home.rollMouse(0, 0x201, 0, pt)
			if home.roll.drag == 0 || home.roll.ghost.key != 'U' {
				t.Fatal(sc)
			}
			home.rollMouse(0, m, 0, pt)
			if home.roll.drag != 0 || ui.dirty {
				t.Fatal("capture lost")
			}
		}
		pic.close()
	}
	pic := bitmap(px(clientWidth), px(top+600))
	defer pic.close()
	home.draw(pic.dc)
	base := usage()
	start = time.Now()
	for i := 0; i < 120; i++ {
		home.draw(pic.dc)
	}
	gd("GdiFlush")
	end := usage()
	t.Logf("120 draws @200%% %v start=%+v end=%+v", time.Since(start), base, end)
	if end.GDI > base.GDI+2 {
		t.Fatal("gdi growth")
	}
}
func TestStressLargeRoll(t *testing.T) {
	data := []byte("{\"type\":\"midi\",\"ticks\":500,\"extension\":{\"value\":17},\"notes\":\"" + strings.Repeat("DAQ10|UAQ40|", 24000) + "D@100\"}")
	start := time.Now()
	e, s, err := newEditor(data)
	if err != nil {
		t.Fatal(err)
	}
	var r rollState
	a := &app{edit: e, score: s}
	r.reset(a)
	t.Log("open", len(r.notes), time.Since(start))
	start = time.Now()
	for i := 0; i < 5; i++ {
		n := r.notes[12000]
		n.end--
		if err := r.commit(a, 12000, &n); err != nil {
			t.Fatal(err)
		}
		r.undo(a, -1)
		r.undo(a, 1)
	}
	t.Log("5 edits + undo/redo", time.Since(start), usage())
	if !reflect.DeepEqual(e.fields["extension"], a.edit.fields["extension"]) {
		t.Fatal("metadata")
	}
}
func TestStressExport(t *testing.T) {
	a := rollFixture(t)
	dir := t.TempDir()
	for i := 0; i < 100; i++ {
		name := fmt.Sprintf("曲名·%d %s", i, strings.Repeat("星", 80))
		path := filepath.Join(dir, name+".json")
		if e := a.edit.exportCopy(path, name); e != nil {
			t.Fatal(e)
		}
		data, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		ed, s, e := newEditor(data)
		if e != nil || s.Name != name || s.Length != a.score.Length || !reflect.DeepEqual(a.score.Events, s.Events) {
			t.Fatal(i, e)
		}
		a.edit = ed
	}
}

func TestFixStudioHandoff(t *testing.T) {
	isolatedStudio(t, false)
	for _, route := range []string{"button", "side", "custom"} {
		ui.cue = 250 * time.Millisecond
		home.click(studioOpen)
		home.roll.chooseLoop(400*time.Millisecond, 800*time.Millisecond, ui.score.Length)
		home.click(stop)
		home.click(studioBack)
		if route == "button" {
			ui.start(true)
			if !ui.armed {
				t.Fatal(route)
			}
			ui.armed = false
		} else {
			gate := sideGate{}
			if sideDecision(gate.press(true), true, true, false, false) != sideStart || gate.press(true) {
				t.Fatal(route)
			}
			ui.speed = 100
		}
		now := time.Now()
		ui.launch(&simulatedOutput{}, now)
		eq(t, ui.active.pos(now), 250*time.Millisecond)
		eq(t, ui.active.loopB, time.Duration(0))
		ui.halt("end")
	}
	home.click(studioOpen)
	if err := home.roll.commit(&ui, 0, nil); err != nil {
		t.Fatal(err)
	}
	s := ui.score
	home.click(studioBack)
	if !ui.dirty || home.advance(nil, false) {
		t.Fatal("lost edit")
	}
	state := updateState{offer: &updateInfo{}}
	state.click(installID)
	if state.running || !ui.dirty {
		t.Fatal("update")
	}
	ui.speed = 100
	ui.launch(&simulatedOutput{}, time.Now())
	if !reflect.DeepEqual(ui.active.score, spaceRepeats(s, 100)) {
		t.Fatal("wrong score")
	}
}
func TestFixLoopFailure(t *testing.T) {
	if os.Getenv("YYQ_CHECK_DEVICE") != "1" {
		t.Skip()
	}
	isolatedStudio(t, true)
	home.prefs.PreviewTone = "Lyre"
	home.click(studioOpen)
	home.roll.chooseLoop(0, 500*time.Millisecond, ui.score.Length)
	home.click(listen)
	home.click(listen)
	old := ui.active
	if old == nil {
		t.Fatal(ui.last)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(home.config), "preview-banks", "Lyre.yyqpcm")); err != nil {
		t.Fatal(err)
	}
	home.click(studioClear)
	if old != ui.active || !home.roll.loop || !old.out.Ready() || old.pausedAt.IsZero() {
		t.Fatal("rollback failed")
	}
}
func TestFixUpdateLine(t *testing.T) {
	if pcBuild != 1003 || pcVersion != "1.0.3" {
		t.Fatal(pcBuild, pcVersion)
	}
	for _, v := range []string{"1.0.0", "0.9.2", "1.0.1-test", "1.0.2-test", "1.0.2", "1.0.3-test", "1.0.3"} {
		if canUpgrade(&updateInfo{Version: v, Build: 1004, Min: 10, Asset: "YouyuQin-" + edition + ".exe"}) {
			t.Fatal(v)
		}
	}
	if !canUpgrade(&updateInfo{Version: "1.0.4", Build: 1004, Min: 10, Asset: "YouyuQin-" + edition + ".exe"}) {
		t.Fatal("stable")
	}
}
