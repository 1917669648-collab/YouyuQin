//go:build windows && amd64

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var gdi32 = syscall.NewLazyDLL("gdi32.dll")
var winmm = syscall.NewLazyDLL("winmm.dll")
var dlg = syscall.NewLazyDLL("comdlg32.dll")
var sendInput = user32.NewProc("SendInput")
var fore = user32.NewProc("GetForegroundWindow")
var winPID = user32.NewProc("GetWindowThreadProcessId")
var openProc = kernel32.NewProc("OpenProcess")
var inspect = kernel32.NewProc("QueryFullProcessImageNameW")
var closeHandle = kernel32.NewProc("CloseHandle")
var asyncKeyState = user32.NewProc("GetAsyncKeyState")
var defWindow = user32.NewProc("DefWindowProcW")
var postMessage = user32.NewProc("PostMessageW")
var sendMessage = user32.NewProc("SendMessageW")
var setText = user32.NewProc("SetWindowTextW")
var show = user32.NewProc("ShowWindow")
var getFile = dlg.NewProc("GetOpenFileNameW")
var saveFile = dlg.NewProc("GetSaveFileNameW")
var midiShort = winmm.NewProc("midiOutShortMsg")

const wmCommand = 0x111
const wmTimer = 0x113
const wmClose = 0x10
const wmDestroy = 2
const idOpen = 100
const idPreview = 101
const idGame = 102
const idPause = 103
const idStop = 104
const idSpeed = 105
const idSide = 106
const idNoteKey = 107
const idNoteTime = 108
const idLength = 109
const idExtend = 110
const idSave = 111
const wsChild = 0x40000000
const wsVisible = 0x10000000
const wsTab = 0x00010000
const wmSetFont = 0x30
const cbAddString = 0x143
const cbSetCurSel = 0x14E
const cbGetCurSel = 0x147
const cbReset = 0x14B

func u(s string) *uint16 {
	s = strings.ReplaceAll(s, "\x00", " ")
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func put(h uintptr, s string)       { setText.Call(h, uintptr(unsafe.Pointer(u(s)))) }
func pptr(p unsafe.Pointer) uintptr { return uintptr(p) }

type wndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}
type point struct{ X, Y int32 }
type msg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pos            point
	Private        uint32
}
type openName struct {
	Size                      uint32
	Owner, Instance           uintptr
	Filter, CustomFilter      *uint16
	MaxCustom, FilterIndex    uint32
	File                      *uint16
	MaxFile                   uint32
	FileTitle                 *uint16
	MaxFileTitle              uint32
	InitialDir, Title         *uint16
	Flags                     uint32
	FileOffset, FileExtension uint16
	DefaultExt                *uint16
	Custom, Hook              uintptr
	Template                  *uint16
	Reserved                  uintptr
	ReservedSize, FlagsEx     uint32
}
type kinput struct {
	Kind, Pad0         uint32
	VK, Scan           uint16
	Flags, Stamp, Pad1 uint32
	Extra              uintptr
	Tail               uint64
}
type gameOut struct {
	window              uintptr
	pid                 uint32
	pressed             [256]bool
	attempted, accepted int
	inject              func([]kinput) uintptr
}

func target() (uintptr, uint32, error) {
	w, _, _ := fore.Call()
	return inspectGame(w)
}
func inspectGame(w uintptr) (uintptr, uint32, error) {
	if w == 0 {
		return 0, 0, errors.New("没有找到前台游戏窗口")
	}
	var pid uint32
	winPID.Call(w, pptr(unsafe.Pointer(&pid)))
	p, _, _ := openProc.Call(0x1000, 0, uintptr(pid))
	if p == 0 {
		return 0, 0, errors.New("无法确认前台程序是《原神》，没有发送按键")
	}
	defer closeHandle.Call(p)
	var b [1024]uint16
	n := uint32(len(b))
	ok, _, _ := inspect.Call(p, 0, pptr(unsafe.Pointer(&b[0])), pptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return 0, 0, errors.New("无法确认前台游戏程序")
	}
	name := strings.ToLower(filepath.Base(syscall.UTF16ToString(b[:])))
	if name != "yuanshen.exe" && name != "genshinimpact.exe" {
		return 0, 0, errors.New("《原神》不是前台窗口：没有发送按键")
	}
	return w, pid, checkLevel(localLevel, integrity(syscall.Handle(p)))
}
func (g *gameOut) Ready() bool {
	w, _, _ := fore.Call()
	if w != g.window {
		return false
	}
	var pid uint32
	winPID.Call(w, pptr(unsafe.Pointer(&pid)))
	return pid == g.pid
}

