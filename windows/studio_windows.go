package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	studioOpen = 11000000 + iota
	studioBack
	studioExport
	studioUndo
	studioRedo
	studioDelete
	studioLoop
	studioClear
	studioGrid
	studioMinus
	studioPlus
	studioFollow
	studioOld
	studioLeft
	studioRight
	studioCheck
)
const (
	gridLeft     = -8
	gridRight    = 936
	gridWidth    = gridRight - gridLeft
	rowTop       = 106
	rowHeight    = 17
	rowBottom    = rowTop + 21*rowHeight
	dragOverview = -1
	dragRange    = 1
	dragNew      = 2
	dragMove     = 3
	dragResize   = 4
)

var snapNames = []string{"自由", "1/8", "1/16", "1/32"}

func (r *rollState) x(t int64) int {
	return gridLeft + int(math.Round(float64(t-r.view)*gridWidth/float64(r.span)))
}
func (r *rollState) tick(x int) int64 {
	return r.view + int64(math.Round(float64(min(gridWidth, max(0, x-gridLeft)))*float64(r.span)/gridWidth))
}
func (r *rollState) bounds(n rollNote) (int, int) {
	x := r.x(n.start)
	return x, max(x+5, r.x(n.end))
}
func (r *rollState) hit(x, row int) int {
	for i := len(r.notes) - 1; i >= 0; i-- {
		n := r.notes[i]
		if n.key != keys[20-row] {
			continue
		}
		l, h := r.bounds(n)
		if x >= l && x < h {
			return i
		}
	}
	return -1
}
func (r *rollState) pan(delta int64) {
	limit := max(0, ui.edit.tickFor(ui.score.Length)+int64(ui.edit.ppq)*4-r.span/3)
	r.view = min(limit, max(0, r.view+delta))
	r.follow = false
}
func (r *rollState) zoom(in bool) {
	mid := r.view + r.span/2
	if r.selected >= 0 {
		v := r.notes[r.selected].start
		if v >= r.view && v < r.view+r.span {
			mid = v
		}
	}
	if in {
		r.span = max(int64(ui.edit.ppq), r.span/2)
	} else {
		r.span = min(int64(ui.edit.ppq)*128, r.span*2)
	}
	r.view = max(0, mid-r.span/2)
}
func (f *front) leaveStudio(legacy bool) {
	if busy() {
		ui.halt("已停止")
	}
	ui.speed = f.roll.previousSpeed
	ui.cue = min(ui.cue, max(0, ui.score.Length-time.Millisecond))
	ui.sideEdge.down = ui.sideVK != 0 && mouseDown(ui.sideVK)
	f.roll = rollState{}
	f.editing = legacy
	ui.refreshSpans(0)
	if !legacy {
		show.Call(f.search, 5)
	}
	ui.state("已返回 · " + ui.score.Name)
	if ui.dirty {
		ui.state("修改尚未导出 · 可返回工作室另存 JSON")
	}
}
func (f *front) studioClick(id int) bool {
	r := &f.roll
	if id == studioOpen {
		if edition == "Play" {
			return true
		}
		if ui.edit == nil {
			ui.state("请先选择曲谱")
			return true
		}
		if busy() {
			ui.state("请先停止播放再进入工作室")
			return true
		}
		f.editing = true
		show.Call(f.search, 0)
		r.reset(&ui)
		if f.studioSpeed == 0 {
			f.studioSpeed = 2
		}
		f.audio.lastErr = ""
		ui.state("工作室")
		return true
	}
	if !r.open {
		return false
	}
	if r.drag != 0 {
		return true
	}
	r.message = ""
	f.audio.lastErr = ""
	switch id {
	case studioCheck:
		r.mobileCheck = !r.mobileCheck
	case studioBack:
		f.leaveStudio(false)
	case studioOld:
		f.leaveStudio(true)
	case studioExport:
		if busy() {
			ui.halt("已停止")
		}
		ui.state("请选择新的 JSON 文件名")
		ui.saveScore()
		r.message = ui.last
	case studioLeft:
		r.pan(-r.span / 2)
	case studioRight:
		r.pan(r.span / 2)
	case studioMinus:
		r.zoom(false)
	case studioPlus:
		r.zoom(true)
	case studioFollow:
		r.follow = !r.follow
		if r.follow {
			r.view = max(0, ui.edit.tickFor(f.rollPosition())-r.span/4)
		}
	case studioGrid:
		r.snap = (r.snap + 1) % len(snapNames)
		r.grid = 1
		if r.snap != 0 {
			r.grid = max(1, int64(ui.edit.ppq)>>r.snap)
		}
	case studioUndo, studioRedo, studioDelete:
		if busy() {
			ui.halt("已停止")
		}
		if id == studioDelete {
			if err := r.commit(&ui, r.selected, nil); err != nil {
				r.message = err.Error()
			}
		} else if id == studioUndo {
			r.undo(&ui, -1)
		} else {
			r.undo(&ui, 1)
		}
	case studioLoop, studioClear:
		oldA, oldB, enabled := r.a, r.b, r.loop
		at := f.rollPosition()
		if id == studioClear {
			r.a, r.b, r.loop = 0, 0, false
		} else if r.b > r.a {
			r.loop = !r.loop
		} else {
			if !r.chooseLoop(ui.edit.atTick(r.view), ui.edit.atTick(r.view+r.span), ui.score.Length) {
				r.message = "请在时间尺上拖出至少 0.1 秒的区间"
				return true
			}
		}
		if ui.active != nil {
			if err := ui.beginPreview(f, ui.active); err != nil {
				r.a, r.b, r.loop = oldA, oldB, enabled
				f.audio.lastErr = err.Error()
			}
		} else {
			r.cue = at
			if r.loop && (at < r.a || at >= r.b) {
				r.cue = r.a
			}
		}
	case listen:
		r.follow = true
		if !busy() && r.loop && (r.cue < r.a || r.cue >= r.b) {
			r.cue = r.a
		}
		f.playStudio()
	case stop:
		ui.halt("已停止")
		if r.loop {
			r.cue = r.a
		}
	case playNextID, perform, importSong:
		return true
	default:
		return false
	}
	return true
}
func (f *front) playStudio() {
	if ui.active != nil {
		ui.toggle()
	} else {
		ui.start(false)
	}
	if ui.active == nil {
		f.roll.message = ui.last
	}
}
func (f *front) rollKey(k int) {
	if f.roll.drag != 0 {
		return
	}
	ctrl := win("GetKeyState", 17)&0x8000 != 0
	if win("GetKeyState", 18)&0x8000 != 0 || ctrl && k != 'S' && k != 'Y' && k != 'Z' {
		return
	}
	id := 0
	switch k {
	case 32:
		id = listen
	case 27:
		if busy() {
			id = stop
		} else {
			id = studioBack
		}
	case 46:
		id = studioDelete
	case 37:
		id = studioLeft
	case 39:
		id = studioRight
	case 'Z':
		if ctrl {
			id = studioUndo
		}
	case 'Y':
		if ctrl {
			id = studioRedo
		}
	case 'S':
		if ctrl {
			id = studioExport
		}
	}
	if id != 0 {
		f.click(id)
	}
}
func (f *front) rollPosition() time.Duration {
	if ui.active != nil {
		return min(ui.score.Length, ui.active.pos(time.Now()))
	}
	return f.roll.cue
}
func (f *front) rollMouse(h uintptr, m uint32, w, l uintptr) bool {
	r := &f.roll
	if m == 0x20a {
		if r.drag != 0 {
			return true
		}
		dir := int64(1)
		if int16(w>>16) > 0 {
			dir = -1
		}
		if w&8 != 0 {
			r.zoom(dir < 0)
		} else {
			r.pan(dir * max(1, r.span/4))
		}
		f.invalidate()
		return true
	}
	if m == 0x1f || m == 0x215 || m == 8 {
		if r.drag != 0 {
			r.drag = 0
			f.invalidate()
			if m != 0x215 {
				win("ReleaseCapture")
			}
		}
		return false
	}
	if m != 0x201 && m != 0x202 && m != 0x200 && m != 0x204 {
		return false
	}
	x := int(math.Round(float64(int16(l))/scale)) - shift
	y := int(math.Round(float64(int16(l>>16))/scale)) - top
	row := min(20, max(0, (y-rowTop)/rowHeight))
	if r.drag == dragOverview || (r.drag == 0 && x >= 24 && x <= 936 && y >= 50 && y < 75 && m != 0x204) {
		left, width, limit := r.overview(max(1, ui.edit.tickFor(ui.score.Length)))
		raw := int(int16(l))
		if r.drag == 0 {
			if m == 0x200 {
				cursor := 32649
				if x >= left && x < left+width {
					cursor = 32644
				}
				win("SetCursor", win("LoadCursorW", 0, uintptr(cursor)))
				return true
			}
			if m != 0x201 {
				return true
			}
			if x < left || x >= left+width {
				r.view = min(limit, max(0, int64(math.Round(float64(x-24-width/2)*float64(limit)/float64(max(1, 912-width))))))
			}
			r.follow = false
			r.drag = dragOverview
			r.scrollX = raw
			r.scrollView = min(limit, r.view)
			win("SetCapture", h)
			f.invalidate()
		} else if m == 0x200 || m == 0x202 {
			// Use the original grab point in device pixels so reversing never accumulates rounding.
			dx := raw - r.scrollX
			travel := max(1, px(912-width))
			next := r.scrollView + int64(math.Round(float64(dx)*float64(limit)/float64(travel)))
			if dx != 0 || r.view <= limit {
				r.view = min(limit, max(0, next))
			}
			if m == 0x202 {
				r.drag = 0
				win("ReleaseCapture")
			}
			f.invalidate()
		}
		return true
	}
	if r.drag == 0 {
		if x < gridLeft || x >= gridRight || y < 76 || y >= rowBottom {
			return false
		}
		if m == 0x200 {
			cursor := 32649
			if y >= rowTop {
				i := r.hit(x, row)
				cursor = 32515
				if i >= 0 {
					_, end := r.bounds(r.notes[i])
					cursor = 32646
					if end-x <= 5 {
						cursor = 32644
					}
				}
			}
			win("SetCursor", win("LoadCursorW", 0, uintptr(cursor)))
			return true
		}
		if m == 0x202 {
			return true
		}
		r.message = ""
		f.audio.lastErr = ""
		if y < rowTop && m == 0x204 {
			f.click(studioClear)
			return true
		}
		if busy() {
			at := f.rollPosition()
			ui.halt("已停止")
			r.cue = at
		}
		r.anchor = r.tick(x)
		if y < rowTop {
			if m == 0x204 {
				f.click(studioClear)
				return true
			}
			r.drag = dragRange
			r.ghost = rollNote{start: r.anchor, end: r.anchor}
		} else {
			r.selected = r.hit(x, row)
			if m == 0x204 {
				if r.selected >= 0 {
					f.click(studioDelete)
				}
				return true
			}
			if r.selected < 0 {
				r.drag = dragNew
				start := r.round(r.anchor)
				r.ghost = rollNote{key: keys[20-row], start: start, end: start + max(r.grid, int64(ui.edit.ppq)/4)}
			} else {
				r.ghost = r.notes[r.selected]
				_, end := r.bounds(r.ghost)
				r.drag = dragMove
				if end-x <= min(6, max(2, (end-r.x(r.ghost.start))/3)) {
					r.drag = dragResize
				}
			}
		}
		win("SetCapture", h)
		f.invalidate()
		return true
	}
	if m != 0x200 && m != 0x202 {
		return true
	}
	t := r.tick(x)
	moved := absRoll(r.x(r.anchor)-x) >= 3
	switch r.drag {
	case dragRange:
		r.ghost.end = t
	case dragNew:
		if moved {
			r.ghost.end = max(r.ghost.start+r.grid, r.round(t))
		}
	case dragMove:
		orig := r.notes[r.selected]
		r.ghost = orig
		if moved {
			r.ghost.start = r.round(orig.start + t - r.anchor)
			r.ghost.end = r.ghost.start + max(1, orig.end-orig.start)
		}
		r.ghost.key = keys[20-row]
	case dragResize:
		r.ghost = r.notes[r.selected]
		if moved {
			r.ghost.end = max(r.ghost.start+1, r.round(t))
		}
	}
	if m == 0x202 {
		mode := r.drag
		r.drag = 0
		win("ReleaseCapture")
		if mode == dragRange {
			if !moved {
				r.cue = min(ui.edit.atTick(t), max(0, ui.score.Length-time.Millisecond))
				if r.cue < r.a || r.cue >= r.b {
					r.loop = false
				}
			} else if r.chooseLoop(ui.edit.atTick(r.anchor), ui.edit.atTick(t), ui.score.Length) {
				r.cue = r.a
			} else {
				r.message = "循环区间至少需要 0.1 秒"
			}
		} else if mode == dragNew || r.ghost != r.notes[r.selected] {
			if err := r.commit(&ui, r.selected, &r.ghost); err != nil {
				r.message = err.Error()
			}
		}
	}
	f.invalidate()
	return true
}
func absRoll(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Keep even very narrow views easy to grab. Painting and hit testing share geometry.
func (r *rollState) overview(total int64) (left, width int, limit int64) {
	limit = max(0, total-r.span)
	width = min(912, max(20, int(math.Round(912*float64(r.span)/float64(total)))))
	left = 24 + int(math.Round(float64(912-width)*float64(min(limit, r.view))/float64(max(1, limit))))
	return
}

func (f *front) drawRoll(c canvas, p palette, b buttonFn) {
	r := &f.roll
	c.fill(-shift, 0, clientWidth, 600, 0, p.paper)
	pos := f.rollPosition()
	now := ui.edit.tickFor(pos)
	if r.follow && busy() && r.drag == 0 && (now < r.view || now >= r.view+r.span) {
		r.view = max(0, now-r.span/8)
	}
	c.text("音乐工作室", -77, 9, 136, 36, 21, p.ink, 1, 0)
	title := ui.score.Name
	if ui.dirty {
		title = "●  " + title
	}
	c.text(title, 58, 10, 196, 34, 14, p.dim, 0, 0)
	b(speed, 263, 12, 94, 32, speeds[f.studioSpeed-1], p.surface, p.ink)
	b(toneID, 366, 12, 154, 32, f.toneLabel(), p.selected, p.accent)
	if f.tone().rows == 2 {
		label := "原键"
		if f.prefs.FoldPreview {
			label = "已折叠"
		}
		b(foldID, 529, 12, 72, 32, label, p.surface, p.accent)
	}
	b(studioOld, 614, 12, 90, 32, "延音编辑", p.surface, p.ink)
	b(studioExport, 715, 12, 113, 32, "导出 JSON", p.accent, p.on)
	b(studioBack, 839, 12, 97, 32, "返回曲库", p.surface, p.ink)
	c.text(rollTime(pos), -77, 49, 96, 24, 13, p.accent, 5, 0)
	if r.mobileCheck && (r.risk.source != ui.edit || r.risk.speed != f.studioSpeed) {
		r.risk = scanTouch(ui.edit, r.notes, f.studioSpeed)
	}
	// Full-song overview and current viewport.
	total := max(1, ui.edit.tickFor(ui.score.Length))
	overview := func(t int64) int { return 24 + int(min(total, t)*912/total) }
	c.fill(24, 58, 912, 5, 2, p.line)
	left, width, _ := r.overview(total)
	height := 11
	if r.drag == dragOverview {
		height = 15
	}
	c.fill(left, 60-height/2, width, height, height/2, p.accent)
	c.fill(overview(now)-2, 54, 4, 13, 1, p.ink)
	c.fill(-78, 76, 1014, rowBottom-76, 6, p.surface)
	c.text("时间尺", -76, 76, 65, 30, 12, p.dim, 0, 1)
	for i := 0; i < 21; i++ {
		y := rowTop + i*rowHeight
		k := 20 - i
		bg := p.paper
		if i%2 == 1 {
			bg = p.surface
		}
		c.fill(gridLeft, y, gridWidth, rowHeight, 0, bg)
		if r.selected >= 0 && keys[k] == r.notes[r.selected].key {
			c.fill(-78, y, 70, rowHeight, 2, p.selected)
		}
		c.text(fmt.Sprintf("%c", keys[k]), -75, y, 23, rowHeight, 12, p.ink, 5, 1)
		c.text(fmt.Sprintf("%c%d", "CDEFGAB"[k%7], 3+k/7), -48, y, 35, rowHeight, 11, p.dim, 5, 1)
		if i%7 == 0 {
			c.fill(-78, y, 1014, 1, 0, p.line)
		}
	}
	a, z := ui.edit.tickFor(r.a), ui.edit.tickFor(r.b)
	if r.drag == dragRange {
		a, z = min(r.anchor, r.ghost.end), max(r.anchor, r.ghost.end)
	}
	if z > a {
		l, h := max(gridLeft, r.x(a)), min(gridRight, r.x(z))
		if l < h {
			color := p.line
			if r.loop || r.drag == dragRange {
				color = p.selected
			}
			c.fill(l, 76, h-l, 30, 2, color)
			for i := 0; i < 21; i += 2 {
				c.fill(l, rowTop+i*rowHeight, h-l, rowHeight, 0, color)
			}
			c.fill(l, 76, h-l, 3, 0, p.accent)
		}
	}
	ppq := int64(ui.edit.ppq)
	step := ppq
	for step*gridWidth/r.span < 20 {
		step *= 2
	}
	for step > 1 && step%2 == 0 && step*gridWidth/r.span > 70 {
		step /= 2
	}
	stride := ppq
	for stride*gridWidth/r.span < 80 {
		stride *= 2
	}
	for t := (r.view + step - 1) / step * step; t <= r.view+r.span; t += step {
		x := r.x(t)
		if t%stride == 0 {
			c.fill(x, 81, 1, rowBottom-81, 0, p.dim)
			if x < gridRight-68 {
				c.text(rollTime(ui.edit.atTick(t)), x+4, 79, 73, 24, 11, p.dim, 5, 0)
			}
		} else {
			c.fill(x, rowTop, 1, rowBottom-rowTop, 0, p.line)
		}
	}
	draw := func(n rollNote, sel bool) {
		l, h := r.bounds(n)
		l = max(gridLeft, l)
		h = min(gridRight, h)
		if h <= l {
			return
		}
		y := rowTop + (20-strings.IndexByte(keys, n.key))*rowHeight + 2
		col := p.accent
		fg := p.on
		if ui.active != nil && n.start <= now && now < n.end {
			col = p.hud
			fg = p.glow
			c.fill(-78, y, 3, 13, 1, p.accent)
		}
		if sel {
			col = p.hud
			fg = p.glow
		}
		if r.mobileCheck && r.risk.marks[n.start] != "" {
			col = 0xc24343
			fg = 0xffffff
		}
		c.fill(l, y, max(2, h-l-1), 13, 3, col)
		if h-l > 25 {
			c.text(string(n.key), l+2, y-1, h-l-6, 14, 10, fg, 5, 0)
		}
		if sel && h-l > 7 {
			c.fill(h-5, y+3, 2, 7, 1, fg)
		}
	}
	for i, n := range r.notes {
		if n.start > r.view+r.span {
			break
		}
		if n.end >= r.view && i != r.selected {
			draw(n, false)
		}
	}
	if r.drag >= dragNew {
		draw(r.ghost, true)
	} else if r.selected >= 0 {
		draw(r.notes[r.selected], true)
	}
	if x := r.x(now); x >= gridLeft && x < gridRight {
		c.fill(x, 80, 2, rowBottom-80, 0, p.ink)
		c.fill(x-3, 78, 8, 6, 2, p.ink)
	}
	btn := func(id, x, width int, label string, active bool) {
		bg, fg := p.surface, p.ink
		if active {
			bg, fg = p.accent, p.on
		}
		b(id, x, 476, width, 31, label, bg, fg)
	}
	playLabel := "试听"
	if ui.active != nil {
		playLabel = "暂停"
		if !ui.active.pausedAt.IsZero() {
			playLabel = "继续"
		}
	}
	btn(listen, -77, 86, playLabel, true)
	btn(stop, 16, 72, "停止", false)
	btn(studioLoop, 101, 105, "A/B 循环", r.loop)
	btn(studioClear, 213, 61, "清除", false)
	rangeText := "拖动时间尺选区"
	if r.b > r.a {
		rangeText = rollTime(r.a) + "  –  " + rollTime(r.b)
	}
	c.text(rangeText, 286, 476, 195, 31, 13, p.dim, 5, 0)
	btn(studioFollow, 482, 65, "跟随", r.follow)
	btn(studioLeft, 557, 43, "‹", false)
	btn(studioRight, 605, 43, "›", false)
	btn(studioMinus, 659, 44, "−", false)
	btn(studioPlus, 708, 44, "＋", false)
	btn(studioGrid, 764, 172, "吸附  ·  "+snapNames[r.snap], false)
	c.fill(-77, 520, 1013, 1, 0, p.line)
	label := fmt.Sprintf("%d 个音符", len(r.notes))
	if r.selected >= 0 || r.drag >= dragNew {
		n := r.ghost
		if r.drag < dragNew {
			n = r.notes[r.selected]
		}
		label = fmt.Sprintf("%c   ·   %s   /   %d ms", n.key, rollTime(ui.edit.atTick(n.start)), (ui.edit.atTick(n.end) - ui.edit.atTick(n.start)).Milliseconds())
	}
	c.text(label, -76, 529, 323, 30, 14, p.ink, 1, 0)
	if ui.dirty {
		c.text("尚未导出", 245, 529, 110, 30, 13, p.accent, 1, 0)
	}
	checkLabel := "手机检查 · 关"
	if r.mobileCheck {
		checkLabel = fmt.Sprintf("手机检查 · %d 处", len(r.risk.marks))
	}
	btnCheckBG := p.surface
	if r.mobileCheck {
		btnCheckBG = p.selected
	}
	b(studioCheck, 464, 529, 182, 30, checkLabel, btnCheckBG, p.accent)
	b(studioUndo, 657, 529, 84, 30, "撤销", p.surface, p.ink)
	b(studioRedo, 748, 529, 84, 30, "重做", p.surface, p.ink)
	b(studioDelete, 840, 529, 96, 30, "删除音符", p.selected, p.accent)
	hint := "空白处点按或拖画添加音符    ·    拖动音块移调或移动，拖右端改时长    ·    右键删除    ·    滚轮平移，Ctrl + 滚轮缩放    ·    空格试听"
	if busy() {
		hint = f.soundStatus(ui.last)
		if r.loop && f.audio.lastErr == "" {
			hint = "区间循环    ·    " + hint
		}
	} else if r.message != "" {
		hint = r.message
	} else if f.audio.lastErr != "" {
		hint = f.audio.lastErr
	}
	if r.mobileCheck && r.message == "" && f.audio.lastErr == "" {
		hint = r.risk.hint(r.view, r.span)
	}
	c.text(hint, -76, 564, 1011, 26, 12, p.dim, 0, 0)
}
