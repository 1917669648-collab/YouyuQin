package main

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"strings"
)

func saveImage(out io.Writer, img image.Image) error { return png.Encode(out, img) }

var defaultKeys = [6]int{38, 40, 27, 32, 0, 'K'}

func keyLabel(k int) string {
	if k >= 65 && k <= 90 || k >= 48 && k <= 57 {
		return string(rune(k))
	}
	if k >= 112 && k <= 123 {
		return fmt.Sprintf("F%d", k-111)
	}
	return map[int]string{0: "关闭", 4: "中键", 5: "后退侧键", 6: "前进侧键", 27: "Esc", 32: "空格", 33: "PgUp", 34: "PgDn", 35: "End", 36: "Home", 37: "←", 38: "↑", 39: "→", 40: "↓", 45: "Insert", 46: "Delete"}[k]
}
func validBinding(index, k int) bool {
	if index >= 4 && k == 0 {
		return true
	}
	if k == 0 || k == 119 || k == 120 || keyLabel(k) == "" {
		return false
	}
	if index >= 4 {
		return !strings.ContainsRune(keys, rune(k)) && k != 27
	}
	return k > 6
}
func (f *front) restoreBindings() {
	b := f.prefs.Bindings
	seen := map[int]bool{}
	for i, v := range b {
		if !validBinding(i, v) || v != 0 && seen[v] {
			b = defaultKeys
			break
		}
		seen[v] = true
	}
	f.prefs.Bindings = b
	f.enableGameKey()
}
func (f *front) enableGameKey() {
	k := f.prefs.Bindings[4]
	f.nextEdge = sideGate{down: f.prefs.Bindings[5] != 0 && mouseDown(uintptr(f.prefs.Bindings[5]))}
	ui.sideVK = uintptr(k)
	ui.sideEdge = sideGate{down: k != 0 && mouseDown(uintptr(k))}
	hud.presses = 0
	hud.output = nil
	sel := 0
	if k == 5 || k == 6 {
		sel = k - 4
	}
	if ui.sideBox != 0 {
		sendMessage.Call(ui.sideBox, cbSetCurSel, arg(sel), 0)
	}
}
func (f *front) bind(k int) {
	index := f.recording - 1
	if index < 0 || index >= len(defaultKeys) {
		return
	}
	if index >= 4 && (k == 8 || k == 46) {
		k = 0
	}
	if !validBinding(index, k) {
		f.tip = "该键不可用。演奏键避开琴键，F8 / F9 保留。"
		return
	}
	for j, v := range f.prefs.Bindings {
		if k != 0 && j != index && v == k {
			f.tip = "此键已绑定其他动作，请换一个键"
			return
		}
	}
	f.prefs.Bindings[index] = k
	f.recording = 0
	f.enableGameKey()
	f.persist()
	f.tip = "快捷键已保存"
}
func (f *front) keyDown(k int) {
	if f.recording != 0 {
		f.bind(k)
		return
	}
	if f.popup != 0 {
		if k == 27 {
			f.click(0)
		}
		return
	}
	if f.settings {
		if k == 27 {
			f.click(settingsID)
		}
		return
	}
	if edition != "Play" && f.roll.open {
		f.rollKey(k)
		return
	}
	if modifiedKey() {
		return
	}
	if f.editing && (k == f.prefs.Bindings[0] || k == f.prefs.Bindings[1]) {
		if k == f.prefs.Bindings[0] {
			f.noteStep(-1)
		} else {
			f.noteStep(1)
		}
		return
	}
	switch k {
	case f.prefs.Bindings[5]:
		if k > 6 && !modifiedKey() {
			f.click(playNextID)
		}
	case f.prefs.Bindings[0]:
		f.move(-1)
	case f.prefs.Bindings[1]:
		f.move(1)
	case f.prefs.Bindings[2]:
		f.click(stop)
	case f.prefs.Bindings[3]:
		f.click(listen)
	}
}
func (f *front) settingsPanel(c canvas, p palette, b buttonFn) {
	if updates.page {
		updates.panel(c, p, b)
		return
	}
	label := "版本与更新"
	if updates.notify {
		label = "发现新版本"
	}
	b(versionID, 782, 20, 144, 34, label, p.surface, p.accent)
	c.text("设置", 433, 15, 130, 42, 24, p.ink, 1, 0)
	c.text("背景图", 434, 71, 80, 35, 15, p.ink, 1, 0)
	b(imageID, 641, 70, 146, 34, "选择图片", p.selected, p.accent)
	b(restoreID, 799, 70, 126, 34, "恢复默认背景", p.surface, p.ink)
	c.text("支持 PNG 和 JPEG，建议使用 5 : 6 的竖图。", 434, 114, 490, 28, 13, p.dim, 0, 0)
	c.fill(434, 164, 492, 1, 0, p.line)
	c.text("快捷键", 434, 185, 160, 33, 16, p.ink, 1, 0)
	b(resetID, 822, 186, 104, 30, "恢复默认", p.surface, p.ink)
	for i, label := range []string{"上移选曲", "下移选曲", "停止", "试听 / 暂停", "游戏内开始 / 停止", "播放下一首"} {
		y := 232 + i*46
		scope := "主窗口"
		if i == 5 {
			scope = "窗口 / 原神"
		}
		if i == 4 {
			scope = "原神前台"
		}
		c.text(label, 434, y, 195, 33, 14, p.ink, 0, 0)
		c.text(scope, 648, y, 102, 33, 13, p.dim, 0, 0)
		text := keyLabel(f.prefs.Bindings[i])
		bg := p.surface
		if f.recording == i+1 {
			text = "请按新键…"
			bg = p.selected
		}
		b(bindID+i, 773, y, 152, 33, text, bg, p.accent)
	}
	c.text("点选键位后按新键。后两项支持侧键，按 Delete 解除绑定。", 434, 524, 492, 24, 13, p.dim, 0, 0)
	if f.tip == "" {
		c.text("请避开游戏已有快捷键，幽鱼琴不会拦截它们。", 434, 550, 492, 25, 13, p.dim, 0, 0)
	}
	c.text(f.tip, 434, 550, 492, 26, 13, p.accent, 0, 0)
}
func (f *front) extraClick(id int) bool {
	switch {
	case id == closeID:
		win("PostMessageW", f.h, wmClose, 0, 0)
	case id == minimizeID:
		show.Call(f.h, 6)
	case id == settingsID:
		if busy() {
			ui.state("停止演奏后可进入设置")
			return true
		}
		f.settings = !f.settings
		updates.page = f.settings && updates.notify
		f.tip = ""
		f.recording = 0
		if f.settings || f.editing {
			show.Call(f.search, 0)
		} else {
			show.Call(f.search, 5)
		}
	case id == clearID:
		put(f.search, "")
		win("SetFocus", f.search)
	case f.settings:
		if updates.page || id == versionID {
			f.recording = 0
			updates.click(id)
			return true
		}
		f.recording = 0
		switch {
		case id == imageID:
			f.pickBackground()
		case id == restoreID:
			f.prefs.Background = false
			prepareArt()
			f.persist()
			f.tip = "已恢复默认背景"
		case id == resetID:
			f.prefs.Bindings = defaultKeys
			f.enableGameKey()
			f.persist()
			f.tip = "已恢复默认快捷键"
		case id >= bindID && id < bindID+len(defaultKeys):
			f.recording = id - bindID + 1
			f.tip = "点击空白处可取消录入"
		}
	default:
		return false
	}
	return true
}
