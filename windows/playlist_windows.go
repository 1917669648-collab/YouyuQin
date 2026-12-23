package main

import (
	"slices"
	"strings"
	"time"
)

const (
	instrumentID = 52 + iota
	orderID
	playNextID
	clearQueueID
	queueBase = 5000000
)
const (
	manual = iota
	sequential
	loopList
	loopOne
)

var orders = []string{"手动切歌", "顺序播放", "列表循环", "单曲循环"}

func splitInstruments(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(",，、/／;；|", r) })
	for i := range fields {
		fields[i] = strings.TrimSpace(fields[i])
	}
	return fields
}
func hasInstrument(s, filter string) bool { return slices.Contains(splitInstruments(s), filter) }
func (f *front) instruments() ([]string, int) {
	names := []string{"全部乐器"}
	for _, s := range f.lib.songs {
		for _, v := range splitInstruments(s.instrument) {
			if v != "" && !slices.Contains(names, v) {
				names = append(names, v)
			}
		}
	}
	slices.Sort(names[1:])
	return names, max(0, slices.Index(names, f.instrument))
}
func (f *front) queuePos(i int) int { return slices.Index(f.queue, i) }
func (f *front) toggleQueue(i int) {
	if i < 0 || i >= len(f.lib.songs) {
		return
	}
	if j := f.queuePos(i); j >= 0 {
		f.queue = slices.Delete(f.queue, j, j+1)
	} else {
		f.queue = append(f.queue, i)
	}
}
func (f *front) upcoming(auto bool) int {
	mode := f.prefs.Order
	if auto && mode == manual {
		return -1
	}
	if len(f.queue) > 0 {
		return f.queue[0]
	}
	if mode == loopOne && f.selected >= 0 {
		return f.selected
	}
	list := f.matches()
	if len(list) == 0 {
		return -1
	}
	pos := slices.Index(list, f.selected) + 1
	if pos == len(list) {
		if mode == sequential {
			return -1
		}
		pos = 0
	}
	return list[pos]
}

// Only natural completion and an explicit next action may advance.
// A pending request stays queued until the new player actually starts.
func (f *front) advance(g *gameOut, auto bool) bool {
	i := f.upcoming(auto)
	if i < 0 || i >= len(f.lib.songs) || f.editing || ui.dirty {
		if !auto && !busy() {
			ui.state("没有下一首，请检查筛选、播放模式或未保存的编辑")
		}
		return false
	}
	if busy() {
		ui.halt("切换曲谱")
	}
	if g != nil && g.remaining() != "" {
		return true
	}
	if i != f.selected && !f.choose(i) {
		return true
	}
	if len(ui.score.Events) == 0 {
		return true
	}
	ui.cue = 0
	if g == nil {
		ui.start(false)
	} else {
		// Revalidate the exact foreground window after disk I/O, before playback.
		w, pid, err := target()
		if err != nil || g.window != w || g.pid != pid {
			ui.state("目标窗口已切走或不可用，播放停止")
			return true
		}
		ui.speed = ui.getSpeed()
		ui.mode = "游戏演奏"
		hud.output = &gameOut{window: w, pid: pid}
		ui.active = play(ui.score, hud.output, ui.speed, time.Now())
		ui.buttons()
	}
	if ui.active != nil && len(f.queue) > 0 {
		f.queue = f.queue[1:]
	}
	f.invalidate()
	return true
}
func modifiedKey() bool {
	for _, k := range []uintptr{16, 17, 18, 91, 92} {
		if mouseDown(k) {
			return true
		}
	}
	return false
}
func (f *front) gameNext() bool {
	k := f.prefs.Bindings[5]
	if k == 0 || !f.nextEdge.press(mouseDown(uintptr(k))) || f.popup != 0 || f.settings || f.editing || f.dragging || ui.armed || modifiedKey() {
		return false
	}
	if ui.active != nil {
		g, ok := ui.active.out.(*gameOut)
		return ok && g.Ready() && f.advance(g, false)
	}
	if f.h == 0 || win("IsWindowEnabled", f.h) == 0 {
		return false
	}
	w, pid, err := target()
	if err != nil {
		if err == lower {
			ui.state(err.Error())
		}
		return false
	}
	if hud.output != nil && hud.output.remaining() != "" {
		return false
	}
	return f.advance(&gameOut{window: w, pid: pid}, false)
}
