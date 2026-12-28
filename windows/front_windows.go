package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

type front struct {
	studioSpeed  int
	roll         rollState
	groups       groupState
	audio        previewState
	lastProgress time.Time
	dragging     bool
	instrument   string
	queue        []int
	nextEdge     sideGate
	extra
	h                     uintptr
	lib                   library
	prefs                 preferences
	config                string
	selected, page, hover int
	areas                 []area
	popup, scroll         int
}
type area struct{ id, x, y, w, h int }

var home = front{selected: -1}

const (
	importSong = iota + 1
	theme
	mini
	previous
	next
	edit
	speed
	side
	listen
	perform
	stop
	row = 100
)

const option = 10000000

var themes = []string{"晴岚", "月白", qizhiName}
var hudThemes = []string{"跟随主界面", "晴岚", "月白", qizhiName}
var speeds = []string{"0.75 ×", "1.00 ×", "1.25 ×"}
var sides = []string{"关闭", "后退侧键", "前进侧键"}

func busy() bool { return ui.active != nil || ui.armed }
func (f *front) invalidate() {
	if f.h != 0 {
		win("InvalidateRect", f.h, 0, 0)
	}
}
func (f *front) hit(x, y int) int {
	for _, a := range f.areas {
		if x >= px(a.x) && x < px(a.x+a.w) && y >= px(a.y) && y < px(a.y+a.h) {
			return a.id
		}
	}
	return 0
}
func (f *front) draw(c canvas) {
	p := skins[f.prefs.Theme]
	c.fill(-shift, 0, clientWidth, 600, 0, p.paper)
	gd("BitBlt", uintptr(c), arg(-px(shift)), 0, arg(painting.w), arg(painting.h), uintptr(painting.dc), 0, 0, 0xcc0020)
	c.text("幽鱼琴", 20-shift, 552, 200, 28, 14, 0xfff1d9, 0, 0)
	f.areas = f.areas[:0]
	region := func(id, x, y, w, h int) bool { f.areas = append(f.areas, area{id, x, y, w, h}); return f.hover == id }
	button := func(id, x, y, w, h int, label string, bg, fg int) {
		hot := region(id, x, y, w, h)
		c.action(p, id, label, x, y, w, h, bg, fg, hot)
	}
	defer f.bar(c, p, button)
	if f.settings {
		f.settingsPanel(c, p, button)
		return
	}
	if edition != "Play" && f.roll.open {
		f.drawRoll(c, p, button)
	} else {
		if f.editing {
			f.notePanel(c, p, button)
		} else {
			f.list(c, p, region, button)
			if duet == nil {
				button(singleDuetID, 104, 546, 124, 36, "单曲共鸣", p.surface, p.accent)
				button(resonanceID, 238, 546, 138, 36, "全库共鸣", p.surface, p.accent)
			} else {
				button(resonanceID, 104, 546, 272, 36, "取消共鸣", p.surface, p.accent)
			}
		}
		region(seekID, 426, 443, 508, 22)
		f.transport(c, p, button)
	}
	if f.popup != 0 {
		labels, cur, x, y := f.options()
		n := min(f.menuRows(), len(labels))
		width := 154
		if f.popup == groupID || f.popup == assignID || f.popup == toneID {
			width = 240
		}
		if f.popup == noteTime {
			width = 396
		}
		f.areas = f.areas[:0]
		c.fill(x-1, y-1, width+2, n*37+12, 10, p.dim)
		c.fill(x, y, width, n*37+10, 9, p.surface)
		for j := 0; j < n; j++ {
			i := j + f.scroll
			label := labels[i]
			if f.popup == noteTime {
				label = timeLabel(i)
			}
			dy := y + 5 + j*37
			hot := region(option+i, x+4, dy, width-8, 36)
			if i == cur || hot {
				c.fill(x+4, dy, width-8, 35, 6, p.selected)
			}
			if i == cur {
				c.text("✓", x+8, dy, 22, 35, 15, p.accent, 1, 1)
			}
			c.text(label, x+36, dy, width-45, 35, 14, p.ink, 0, 0)
		}
	}
}
func combo(h uintptr) int {
	i, _, _ := sendMessage.Call(h, cbGetCurSel, 0, 0)
	if i > 2 {
		return 0
	}
	return int(i)
}
func (f *front) persist() {
	if f.prefs.save(f.config) != nil {
		ui.state("无法保存偏好，请检查文件夹写入权限")
	}
}
func (f *front) choose(i int) bool {
	if i < 0 || i >= len(f.lib.songs) {
		return false
	}
	if busy() {
		ui.halt("已停止")
	}
	v := f.lib.songs[i]
	ok := ui.setScore(v.path)
	if ok {
		f.selected = i
		f.page = f.resultPage(i)
		f.prefs.Selected = filepath.Base(v.path)
		f.persist()
	}
	f.invalidate()
	return ok
}
func (f *front) add(paths []string) {
	if busy() {
		ui.state("请先停止播放再导入")
		return
	}
	last, added, rejected := -1, 0, 0
	why := ""
	for _, path := range paths {
		i, created, e := f.lib.add(path)
		if e != nil {
			why = e.Error()
			rejected++
			continue
		}
		last = i
		if created {
			added++
		}
	}
	if last >= 0 {
		if f.search != 0 {
			put(f.search, "")
		}
		f.query = ""
		f.groups.current = ""
		f.instrument = ""
		f.choose(last)
	}
	if rejected > 0 {
		ui.state(fmt.Sprintf("新增 %d 首，跳过 %d 份 · %s", added, rejected, why))
	} else if added == 0 {
		ui.state("曲谱已在库中")
	} else {
		ui.state(fmt.Sprintf("曲库新增 %d 首", added))
	}
	f.invalidate()
}
func (f *front) menuRows() int {
	if f.popup == toneID {
		return len(timbres)
	}
	if f.popup == groupID || f.popup == assignID {
		return 12
	}
	if f.popup == instrumentID {
		return 12
	}
	return 7
}
func (f *front) options() ([]string, int, int, int) {
	switch f.popup {
	case groupID, assignID:
		return f.groupOptions()
	case toneID:
		if f.roll.open {
			return f.toneOptions(), timbreIndex(f.prefs.PreviewTone), 398, 63
		}
		return f.toneOptions(), timbreIndex(f.prefs.PreviewTone), 528, 48
	case instrumentID:
		labels, cur := f.instruments()
		return labels, cur, 670, 91
	case orderID:
		return orders, f.prefs.Order, 560, 192
	case noteTime:
		return make([]string, timeCount()), selection(ui.timeBox), 482, 113
	case theme:
		return themes, f.prefs.Theme, 475, 2
	case mini:
		return hudThemes, f.prefs.Overlay, 610, 2
	case speed:
		if f.roll.open {
			return speeds, f.studioSpeed - 1, 292, 63
		}
		return speeds, combo(ui.speedBox), 434, 347
	default:
		return sides, combo(ui.sideBox), 699, 347
	}
}
func (f *front) selectOption(id int) {
	kind := f.popup
	labels, _, _, _ := f.options()
	if (kind == theme || kind == mini) && !f.editing {
		show.Call(f.search, 5)
	}
	f.popup = 0
	f.hover = 0
	i := id - option
	if i < 0 || i >= len(labels) {
		return
	}
	switch kind {
	case groupID, assignID:
		f.groupSelect(kind, i, labels)
		return
	case toneID:
		f.changeTone(timbres[i].id, f.prefs.FoldPreview)
		return
	case instrumentID:
		f.instrument = ""
		if i != 0 {
			f.instrument = labels[i]
		}
		f.page = 0
		return
	case orderID:
		f.prefs.Order = i
	case noteTime:
		if !busy() {
			sendMessage.Call(ui.timeBox, cbSetCurSel, arg(i), 0)
		}
		return
	case theme:
		old := f.prefs.qizhiArt()
		f.prefs.Theme = i
		if f == &home && old != f.prefs.qizhiArt() {
			prepareArt()
		}
		if f.search != 0 {
			f.searchColors()
		}
	case mini:
		f.prefs.Overlay = i
	case speed:
		if f.roll.open {
			if ui.active != nil && i != f.studioSpeed-1 {
				if err := ui.retime(f, []int{75, 100, 125}[i]); err != nil {
					f.audio.lastErr = err.Error()
					return
				}
			}
			f.studioSpeed = i + 1
			f.prefs.StudioRate = i + 1
			if f.config != "" {
				f.persist()
			}
			return
		}
		if ui.active != nil && ui.mode == "试听" && !ui.armed && i != combo(ui.speedBox) {
			if err := ui.retime(f, []int{75, 100, 125}[i]); err != nil {
				f.audio.lastErr = err.Error()
				return
			}
			sendMessage.Call(ui.speedBox, cbSetCurSel, arg(i), 0)
			f.prefs.MainRate = i + 1
			if f.config != "" {
				f.persist()
			}
		} else if !busy() {
			sendMessage.Call(ui.speedBox, cbSetCurSel, arg(i), 0)
			f.prefs.MainRate = i + 1
			if f.config != "" {
				f.persist()
			}
		}
		return
	case side:
		if i > 0 && f.prefs.Bindings[5] == 4+i {
			ui.state("该侧键已用于下一首")
			return
		}
		if !busy() {
			sendMessage.Call(ui.sideBox, cbSetCurSel, arg(i), 0)
			ui.chooseSide()
		}
		return
	}
	if f.search != 0 && !f.editing {
		show.Call(f.search, 5)
	}
	hud.previous = ""
	f.persist()
}
func (f *front) click(id int) {
	defer f.invalidate()
	if f.popup != 0 && id >= settingsID && id <= closeID {
		if (f.popup == theme || f.popup == mini) && !f.editing {
			show.Call(f.search, 5)
		}
		f.popup = 0
	}
	if f.popup != 0 {
		f.selectOption(id)
		return
	}
	if id == resonanceID || id == singleDuetID {
		startDuet(id == singleDuetID)
		return
	}
	if edition != "Play" && !f.settings && f.studioClick(id) {
		return
	}
	if f.editing && f.noteClick(id) {
		return
	}
	if f.extraClick(id) {
		return
	}
	if id >= option {
		return
	}
	if id >= queueBase {
		f.toggleQueue(id - queueBase)
		return
	}
	if id >= assignBase {
		f.groups.target = id - assignBase
		f.popup = assignID
		f.scroll = 0
		return
	}
	if id >= likeBase {
		f.groupResult(f.changeGroup(liked, liked, id-likeBase))
		return
	}
	if id >= row {
		f.choose(id - row)
		return
	}
	switch id {
	case searchFocus:
		win("SetFocus", f.search)
	case previous:
		f.page = max(f.page-1, 0)
	case next:
		f.page = min(f.page+1, (len(f.matches())-1)/rows)
	case playNextID:
		if !ui.armed && (ui.active == nil || ui.mode == "试听") {
			f.advance(nil, false)
		}
	case groupID:
		f.popup = groupID
		f.scroll = 0
	case clearQueueID:
		f.queue = nil
	case foldID:
		f.changeTone(f.prefs.PreviewTone, !f.prefs.FoldPreview)
	case theme, mini, speed, side, instrumentID, orderID, toneID:
		if id == toneID && (ui.armed || ui.active != nil && ui.mode != "试听") {
			return
		}
		if id == toneID {
			f.scanBanks()
		}
		if busy() && (id == side || id == speed && (ui.armed || ui.mode != "试听")) {
			ui.state("请先停止播放")
			return
		}
		f.popup = id
		if id == theme || id == mini {
			show.Call(f.search, 0)
		}
		f.hover = 0
		labels, cur, _, _ := f.options()
		f.scroll = min(cur, max(0, len(labels)-f.menuRows()))
	case listen:
		f.audio.lastErr = ""
		if ui.active != nil {
			ui.toggle()
		} else {
			ui.start(false)
		}
	case perform:
		f.audio.lastErr = ""
		if ui.armed {
			ui.cancelStart("已取消倒计时")
		} else if ui.active != nil && ui.mode != "试听" {
			ui.halt("已停止")
		} else {
			ui.start(true)
		}
	case stop:
		f.audio.lastErr = ""
		ui.halt("已停止")
	case edit:
		if f.roll.open {
			f.leaveStudio(false)
			return
		}
		if ui.edit != nil {
			f.editing = !f.editing
			if f.editing {
				show.Call(f.search, 0)
			} else {
				show.Call(f.search, 5)
			}
		}
	case importSong:
		if busy() {
			ui.state("请先停止播放")
			return
		}
		ui.openScore()
	}
}

