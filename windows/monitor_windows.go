package main

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func integrity(h syscall.Handle) uint32 {
	var token syscall.Token
	if syscall.OpenProcessToken(h, syscall.TOKEN_QUERY, &token) != nil {
		return 0
	}
	defer token.Close()
	var buf [64]uint64
	var n uint32
	if syscall.GetTokenInformation(token, syscall.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&buf)), uint32(unsafe.Sizeof(buf)), &n) != nil {
		return 0
	}
	sid := *(**syscall.SID)(unsafe.Pointer(&buf))
	label, err := sid.String()
	runtime.KeepAlive(&buf)
	var level uint32
	if err == nil {
		fmt.Sscanf(label, "S-1-16-%d", &level)
	}
	return level
}
func selfLevel() uint32 { p, _ := syscall.GetCurrentProcess(); return integrity(p) }

var localLevel = selfLevel()
var lower = errors.New("原神权限较高，未发键。请以相同权限运行幽鱼琴")

func checkLevel(player, game uint32) error {
	if player != 0 && game > player {
		return lower
	}
	return nil
}

type monitor struct {
	window, anchor uintptr
	next           time.Time
	previous       string
	visible        bool
	presses        int
	output         *gameOut
}

var hud monitor

func (m *monitor) init(inst, font uintptr) {
	// Layered, transparent to clicks, no activation, tool window, topmost.
	h, _, _ := user32.NewProc("CreateWindowExW").Call(0x080800a8, uintptr(unsafe.Pointer(u("STATIC"))), 0, 0x80000080, 18, 85, arg(px(416)), arg(px(99)), 0, 0, inst, 0)
	m.window = h
	if m == &hud {
		strip.init(inst)
	}

}
func (m *monitor) text(a *app, err error) string {
	if a == &ui && duet != nil {
		return duet.message()
	}
	side := map[uintptr]string{5: "后退", 6: "前进"}[a.sideVK]
	if side == "" {
		side = keyLabel(int(a.sideVK))
	}
	status := "原神前台"
	if err == lower {
		status = "原神前台 · 权限不足"
	} else if err != nil {
		status = "等待原神前台"
	}
	msg := a.last
	if !a.armed && a.active == nil {
		if err == lower {
			msg = lower.Error()
		} else if strings.HasPrefix(msg, "曲谱已加载") || strings.HasPrefix(msg, "已读取") || strings.HasPrefix(msg, "侧键") {
			if a.sideVK == 0 {
				msg = "待机 · 请先在主窗口点「开始游戏演奏」"
			} else {
				msg = "待机 · 按所选快捷键开始，再按一次停止"
			}
		}
	}
	line := "尚未发送"
	if g := m.output; g != nil {
		held := g.remaining()
		if held == "" {
			held = "—"
		}
		line = fmt.Sprintf("Windows 接收 %d/%d   持键 %s", g.accepted, g.attempted, held)
	}
	if k := home.prefs.Bindings[5]; k != 0 {
		line += "   ·   下一首 " + keyLabel(k)
	}
	if a.active != nil && a.mode == "游戏演奏" && strings.HasPrefix(msg, "游戏演奏") {
		name := a.score.Name
		if a.dirty {
			name = "未导出 · " + name
		}
		msg = strings.TrimPrefix(msg, "游戏演奏　") + "  " + name
	}
	kind := "侧键"
	if a.sideVK != 5 && a.sideVK != 6 {
		kind = "启停"
	}
	return fmt.Sprintf("  幽鱼琴   %s   |   %s %s  %d 次\r\n  %s\r\n  %s", status, kind, side, m.presses, line, msg)
}
func (m *monitor) refresh(a *app, now time.Time) {
	if m.window == 0 || now.Before(m.next) {
		return
	}
	m.next = now.Add(70 * time.Millisecond)
	if len(a.score.Events) == 0 {
		return
	}
	w, _, err := target()
	visible := a.armed || err == nil || err == lower
	if m == &hud {
		defer strip.refresh(a, err == nil)
	}
	if !visible {
		if m.visible {
			show.Call(m.window, 0)
			m.visible = false
		}
		return
	}
	s := m.text(a, err)
	if s != m.previous {
		m.render(s)
		m.previous = s
	}
	if !m.visible || m.anchor != w {
		m.anchor = w
		x, y := int32(18), int32(85)
		var rect [4]int32
		if w != 0 {
			ok, _, _ := user32.NewProc("GetWindowRect").Call(w, uintptr(unsafe.Pointer(&rect)))
			if ok != 0 {
				x += rect[0]
				y += rect[1]
			}
		}
		user32.NewProc("SetWindowPos").Call(m.window, ^uintptr(0), uintptr(x), uintptr(y), 0, 0, 0x51)
		m.visible = true
	}
}

// Premultiplied BGRA, with a translucent wash and opaque outlined lettering.
func (m *monitor) render(s string) {
	p := skins[home.prefs.skin()]
	buf := bitmap(px(416), px(99))
	defer buf.close()
	c := buf.dc
	c.fill(0, 0, 416, 99, 13, p.hud)
	c.fill(11, 12, 1, 27, 0, p.glow)
	c.fill(11, 59, 1, 27, 0, p.glow)
	mark := "◆"
	markSize := 12
	if themes[home.prefs.skin()] == qizhiName {
		mark = "♪"
		markSize = 17
	}
	c.text(mark, 3, 38, 17, 21, markSize, p.glow, 0, 1)
	for i, line := range strings.Split(s, "\r\n") {
		y := 9 + 26*i
		fg := 0xffffff
		face := 0
		if i == 0 {
			fg = p.glow
			face = 1
		}
		for _, pt := range [][2]int{{-1, 0}, {1, 0}, {0, 1}, {0, -1}} {
			c.text(strings.TrimSpace(line), 24+pt[0], y+pt[1], 384, 26, 14, 0x040d13, face, 0)
		}
		c.text(strings.TrimSpace(line), 24, y, 384, 26, 14, fg, face, 0)
	}
	gd("GdiFlush")
	for i, v := range buf.data {
		v &= 0xffffff
		if v == 0 {
			continue
		}
		if v == uint32(p.hud) {
			const a = 83
			buf.data[i] = a<<24 | (((v >> 16) * a / 255) << 16) | ((((v >> 8) & 255) * a / 255) << 8) | (v&255)*a/255
		} else {
			buf.data[i] = v | 0xff000000
		}
	}
	size := point{int32(buf.w), int32(buf.h)}
	src := point{}
	blend := [4]byte{0, 0, 255, 1}
	ok, _, _ := user32.NewProc("UpdateLayeredWindow").Call(m.window, 0, 0, uintptr(unsafe.Pointer(&size)), uintptr(c), uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if ok == 0 {
		ui.state("小窗绘制失败，请重启播放器")
	}
}
