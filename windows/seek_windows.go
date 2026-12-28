package main

import (
	"fmt"
	"time"
	"unsafe"
)

const (
	seekID = 56
	yTrack = 453
)

func seekTime(at, length time.Duration) string {
	if length < time.Minute {
		return fmt.Sprintf("%.2f 秒", at.Seconds())
	}
	return fmtDur(at)
}
func trackTime(x, left, width int, length time.Duration) time.Duration {
	if length <= 0 || width <= 0 {
		return 0
	}
	part := float64(max(0, min(x-left, width))) / float64(width)
	// Clamp to a playable position instead of accidentally completing a song.
	return min(time.Duration(part*float64(length)), max(0, length-time.Millisecond))
}
func (f *front) dragTo(x int) {
	ui.cue = trackTime(x, px(434), px(492), ui.score.Length)
	hint := "点试听或开始游戏演奏"
	if f.audio.resume && f.dragging {
		hint = "松开继续试听"
		if f.audio.paused {
			hint = "松开保持暂停"
		}
	}
	ui.state("已定位 " + seekTime(ui.cue, ui.score.Length) + "   ·   " + hint)
	f.invalidate()
}

// Keep the existing click-through HUD. Only its separate seek strip accepts
// mouse input, and only while a game player exists in the target window.
type gameStrip struct {
	h                uintptr
	owner            *Player
	dragging, button bool
	dest             time.Duration
	trimButton       int
}

var strip gameStrip

func (s *gameStrip) init(inst uintptr) {
	register("YouyuSeek", stripProc, inst)
	s.h = win("CreateWindowExW", 0x08080088, uintptr(unsafe.Pointer(u("YouyuSeek"))), 0, 0x80000000, 0, 0, arg(px(416)), arg(px(34)), 0, 0, inst, 0)
	if s.h != 0 {
		win("SetLayeredWindowAttributes", s.h, 0, 216, 2)
	}
}
func (s *gameStrip) valid() bool {
	if s.owner == nil || s.owner != ui.active {
		return false
	}
	g, ok := s.owner.out.(*gameOut)
	return ok && g.Ready()
}
func (s *gameStrip) cancel() {
	s.dragging = false
	s.button = false
	s.trimButton = 0
	if s.h != 0 && win("GetCapture") == s.h {
		win("ReleaseCapture")
	}
}
func (s *gameStrip) refresh(a *app, visible bool) {
	if s.h == 0 {
		return
	}
	if !visible || a.active == nil || a.mode != "游戏演奏" || !a.active.out.Ready() {
		if s.owner != nil {
			s.cancel()
			s.owner = nil
			show.Call(s.h, 0)
		}
		return
	}
	if s.owner != a.active {
		s.cancel()
		s.owner = a.active
		var r rect
		win("GetWindowRect", hud.window, uintptr(unsafe.Pointer(&r)))
		win("SetWindowPos", s.h, ^uintptr(0), arg(int(r.l)), arg(int(r.b)+2), arg(px(416)), arg(px(s.height())), 0x50)
	}
	// Non-activating windows can miss mouse-up outside their bounds.
	if s.dragging && !mouseDown(1) {
		s.commit()
	}
	win("InvalidateRect", s.h, 0, 0)
}
func (s *gameStrip) pause() bool {
	if !s.valid() {
		return false
	}
	if s.owner.pausedAt.IsZero() {
		if err := s.owner.pause(time.Now()); err != nil {
			ui.halt(err.Error())
			return false
		}
	}
	return true
}
func (s *gameStrip) commit() {
	s.cancel()
	if !s.valid() || s.owner.pausedAt.IsZero() {
		return
	}
	s.owner.locate(s.dest, time.Now())
	ui.state("已定位 " + seekTime(s.dest, ui.score.Length) + " · 点继续演奏")
}
func (s *gameStrip) toggle() {
	if !s.valid() {
		return
	}
	if err := s.owner.pause(time.Now()); err != nil {
		ui.halt(err.Error())
		return
	}
	if !s.owner.pausedAt.IsZero() {
		ui.state("已暂停 · 可拖动进度条，点继续演奏")
	} else {
		ui.state("已继续")
	}
}
func (s *gameStrip) paint(h uintptr) {
	var ps [10]uint64
	dc := win("BeginPaint", h, uintptr(unsafe.Pointer(&ps)))
	defer win("EndPaint", h, uintptr(unsafe.Pointer(&ps)))
	if s.owner == nil {
		return
	}
	p := skins[home.prefs.skin()]
	buf := bitmap(px(416), px(s.height()))
	defer buf.close()
	c := buf.dc
	c.fill(0, 0, 416, s.height(), 0, p.hud)
	if s.owner.duet {
		s.paintTrim(c, p)
	}
	length := s.owner.score.Length
	at := max(0, min(s.owner.pos(time.Now()), length))
	if s.dragging {
		at = s.dest
	}
	x := 16
	if length > 0 {
		x += int(float64(at) / float64(length) * 258)
	}
	c.fill(16, 15, 258, 4, 2, 0x76818a)
	if x > 16 {
		c.fill(16, 15, x-16, 4, 2, p.glow)
	}
	c.fill(x-6, 11, 12, 12, 6, p.glow)
	c.text(seekTime(at, length), 281, 0, 72, 34, 13, 0xffffff, 0, 1)
	label := "暂停"
	if !s.owner.pausedAt.IsZero() {
		label = "继续"
	}
	c.fill(358, 4, 52, 26, 7, p.glow)
	c.text(label, 358, 4, 52, 26, 13, p.hud, 1, 1)
	gd("BitBlt", dc, 0, 0, arg(buf.w), arg(buf.h), uintptr(c), 0, 0, 0xcc0020)
}
func stripProc(h uintptr, m uint32, w, l uintptr) uintptr {
	s := &strip
	x := int(int16(l))
	y := int(int16(l >> 16))
	switch m {
	case 0x21:
		return 3 // MA_NOACTIVATE
	case 20:
		return 1
	case 15:
		s.paint(h)
		return 0
	case 0x201:
		if !s.valid() {
			return 0
		}
		s.trimButton = 0
		s.button = false
		if y >= px(34) {
			s.trimButton = s.trimHit(x, y)
			if s.trimButton == 0 {
				return 0
			}
		} else if x >= px(358) {
			s.button = true
		} else if x <= px(285) && s.pause() {
			s.dragging = true
			s.dest = trackTime(x, px(16), px(258), ui.score.Length)
			ui.state("正在定位 · 松手后点继续")
		} else {
			return 0
		}
		win("SetCapture", h)
	case 0x200, 0x202:
		if s.dragging {
			s.dest = trackTime(x, px(16), px(258), ui.score.Length)
			if m == 0x202 {
				s.commit()
			}
		} else if m == 0x202 && s.trimButton != 0 {
			id := s.trimButton
			s.cancel()
			if s.valid() && s.trimHit(x, y) == id {
				s.owner.adjustPhase(time.Now(), time.Duration(trimControls[id-1].ms)*time.Millisecond)
			}
		} else if m == 0x202 && s.button {
			s.cancel()
			if x >= px(358) && x < px(416) && int(int16(l>>16)) >= 0 && int(int16(l>>16)) < px(34) {
				s.toggle()
			}
		} else {
			return 0
		}
	case 0x1f, 0x215:
		if s.dragging && s.valid() {
			s.commit()
		} else {
			s.cancel()
		}
	default:
		return win("DefWindowProcW", h, uintptr(m), w, l)
	}
	win("InvalidateRect", h, 0, 0)
	return 0
}