var shell = syscall.NewLazyDLL("shell32.dll")

func dropped(h uintptr) []string {
	defer shell.NewProc("DragFinish").Call(h)
	query := shell.NewProc("DragQueryFileW")
	n, _, _ := query.Call(h, 0xffffffff, 0, 0)
	var paths []string
	for i := uintptr(0); i < min(n, 256); i++ {
		length, _, _ := query.Call(h, i, 0, 0)
		if length == 0 || length > 32767 {
			continue
		}
		buf := make([]uint16, length+1)
		got, _, _ := query.Call(h, i, uintptr(unsafe.Pointer(&buf[0])), length+1)
		if got == length {
			paths = append(paths, syscall.UTF16ToString(buf))
		}
	}
	return paths
}
func frontProc(h uintptr, m uint32, w, l uintptr) uintptr {
	if edition != "Play" && home.roll.open && !home.settings && home.popup == 0 && home.rollMouse(h, m, w, l) {
		return 0
	}
	switch m {
	case wmCommand:
		if w&65535 == searchID && w>>16 == 0x300 {
			home.searchChange()
		}
		return 0
	case 0x133:
		if l == home.search {
			p := skins[home.prefs.Theme]
			gd("SetTextColor", w, rgb(p.ink))
			gd("SetBkColor", w, rgb(p.surface))
			return home.brush
		}
	case 0x2a3:
		home.hover = 0
		home.invalidate()
		return 0
	case 0x1f, 0x215:
		if home.dragging {
			home.audio.resume = false
			home.dragging = false
			home.invalidate()
			if m == 0x1f {
				win("ReleaseCapture")
			}
		}
	case 0x201:
		win("SetFocus", h)
		x := int(int16(l)) - px(shift)
		if home.popup == 0 && !home.settings && home.hit(x, int(int16(l>>16))-px(top)) == seekID && ui.score.Length > 0 {
			if ui.active != nil && ui.mode != "试听" {
				return 0
			}
			home.audio.captureSeek(ui.active)
			ui.halt("定位")
			home.dragging = true
			win("SetCapture", h)
			home.dragTo(x)
			return 0
		}
		if int(int16(l>>16)) < px(top) && int(int16(l)) < px(485+shift) {
			win("ReleaseCapture")
			win("SendMessageW", h, 0xa1, 2, 0)
		}
		return 0
	case 0x20b, 0x207:
		if home.recording >= 5 {
			k := 4
			if m == 0x20b {
				k = 4 + int(w>>16)
			}
			home.bind(k)
			home.invalidate()
		} else if home.prefs.Bindings[5] != 0 && (m == 0x207 && home.prefs.Bindings[5] == 4 || m == 0x20b && home.prefs.Bindings[5] == 4+int(w>>16)) && !home.settings && !home.editing && home.popup == 0 && !modifiedKey() {
			home.click(playNextID)
		}
		return 1
	case 15:
		var ps [10]uint64
		dc, _, _ := user32.NewProc("BeginPaint").Call(h, uintptr(unsafe.Pointer(&ps)))
		buf := bitmap(px(clientWidth), px(600+top))
		gd("SetViewportOrgEx", uintptr(buf.dc), arg(px(shift)), arg(px(top)), 0)
		home.draw(buf.dc)
		gd("SetViewportOrgEx", uintptr(buf.dc), 0, 0, 0)
		gd("BitBlt", dc, 0, 0, arg(buf.w), arg(buf.h), uintptr(buf.dc), 0, 0, 0xcc0020)
		buf.close()
		user32.NewProc("EndPaint").Call(h, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 20:
		return 1
	case 0x200, 0x202:
		if home.dragging {
			home.dragTo(int(int16(l)) - px(shift))
			if m == 0x202 {
				home.dragging = false
				win("ReleaseCapture")
				home.finishSeek()
				home.invalidate()
			}
			return 0
		}
		id := home.hit(int(int16(l))-px(shift), int(int16(l>>16))-px(top))
		if id != home.hover {
			if home.hover == 0 && id != 0 {
				track := [3]uintptr{24 | 1<<32, h, 0}
				user32.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&track[0])))
			}
			home.hover = id
			home.invalidate()
		}
		if id != 0 {
			win("SetCursor", win("LoadCursorW", 0, 32649))
		}
		if m == 0x202 {
			home.click(id)
		}
		return 0
	case 8:
		if (home.popup == theme || home.popup == mini) && !home.editing {
			show.Call(home.search, 5)
		}
		home.popup = 0
		home.hover = 0
		home.invalidate()
		return 0
	case 0x20a:
		if home.settings {
			return 0
		}
		if home.popup != 0 {
			labels, _, _, _ := home.options()
			d := 1
			if int16(w>>16) > 0 {
				d = -1
			}
			home.scroll = max(0, min(len(labels)-home.menuRows(), home.scroll+d))
			home.invalidate()
			return 0
		}
		if home.editing {
			if int16(w>>16) > 0 {
				home.noteStep(-1)
			} else {
				home.noteStep(1)
			}
			return 0
		}
		if int16(w>>16) > 0 {
			home.click(previous)
		} else {
			home.click(next)
		}
		return 0
	case 0x100:
		if home.dragging {
			return 0
		}
		if l&(1<<30) == 0 {
			home.keyDown(int(w))
			home.invalidate()
		}
		return 0
	case 0x233:
		if home.settings {
			shell.NewProc("DragFinish").Call(w)
			return 0
		}
		if paths := dropped(w); len(paths) > 0 {
			if home.roll.open {
				ui.state("请先返回曲库再导入")
				home.invalidate()
				return 0
			}
			if home.editing && !busy() {
				home.click(edit)
			}
			home.add(paths)
		}
		return 0
	case wmClose:
		if ui.allowDiscard() {
			ui.halt("已关闭")

			win("DestroyWindow", ui.win)
			win("DestroyWindow", h)
		}
		return 0
	}
	return win("DefWindowProcW", h, uintptr(m), w, l)
}
func (f *front) init(inst uintptr) bool {
	initIcon()
	register("YouyuLibrary", frontProc, inst)
	style := uintptr(0x820a0000)
	r := box(0, 0, clientWidth, 600+top)
	user32.NewProc("AdjustWindowRect").Call(uintptr(unsafe.Pointer(&r)), style, 0)
	width, height := int(r.r-r.l), int(r.b-r.t)
	f.h, _, _ = user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(u("YouyuLibrary"))), uintptr(unsafe.Pointer(u("幽鱼琴   ·   "+pcVersion+"-"+edition+" · "+duetVersion))), style, arg((int(win("GetSystemMetrics", 0))-width)/2), arg((int(win("GetSystemMetrics", 1))-height)/2-12), arg(width), arg(height), 0, 0, inst, 0)
	if f.h == 0 {
		return false
	}
	shell.NewProc("DragAcceptFiles").Call(f.h, 1)
	// Limit cross-integrity file drop messages to the library window.
	for _, msg := range []uintptr{0x233, 0x49, 0x4a} {
		win("ChangeWindowMessageFilterEx", f.h, msg, 1, 0)
	}
	exe, _ := os.Executable()
	root := filepath.Dir(exe)
	f.config = filepath.Join(root, "preferences.json")
	loadSkins(filepath.Join(root, "themes"))
	f.prefs.load(f.config)
	if rate := f.prefs.MainRate; rate >= 1 && rate <= 3 {
		sendMessage.Call(ui.speedBox, cbSetCurSel, arg(rate-1), 0)
	}
	if rate := f.prefs.StudioRate; rate >= 1 && rate <= 3 {
		f.studioSpeed = rate
	}
	f.scanBanks()
	f.useIcon()
	f.restoreBindings()
	f.setupSearch(inst)
	if f.prefs.Background {
		img, e := loadBackground(f.bgPath())
		if e == nil {
			paintImage(img)
		} else {
			f.prefs.Background = false
		}
	}
	if !f.prefs.Background {
		prepareArt()
	}
	f.lib.dir = filepath.Join(root, "scores")
	bad := f.lib.scan()
	groupErr := f.loadGroups()
	if len(os.Args) > 1 && !healthRun() {
		f.add(os.Args[1:])
	} else {
		index := 0
		for i, v := range f.lib.songs {
			if filepath.Base(v.path) == f.prefs.Selected {
				index = i
			}
		}
		if index >= 0 && index < len(f.lib.songs) && ui.setScore(f.lib.songs[index].path) {
			f.selected = index
			f.page = f.resultPage(index)
		}
	}
	if groupErr != nil {
		ui.state(groupErr.Error())
	} else if bad > 0 {
		ui.state(fmt.Sprintf("已跳过 %d 份无效曲谱", bad))
	}
	show.Call(f.h, 5)
	return true
}
