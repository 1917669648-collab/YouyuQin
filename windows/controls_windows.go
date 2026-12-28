package main

import (
	"strings"
	"time"
)

func boolFace(heavy bool) int {
	if heavy {
		return 1
	}
	return 0
}
func (c canvas) symbol(icon rune, x, y, w, h, size, color int) {
	c.text(string(icon), x, y, w, h, size, color, 3, 1)
}
func (c canvas) action(p palette, id int, label string, x, y, w, h, bg, fg int, hot bool) {
	if y < 0 {
		bg = p.paper
	}
	if hot {
		if bg == p.accent {
			bg = p.ink
			fg = p.paper
		} else {
			bg = p.selected
			fg = p.accent
		}
		if id == closeID {
			bg = 0xb73a48
			fg = 0xffffff
		}
	}
	if y >= 0 || hot {
		c.fill(x, y, w, h, 8, bg)
	}
	switch id {
	case closeID:
		c.symbol(0xe8bb, x, y, w, h, 12, fg)
		return
	case minimizeID:
		c.symbol(0xe921, x, y, w, h, 12, fg)
		return
	case previous, next, clearID:
		glyph := rune(0xe76b)
		if id == next {
			glyph = 0xe76c
		}
		if id == clearID {
			glyph = 0xe711
		}
		c.symbol(glyph, x, y, w, h, 12, fg)
		return
	case theme, mini, speed, side, instrumentID, orderID, toneID, groupID:
		c.text(label, x+3, y, w-22, h, 13, fg, 0, 1)
		c.symbol(0xe70d, x+w-24, y, 17, h, 10, fg)
		return
	}
	var glyph rune
	switch id {
	case settingsID:
		glyph = 0xe713
		if strings.HasPrefix(label, "返回") {
			glyph = 0xe72b
		}
	case playNextID:
		glyph = 0xe893
	case perform:
		glyph = 0xe768
		if busy() && ui.mode != "试听" {
			glyph = 0xe71a
		}
	case listen:
		glyph = 0xe7f6
		if label == "暂停" {
			glyph = 0xe769
		}
	case stop:
		glyph = 0xe71a
	case edit:
		glyph = 0xe70f
		if label == "返回曲库" {
			glyph = 0xe72b
		}
	case importSong:
		glyph = 0xe710
	case imageID:
		glyph = 0xeb9f
	}
	if glyph != 0 {
		size := 14
		if y < 0 || id == edit || id == importSong || id == imageID {
			size = 13
		}
		span := 0
		for _, v := range label {
			if v < 128 {
				span += size * 3 / 5
			} else {
				span += size
			}
		}
		start := x + (w-span-23)/2
		c.symbol(glyph, start, y, 16, h, 14, fg)
		c.text(label, start+23, y, w-23, h, size, fg, boolFace(id == perform), 0)
		return
	}
	c.text(label, x+3, y, w-6, h, 13, fg, boolFace(id >= option && fg == p.accent), 1)
}
func (f *front) transport(c canvas, p palette, b buttonFn) {
	c.fill(434, 405, 492, 1, 0, p.line)
	title := ui.score.Name
	if i := strings.Index(title, "（"+ui.score.Instrument); i > 0 {
		title = title[:i]
	}
	if title == "" {
		title = "请选择曲谱"
	}
	if ui.dirty {
		title = "未导出 · " + title
	}
	pos := ui.cue
	if ui.active != nil {
		pos = max(0, min(ui.active.pos(time.Now()), ui.score.Length))
	} else if ui.last == "演奏完成" {
		pos = ui.score.Length
	}
	c.text(title, 434, 415, 325, 31, 17, p.ink, 1, 0)
	c.text(seekTime(pos, ui.score.Length)+"  /  "+seekTime(ui.score.Length, ui.score.Length), 763, 415, 163, 31, 13, p.dim, 0, 2)
	c.fill(434, 451, 492, 5, 2, p.line)
	if pos > 0 && ui.score.Length > 0 {
		c.fill(434, 451, max(2, int(492*pos/ui.score.Length)), 5, 2, p.accent)
	}
	if ui.score.Length > 0 {
		x := 434 + int(492*pos/ui.score.Length)
		r := 6
		if f.dragging || f.hover == seekID {
			r = 8
		}
		c.fill(x-r, yTrack-r, 2*r, 2*r, r, p.accent)
	}
	b(speed, 434, 467, 86, 32, speeds[combo(ui.speedBox)], p.surface, p.ink)
	b(toneID, 528, 467, 154, 32, f.toneLabel(), p.selected, p.accent)
	c.text("启停", 692, 467, 33, 32, 13, p.dim, 0, 0)
	b(side, 728, 467, 96, 32, keyLabel(int(ui.sideVK)), p.surface, p.ink)
	editLabel := "工作室"
	editID := studioOpen
	if f.editing {
		editLabel = "返回曲库"
		editID = edit
	}
	if edition != "Play" {
		b(editID, 832, 467, 94, 32, editLabel, p.surface, p.ink)
	}
	preview, action := "试听", "开始游戏演奏"
	if ui.active != nil && ui.mode == "试听" {
		preview = "暂停"
		if !ui.active.pausedAt.IsZero() {
			preview = "继续"
		}
	}
	if ui.armed {
		action = "取消倒计时"
		if duet != nil {
			action = "取消共鸣"
		}
	} else if ui.active != nil && ui.mode == "游戏演奏" {
		action = "停止演奏"
	}
	b(listen, 434, 513, 112, 43, preview, p.surface, p.ink)
	b(perform, 558, 513, 144, 43, action, p.accent, p.on)
	nextLabel := "下一首"
	if k := f.prefs.Bindings[5]; k != 0 && len(keyLabel(k)) == 1 {
		nextLabel += " " + keyLabel(k)
	}
	b(playNextID, 714, 513, 104, 43, nextLabel, p.surface, p.accent)
	b(stop, 830, 513, 96, 43, "停止", p.surface, p.ink)
	status := ui.last
	if strings.HasPrefix(status, "曲谱已加载") {
		status = ui.score.Instrument + "   ·   演奏前请在原神中打开乐器"
		if ui.sideVK != 0 {
			status = ui.score.Instrument + "   ·   原神前台按 " + keyLabel(int(ui.sideVK)) + " 开始或停止"
		}
	}

	if f.hover == seekID && !f.dragging && (!busy() || ui.mode != "游戏演奏") {
		status = "拖动可选演奏起点，松开后点试听或开始游戏演奏"
		if ui.active != nil && ui.mode == "试听" {
			status = "拖动定位 · 松开后继续试听"
		}
	}
	if len(f.queue) > 0 && (strings.HasPrefix(ui.last, "曲谱已加载") || ui.last == "演奏完成" || ui.active != nil && !ui.armed) {
		status += "   ·   待播 " + f.lib.songs[f.queue[0]].name
	}
	width := 492
	if !ui.armed && (ui.active == nil || ui.mode == "试听") {
		status = f.soundStatus(status)
		if f.tone().rows == 2 {
			label := "原键 · 点此折叠"
			if f.prefs.FoldPreview {
				label = "已折叠 · 切回原键"
			}
			b(foldID, 788, 563, 138, 27, label, p.surface, p.accent)
			width = 348
		}
	}
	c.text(status, 434, 562, width, 30, 12, p.dim, 0, 0)
}