var mapKey = user32.NewProc("MapVirtualKeyW")

func (g *gameOut) send(ks string, down bool) error {
	if ks == "" {
		return nil
	}
	in := make([]kinput, len(ks))
	for i := range in {
		scan, _, _ := mapKey.Call(uintptr(ks[i]), 0)
		if scan == 0 {
			return fmt.Errorf("无法映射琴键 %c", ks[i])
		}
		flags := uint32(8)
		if !down {
			flags |= 2
		}
		in[i] = kinput{Kind: 1, Scan: uint16(scan), Flags: flags}
	}
	var n uintptr
	if g.inject != nil {
		n = g.inject(in)
	} else {
		if down && !g.Ready() {
			return errors.New("目标窗口已切走，播放停止")
		}
		n, _, _ = sendInput.Call(uintptr(len(in)), pptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
		runtime.KeepAlive(in)
	}
	g.attempted += len(in)
	g.accepted += int(n)
	for i := 0; i < int(n) && i < len(ks); i++ {
		g.pressed[ks[i]] = down
	}
	if int(n) != len(ks) {
		return fmt.Errorf("Windows 仅接收 %d/%d，已停止。请检查双方权限", n, len(in))
	}
	return nil
}
func (g *gameOut) Apply(ks string, down bool) error {
	if !g.Ready() {
		return errors.New("目标窗口已切走，播放停止")
	}
	return g.send(ks, down)
}
func (g *gameOut) remaining() string {
	var s strings.Builder
	for i := range keys {
		if g.pressed[keys[i]] {
			s.WriteByte(keys[i])
		}
	}
	return s.String()
}
func (g *gameOut) Close() {
	for i := 0; i < 3; i++ {
		ks := g.remaining()
		if ks == "" {
			return
		}
		if i == 0 {
			_ = g.send(ks, false)
		} else {
			for j := range ks {
				_ = g.send(ks[j:j+1], false)
			}
		}
	}
}

type synthOut struct{ h uintptr }

var midiPitches = [21]byte{48, 50, 52, 53, 55, 57, 59, 60, 62, 64, 65, 67, 69, 71, 72, 74, 76, 77, 79, 81, 83}

func newSynth() (*synthOut, error) {
	p := &synthOut{}
	code, _, _ := winmm.NewProc("midiOutOpen").Call(pptr(unsafe.Pointer(&p.h)), 0xFFFFFFFF, 0, 0, 0)
	if code != 0 {
		return nil, fmt.Errorf("Windows MIDI 合成器不可用（错误 %d）", code)
	}
	if r, _, _ := midiShort.Call(p.h, 0xC0|46<<8); r != 0 {
		p.Close()
		return nil, errors.New("无法初始化 Windows MIDI 合成器")
	}
	return p, nil
}
func (p *synthOut) Ready() bool { return p.h != 0 }
func (p *synthOut) Apply(ks string, down bool) error {
	for i := range ks {
		index := strings.IndexByte(keys, ks[i])
		if index < 0 {
			continue
		}
		msg := uintptr(0x80) | uintptr(midiPitches[index])<<8
		if down {
			msg = 0x90 | uintptr(midiPitches[index])<<8 | 86<<16
		}
		if r, _, _ := midiShort.Call(p.h, msg); r != 0 {
			return errors.New("MIDI 试听设备断开")
		}
	}
	return nil
}
func (p *synthOut) Close() {
	if p.h != 0 {
		winmm.NewProc("midiOutReset").Call(p.h)
		winmm.NewProc("midiOutClose").Call(p.h)
		p.h = 0
	}
}

type app struct {
	cue                                                  time.Duration
	edit                                                 *editor
	dirty                                                bool
	keyBox, timeBox, lengthBox, extendButton, saveButton uintptr

	sideVK                                                                                    uintptr
	sideEdge                                                                                  sideGate
	win, title, info, status, speedBox, sideBox, open, preview, game, pauseButton, stopButton uintptr
	score                                                                                     Score
	active                                                                                    *Player
	deadline                                                                                  time.Time
	speed                                                                                     int
	armed                                                                                     bool
	last                                                                                      string
	mode                                                                                      string
}

var ui app

func (a *app) state(s string) {
	if s != a.last {
		put(a.status, s)
		a.last = s
		home.invalidate()
	}
}
func (a *app) buttons() {
	running := a.active != nil || a.armed
	h := a.win
	clock.run(a.active != nil, func() bool { ok, _, _ := postMessage.Call(h, wmPulse, 0, 0); return ok != 0 })
	enable := user32.NewProc("EnableWindow")
	boolarg := func(v bool) uintptr {
		if v {
			return 1
		}
		return 0
	}
	enable.Call(a.open, boolarg(!running))
	enable.Call(a.speedBox, boolarg(!running))
	enable.Call(a.sideBox, boolarg(!running))
	enable.Call(a.preview, boolarg(!running && len(a.score.Events) > 0))
	enable.Call(a.game, boolarg(!running && len(a.score.Events) > 0))
	enable.Call(a.pauseButton, boolarg(a.active != nil && a.mode == "试听"))
	enable.Call(a.stopButton, boolarg(running))
	canEdit := !running && a.edit != nil
	for _, h := range []uintptr{a.keyBox, a.timeBox, a.lengthBox, a.extendButton} {
		enable.Call(h, boolarg(canEdit))
	}
	enable.Call(a.saveButton, boolarg(canEdit && (a.dirty || a.edit.annotated)))
}
func (a *app) halt(s string) {
	if a == &ui {
		cancelDuet()
	}
	if home.roll.open && a == &ui {
		home.roll.cue = 0
	} else {
		a.cue = 0
	}
	if a.active != nil {
		a.active.stop()
		if g, ok := a.active.out.(*gameOut); ok && g.remaining() != "" {
			s += "。Windows 未确认松键，请手动按下再松开 " + g.remaining()
		}
		a.active = nil
	}
	a.armed = false
	a.buttons()
	a.state(s)
}
func (a *app) toggle() {
	if a.active == nil || a.mode != "试听" {
		return
	}
	if err := a.active.pause(time.Now()); err != nil {
		a.halt(err.Error())
		return
	}
	if a.active.pausedAt.IsZero() {
		a.state("已继续")
	} else {
		a.state("试听已暂停 · 点继续恢复")
	}
}
func fmtDur(d time.Duration) string {
	s := int(d / time.Second)
	if s < 0 {
		s = 0
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}
func (a *app) updateScore(s Score) {
	home.audio.lastErr = ""
	if !home.roll.open || a != &ui {
		a.cue = 0
	}
	a.score = s
	put(a.title, s.Name)
	put(a.info, fmt.Sprintf("建议乐器：%s　　时长：%s", s.Instrument, fmtDur(s.Length)))
	a.buttons()
}
func (a *app) allowDiscard() bool {
	if !a.dirty {
		return true
	}
	owner := a.win
	if home.h != 0 && win("IsWindowVisible", owner) == 0 {
		owner = home.h
	}
	r, _, _ := user32.NewProc("MessageBoxW").Call(owner, uintptr(unsafe.Pointer(u("曲谱修改还没另存。确定放弃这些修改吗？"))), uintptr(unsafe.Pointer(u("幽鱼琴 · 未保存的修改"))), 0x00000134)
	return r == 6
}
func (a *app) setScore(p string) bool {
	hud.output = nil
	data, err := readScoreFile(p)
	if err != nil {
		a.state("导入失败：" + err.Error())
		return false
	}
	e, s, err := newEditor(data)
	if err != nil {
		a.state("导入失败：" + err.Error())
		return false
	}
	if !a.allowDiscard() {
		return false
	}
	a.dirty = false
	a.edit = e
	a.updateScore(s)
	a.refreshSpans(0)
	if e.fields["youyu_warning"] != nil {
		a.state("已略过非琴键或空和弦，保留原节拍 · " + s.Name)
	} else if e.annotated {
		a.state("已读取编曲延音后缀，可以直接播放；也可另存普通 JSON")
	} else {
		a.state("曲谱已加载，可先试听")
	}
	return true
}
func (a *app) selectedKey() (byte, bool) {
	sel, _, _ := sendMessage.Call(a.keyBox, cbGetCurSel, 0, 0)
	if sel >= uintptr(len(keys)) {
		return 0, false
	}
	return keys[sel], true
}
func (a *app) refreshSpans(prefer uintptr) {
	sendMessage.Call(a.timeBox, cbReset, 0, 0)
	if a.edit == nil {
		return
	}
	k, ok := a.selectedKey()
	if !ok {
		return
	}
	spans := a.edit.spans(k)
	for i, sp := range spans {
		if i >= 5000 {
			break
		}
		tick := a.edit.timeAt(sp.from)
		dur := a.edit.timeAt(sp.to) - tick
		label := fmt.Sprintf("%d. %02d:%06.3f  按住 %.3f 秒", i+1, int(tick/time.Minute), tick.Seconds()-float64(tick/time.Minute)*60, dur.Seconds())
		sendMessage.Call(a.timeBox, cbAddString, 0, uintptr(unsafe.Pointer(u(label))))
	}
	if len(spans) > 0 {
		if prefer >= uintptr(len(spans)) || prefer >= 5000 {
			prefer = 0
		}
		sendMessage.Call(a.timeBox, cbSetCurSel, prefer, 0)
	} else {
		sendMessage.Call(a.timeBox, cbAddString, 0, uintptr(unsafe.Pointer(u("这个键在曲谱里没有可编辑的音符"))))
		sendMessage.Call(a.timeBox, cbSetCurSel, 0, 0)
	}
}
func (a *app) extendNote() {
	if a.edit == nil || a.active != nil || a.armed {
		return
	}
	key, ok := a.selectedKey()
	sel, _, _ := sendMessage.Call(a.timeBox, cbGetCurSel, 0, 0)
	amt, _, _ := sendMessage.Call(a.lengthBox, cbGetCurSel, 0, 0)
	if !ok || sel >= 5000 || amt >= 6 {
		a.state("先选择琴键、音符和延长时值")
		return
	}
	next, err := a.edit.extend(key, int(sel), []int{50, 100, 150, 200, 300, 500}[amt])
	if err != nil {
		a.state(err.Error())
		return
	}
	a.dirty = true
	a.updateScore(next)
	a.refreshSpans(sel)
	a.state(fmt.Sprintf("%c 键第 %d 个音已延长，可试听；点「另存兼容 JSON」保留", key, sel+1))
}
func (a *app) saveScore() {
	if a.edit == nil || (!home.roll.open && !a.dirty && !a.edit.annotated) || a.armed || a.active != nil {
		return
	}
	var buf [32768]uint16
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune("<>:\"/\\|?*", r) || r < 32 {
			return '_'
		}
		return r
	}, a.score.Name)
	runes := []rune(name)
	if len(runes) > 120 {
		runes = runes[:120]
	}
	suffix, title := "（延音）.json", "另存延音曲谱"
	if home.roll.open {
		suffix, title = "（工作室）.json", "导出完整曲谱 · 兼容 JSON"
	}
	suggested, _ := syscall.UTF16FromString(string(runes) + suffix)
	copy(buf[:], suggested)
	filter := []uint16{'J', 'S', 'O', 'N', 0, '*', '.', 'j', 's', 'o', 'n', 0, 0}
	host := home.h
	if host == 0 {
		host = a.win
	}
	data := openName{Owner: host, Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)), Title: u(title), Flags: 0x80000 | 0x800 | 0x8, DefaultExt: u("json")}
	data.Size = uint32(unsafe.Sizeof(data))
	ok, _, _ := saveFile.Call(pptr(unsafe.Pointer(&data)))
	runtime.KeepAlive(buf)
	runtime.KeepAlive(filter)
	runtime.KeepAlive(data)
	if ok == 0 {
		return
	}
	path := syscall.UTF16ToString(buf[:])
	if filepath.Ext(path) == "" {
		path += ".json"
	}
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		a.state("另存时请选择 .json 文件名")
		return
	}
	bn := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if err := a.edit.exportCopy(path, bn); err != nil {
		a.state(err.Error())
		return
	}
	a.adoptCopy(bn)
	a.state("已另存：" + filepath.Base(path))
}
func (a *app) openScore() {
	var buf [32768]uint16
	filter := []uint16{'A', 'u', 't', 'o', 'Y', 'u', 'a', 'n', 'Q', 'i', 'n', ' ', 'J', 'S', 'O', 'N', 0, '*', '.', 'j', 's', 'o', 'n', 0, 0}
	owner := home.h
	if win("IsWindowVisible", a.win) != 0 {
		owner = a.win
	}
	data := openName{Owner: owner, Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)), Title: u("打开 AutoYuanQin 曲谱"), Flags: 0x1000 | 0x800 | 0x80000 | 0x8, DefaultExt: u("json")}
	if exe, err := os.Executable(); err == nil {
		path := filepath.Join(filepath.Dir(exe), "scores")
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			data.InitialDir = u(path)
		}
	}
	data.Size = uint32(unsafe.Sizeof(data))
	ok, _, _ := getFile.Call(pptr(unsafe.Pointer(&data)))
	runtime.KeepAlive(buf)
	runtime.KeepAlive(filter)
	runtime.KeepAlive(data)
	if ok != 0 {
		home.add([]string{syscall.UTF16ToString(buf[:])})
	}
}
func (a *app) getSpeed() int {
	sel, _, _ := sendMessage.Call(a.speedBox, cbGetCurSel, 0, 0)
	if sel < 3 {
		return []int{75, 100, 125}[sel]
	}
	return 100
}
func (a *app) launch(out output, now time.Time) {
	a.active = play(a.score, out, a.speed, now)
	if a.cue > 0 {
		a.active.locate(a.cue, now)
	}
	a.cue = 0
}

