package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	noteKeyBase    = 60
	noteLengthBase = 81
	noteBefore     = 87
	noteAfter      = 88
	noteApply      = 89
	noteSave       = 90
	noteTime       = 91
)

func selection(h uintptr) int { r, _, _ := sendMessage.Call(h, cbGetCurSel, 0, 0); return int(r) }
func timeCount() int          { r, _, _ := sendMessage.Call(ui.timeBox, 0x146, 0, 0); return max(0, int(r)) }
func timeLabel(i int) string {
	var buf [128]uint16
	if i < 0 || win("SendMessageW", ui.timeBox, 0x149, arg(i), 0) >= 128 {
		return "暂无可编辑的音符"
	}
	sendMessage.Call(ui.timeBox, 0x148, arg(i), uintptr(unsafe.Pointer(&buf[0])))
	return syscall.UTF16ToString(buf[:])
}
func (f *front) notePanel(c canvas, p palette, b buttonFn) {
	c.text("延音编辑", 434, 15, 186, 42, 24, p.ink, 1, 0)
	c.text("只延后所选音的松键时间", 629, 18, 294, 37, 13, p.dim, 0, 2)
	sel := selection(ui.keyBox)
	for i, k := range keys {
		bg, fg := p.surface, p.ink
		if sel == i {
			bg, fg = p.accent, p.on
		}
		label := fmt.Sprintf("%c  %c%d", k, "CDEFGAB"[i%7], 3+i/7)
		b(noteKeyBase+i, 434+i%7*71, 69+(2-i/7)*40, 65, 34, label, bg, fg)
	}
	c.text("起音位置与时长", 434, 196, 240, 26, 13, p.dim, 0, 0)
	c.text("滚轮切换音符", 699, 196, 226, 26, 12, p.dim, 0, 2)
	b(noteBefore, 434, 228, 40, 35, "‹", p.surface, p.ink)
	b(noteTime, 482, 228, 396, 35, timeLabel(selection(ui.timeBox)), p.surface, p.ink)
	b(noteAfter, 885, 228, 40, 35, "›", p.surface, p.ink)
	c.text("延长时值", 434, 274, 180, 23, 13, p.dim, 0, 0)
	for i, ms := range []int{50, 100, 150, 200, 300, 500} {
		bg, fg := p.surface, p.ink
		if selection(ui.lengthBox) == i {
			bg, fg = p.selected, p.accent
		}
		b(noteLengthBase+i, 434+i*83, 302, 76, 33, fmt.Sprintf("%d ms", ms), bg, fg)
	}
	b(noteApply, 434, 352, 232, 37, "延长这个音", p.accent, p.on)
	fg := p.ink
	if !ui.dirty && !ui.edit.annotated {
		fg = p.dim
	}
	b(noteSave, 678, 352, 247, 37, "另存兼容 JSON", p.surface, fg)
}
func (f *front) noteStep(delta int) {
	if busy() {
		return
	}
	n := timeCount()
	if n == 0 {
		return
	}
	i := max(0, min(n-1, selection(ui.timeBox)+delta))
	sendMessage.Call(ui.timeBox, cbSetCurSel, arg(i), 0)
	f.invalidate()
}
func (f *front) noteClick(id int) bool {
	if id < noteKeyBase || id > noteTime || f.settings {
		return false
	}
	if busy() {
		ui.state("请先停止播放再编辑")
		return true
	}
	switch {
	case id < noteLengthBase:
		sendMessage.Call(ui.keyBox, cbSetCurSel, arg(id-noteKeyBase), 0)
		ui.refreshSpans(0)
	case id < noteBefore:
		sendMessage.Call(ui.lengthBox, cbSetCurSel, arg(id-noteLengthBase), 0)
	case id == noteBefore:
		f.noteStep(-1)
	case id == noteAfter:
		f.noteStep(1)
	case id == noteTime:
		if n := timeCount(); n > 1 {
			f.popup = noteTime
			f.scroll = max(0, min(n-7, selection(ui.timeBox)-3))
		}
	case id == noteApply:
		ui.extendNote()
	case id == noteSave:
		if ui.dirty || ui.edit.annotated {
			ui.saveScore()
		} else {
			ui.state("修改音长或载入带延音后缀的曲谱后即可另存")
		}
	}
	return true
}