// A countdown has not sent any keys. Keep its start point on cancellation
// or a failed foreground check. Explicit Stop and song changes still reset it.
func (a *app) cancelStart(reason string) {
	if a == &ui {
		cancelDuet()
	}
	a.armed = false
	a.buttons()
	if a.cue > 0 {
		reason += " · 保留起点 " + seekTime(a.cue, a.score.Length)
	}
	a.state(reason)
}
func (a *app) countdownText(now time.Time) string {
	remaining := max(1, int((a.deadline.Sub(now)+time.Second-1)/time.Second))
	return fmt.Sprintf("从 %s 开始 · %d 秒内切回原神乐器界面", seekTime(a.cue, a.score.Length), remaining)
}
func (a *app) start(game bool) {
	if home.dragging || game && (home.editing || home.settings || home.popup != 0) {
		return
	}
	if game && !a.armed && a.active != nil && a.mode == "试听" {
		// Freeze the output clock before closing the audio device, including while paused.
		at := a.active.pos(time.Now())
		a.halt("试听结束")
		if at >= a.score.Length {
			a.state("试听已到曲尾，请拖动选择起点，或再次点击从头演奏")
			return
		}
		a.cue = max(0, at)
	}
	if a.armed || a.active != nil || len(a.score.Events) == 0 {
		return
	}
	a.speed = a.getSpeed()
	if home.roll.open && home.studioSpeed > 0 {
		a.speed = []int{75, 100, 125}[home.studioSpeed-1]
	}
	if !game {
		if err := a.beginPreview(&home, nil); err != nil {
			a.state(err.Error())
			return
		}
	} else {
		hud.output = nil
		now := time.Now()
		a.deadline = now.Add(7 * time.Second)
		a.armed = true
		a.mode = "游戏演奏"
		a.state(a.countdownText(now))
	}
	a.buttons()
}
func mouseDown(vk uintptr) bool {
	r, _, _ := asyncKeyState.Call(vk)
	return r&0x8000 != 0
}
func (a *app) chooseSide() {
	sel, _, _ := sendMessage.Call(a.sideBox, cbGetCurSel, 0, 0)
	hud.presses = 0
	hud.output = nil
	a.sideVK = 0
	a.sideEdge = sideGate{}
	if sel == 1 || sel == 2 {
		a.sideVK = 4 + sel // VK_XBUTTON1 = 5, VK_XBUTTON2 = 6.
		a.sideEdge.down = mouseDown(a.sideVK)
		a.state("侧键已启用：曲谱载入后，在《原神》乐器界面按一次开始、再按一次停止")
	} else {
		a.state("侧键已关闭")
	}
	if home.h != 0 {
		home.prefs.Bindings[4] = int(a.sideVK)
		home.persist()
		home.invalidate()
	}
}
func (a *app) sideTick(now time.Time) {
	if a.sideVK == 0 || !a.sideEdge.press(mouseDown(a.sideVK)) || home.editing || home.settings || home.dragging || home.popup != 0 || modifiedKey() || home.h != 0 && win("IsWindowEnabled", home.h) == 0 {
		return
	}
	if win("GetForegroundWindow") == home.h || win("GetForegroundWindow") == a.win {
		return
	}
	hud.presses++
	if a.active != nil {
		if g, ok := a.active.out.(*gameOut); ok && sideDecision(true, true, g.Ready(), true, false) == sideStop {
			a.halt("已停止（快捷键）")
		}
		return
	}
	if len(a.score.Events) == 0 {
		return
	}
	w, pid, err := target()
	if err != nil {
		if !a.armed && err == lower {
			hud.output = nil
			a.state(err.Error())
		}
		return
	}
	cmd := sideDecision(true, true, err == nil, a.armed, false)
	switch cmd {
	case sideStop:
		a.cancelStart("已取消倒计时（快捷键）")
	case sideStart:
		a.speed = a.getSpeed()
		a.mode = "游戏演奏"
		hud.output = &gameOut{window: w, pid: pid}
		a.launch(hud.output, now)
		a.buttons()
	}
}
func (a *app) tick() {
	now := time.Now()
	if a == &ui && duet != nil {
		duet.tick(now)
		if a.active != nil {
			if _, err := a.active.step(time.Now()); err != nil {
				a.halt(err.Error())
			}
		}
		return
	}
	if home.gameNext() {
		return
	}
	a.sideTick(now)
	if a.armed {
		if now.Before(a.deadline) {
			a.state(a.countdownText(now))
			return
		}
		w, pid, err := target()
		if err != nil {
			a.cancelStart(err.Error())
			return
		}
		a.armed = false
		hud.output = &gameOut{window: w, pid: pid}
		a.launch(hud.output, now)
		a.buttons()
	}
	if a.active == nil {
		return
	}
	done, err := a.active.step(now)
	if err != nil {
		if home.roll.open {
			home.roll.message = err.Error()
		}
		a.halt(err.Error())
		return
	}
	if done {
		g, _ := a.active.out.(*gameOut)
		if a.active.duet || !home.advance(g, true) {
			a.halt("演奏完成")
		}
		return
	}
	if a.active.pausedAt.IsZero() {
		a.state(fmt.Sprintf("%s　%s / %s　×%.2f", a.mode, fmtDur(a.active.pos(now)), fmtDur(a.score.Length), float64(a.speed)/100))
	}
}
func windowProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case wmCommand:
		switch w & 0xFFFF {
		case idOpen:
			ui.openScore()
		case idPreview:
			ui.start(false)
		case idGame:
			ui.start(true)
		case idPause:
			ui.toggle()
		case idStop:
			ui.halt("已停止")
		case idNoteKey:
			if (w>>16)&0xFFFF == 1 {
				ui.refreshSpans(0)
			}
		case idExtend:
			ui.extendNote()
		case idSave:
			ui.saveScore()
		case idSide:
			if (w>>16)&0xFFFF == 1 {
				ui.chooseSide()
			}
		}
		return 0
	case wmPulse:
		clock.pending.Store(false)
		if ui.active != nil {
			ui.tick()
		}
		return 0
	case wmTimer:
		pollUpdate()
		if w == 1 {
			ui.tick()
			hud.refresh(&ui, time.Now())
			if ui.active != nil && ui.mode == "试听" && ui.active.pausedAt.IsZero() && (home.roll.open || ui.score.Length < 5*time.Minute) && time.Since(home.lastProgress) >= 80*time.Millisecond {
				home.lastProgress = time.Now()
				home.invalidate()
			}
		}
		return 0
	case wmClose:
		if home.h != 0 {
			show.Call(h, 0)
			home.invalidate()
			return 0
		}
		if !ui.allowDiscard() {
			return 0
		}
		ui.halt("已关闭")
		user32.NewProc("DestroyWindow").Call(h)
		return 0
	case wmDestroy:
		user32.NewProc("KillTimer").Call(h, 1)
		user32.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	v, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return v
}
func main() {
	runtime.LockOSThread()
	if len(os.Args) == 3 && os.Args[1] == helperArg {
		if err := installPC(); err != nil {
			user32.NewProc("MessageBoxW").Call(0, pptr(unsafe.Pointer(u(err.Error()))), pptr(unsafe.Pointer(u("幽鱼琴更新"))), 0x10)
		}
		return
	}
	initScale()
	// Pre-create a message-capable Win32 window. No elevation is requested.
	inst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	class := u("YouyuQinWindow")
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	wc := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), Proc: syscall.NewCallback(windowProc), Instance: inst, Cursor: cursor, Background: 16, ClassName: class}
	ok, _, _ := user32.NewProc("RegisterClassExW").Call(pptr(unsafe.Pointer(&wc)))
	if ok == 0 {
		return
	}
	create := user32.NewProc("CreateWindowExW")
	h, _, _ := create.Call(0, pptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(u("幽鱼琴 "+pcVersion+" · 延音编辑与兼容导出"))), 0x00CA0000, 0x80000000, 0x80000000, 790, 550, 0, 0, inst, 0)
	if h == 0 {
		return
	}
	ui.win = h
	font, _, _ := gdi32.NewProc("GetStockObject").Call(17)
	ctl := func(cls, label string, style, x, y, w, hgt, id uintptr) uintptr {
		c, _, _ := create.Call(0, uintptr(unsafe.Pointer(u(cls))), uintptr(unsafe.Pointer(u(label))), wsChild|wsVisible|style, x, y, w, hgt, ui.win, id, inst, 0)
		sendMessage.Call(c, wmSetFont, font, 1)
		return c
	}
	ctl("STATIC", "幽鱼琴  ·  21 键曲谱播放器", 0, 24, 22, 640, 25, 0)
	ui.open = ctl("BUTTON", "打开曲谱 JSON…", wsTab, 24, 63, 158, 33, idOpen)
	ui.title = ctl("STATIC", "尚未打开曲谱", 0, 210, 67, 466, 26, 0)
	ui.info = ctl("STATIC", "支持 type: midi 的 AutoYuanQin JSON", 0, 210, 101, 466, 24, 0)
	ui.preview = ctl("BUTTON", "试听（不发按键）", wsTab, 24, 148, 158, 35, idPreview)
	ui.game = ctl("BUTTON", "开始游戏演奏", wsTab, 194, 148, 137, 35, idGame)
	ui.pauseButton = ctl("BUTTON", "试听暂停 / 继续", wsTab, 343, 148, 125, 35, idPause)
	ui.stopButton = ctl("BUTTON", "停止", wsTab, 480, 148, 65, 35, idStop)
	ui.speedBox = ctl("COMBOBOX", "", wsTab|3|0x00200000, 557, 152, 105, 140, idSpeed)
	for _, s := range []string{"0.75 倍速", "1.00 原速", "1.25 倍速"} {
		sendMessage.Call(ui.speedBox, cbAddString, 0, uintptr(unsafe.Pointer(u(s))))
	}
	sendMessage.Call(ui.speedBox, cbSetCurSel, 1, 0)
	ctl("STATIC", "鼠标侧键：", 0, 24, 201, 82, 22, 0)
	ui.sideBox = ctl("COMBOBOX", "", wsTab|3|0x00200000, 120, 197, 150, 135, idSide)
	for _, s := range []string{"关闭", "后退侧键", "前进侧键"} {
		sendMessage.Call(ui.sideBox, cbAddString, 0, uintptr(unsafe.Pointer(u(s))))
	}
	sendMessage.Call(ui.sideBox, cbSetCurSel, 0, 0)
	ctl("STATIC", "在原神前台按一下开始，再按一下停止", 0, 284, 201, 370, 22, 0)
	ctl("STATIC", "游戏演奏前先打开乐器界面；使用侧键时无需倒计时。", 0, 24, 238, 648, 22, 0)
	ctl("STATIC", "游戏中用侧键停止，或切出游戏。程序不占用任何全局键盘快捷键。", 0, 24, 264, 648, 22, 0)
	ctl("STATIC", "延音编辑：按秒微调单个音符，只延后它的松键，不改变起音。", 0, 24, 307, 734, 24, 0)
	ui.keyBox = ctl("COMBOBOX", "", wsTab|3|0x00200000, 24, 342, 85, 215, idNoteKey)
	ui.timeBox = ctl("COMBOBOX", "", wsTab|3|0x00200000, 121, 342, 280, 255, idNoteTime)
	ui.lengthBox = ctl("COMBOBOX", "", wsTab|3|0x00200000, 413, 342, 102, 200, idLength)
	ui.extendButton = ctl("BUTTON", "延长这个音", wsTab, 527, 339, 100, 32, idExtend)
	ui.saveButton = ctl("BUTTON", "另存 JSON…", wsTab, 638, 339, 110, 32, idSave)
	for i, k := range keys {
		note := []string{"C", "D", "E", "F", "G", "A", "B"}[i%7]
		label := fmt.Sprintf("%c · %s%d", k, note, 3+i/7)
		sendMessage.Call(ui.keyBox, cbAddString, 0, uintptr(unsafe.Pointer(u(label))))
	}
	sendMessage.Call(ui.keyBox, cbSetCurSel, 7, 0)
	for _, s := range []string{"+0.05 秒", "+0.10 秒", "+0.15 秒", "+0.20 秒", "+0.30 秒", "+0.50 秒"} {
		sendMessage.Call(ui.lengthBox, cbAddString, 0, uintptr(unsafe.Pointer(u(s))))
	}
	sendMessage.Call(ui.lengthBox, cbSetCurSel, 1, 0)
	ctl("STATIC", "延长的是按住时长，实际效果因乐器而异。若撞上下一个同键音，请选更短的时值。", 0, 24, 395, 735, 25, 0)
	ui.status = ctl("STATIC", "", 0, 24, 441, 735, 50, 0)
	ui.state("请导入 BetterGI 或幽鱼琴曲谱")
	ui.buttons()

	if t, _, _ := user32.NewProc("SetTimer").Call(ui.win, 1, 10, 0); t == 0 {
		ui.state("无法初始化播放定时器")
		return
	}
	hud.init(inst, font)
	if hud.window == 0 {
		ui.state("监测小窗创建失败")
	}
	if !home.init(inst) {
		if healthRun() {
			return
		}
		show.Call(ui.win, 5)
	}
	acknowledge()
	updates.load()
	defer updates.discardStage()
	var m msg
	for {
		r, _, _ := user32.NewProc("GetMessageW").Call(pptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if (m.Hwnd == home.h || m.Hwnd == home.search) && m.Message == 0x100 && m.WParam == 'F' && !home.settings && !home.editing && home.popup == 0 && win("GetKeyState", 17)&0x8000 != 0 {
			win("SetFocus", home.search)
			sendMessage.Call(home.search, 0xb1, 0, ^uintptr(0))
			continue
		}
		if m.Hwnd == home.search && m.Message == 0x100 && (m.WParam == 27 || m.WParam == 13) {
			if m.WParam == 27 {
				put(home.search, "")
			} else if list := home.matches(); len(list) > 0 {
				home.choose(list[0])
			}
			win("SetFocus", home.h)
			continue
		}
		user32.NewProc("TranslateMessage").Call(pptr(unsafe.Pointer(&m)))
		user32.NewProc("DispatchMessageW").Call(pptr(unsafe.Pointer(&m)))
	}
}

func (e *editor) rename(name string) {
	e.fields = maps.Clone(e.fields)
	e.fields["name"], _ = json.Marshal(name)
}
func (a *app) adoptCopy(bn string) {
	a.edit.rename(bn)
	a.dirty = false
	if home.roll.open {
		home.roll.saved = a.edit
		for i := range home.roll.history {
			snap := &home.roll.history[i]
			snap.score.Name = bn
			snap.e.rename(bn)
		}
	}
	a.edit.annotated = false
	a.updateScore(Score{bn, a.score.Instrument, a.score.Events, a.score.Length})
	home.selected = -1
}
