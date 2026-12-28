package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/jpeg"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

//go:embed appicons/qizhi.ico
var iconData []byte
var appIcon uintptr

const (
	top         = 40
	rows        = 6
	settingsID  = 20
	minimizeID  = 21
	closeID     = 22
	clearID     = 23
	imageID     = 24
	restoreID   = 25
	resetID     = 26
	bindID      = 40
	searchFocus = 51
	searchID    = 707
)

type extra struct {
	search, brush     uintptr
	query             string
	settings, editing bool
	recording         int
	tip               string
}

func initIcon() {
	data := iconData
	entry := data[6:]
	for j := 0; j < int(binary.LittleEndian.Uint16(data[4:6])); j++ {
		candidate := data[6+j*16:]
		if candidate[0] == 128 && candidate[1] == 128 {
			entry = candidate
			break
		}
	}
	off := binary.LittleEndian.Uint32(entry[12:])
	n := binary.LittleEndian.Uint32(entry[8:])
	appIcon, _, _ = user32.NewProc("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&data[off])), uintptr(n), 1, 0x30000, 128, 128, 0)
}
func (f *front) useIcon() {
	for _, h := range []uintptr{f.h, ui.win} {
		if h != 0 {
			for _, size := range []uintptr{0, 1} {
				sendMessage.Call(h, 0x80, size, appIcon)
			}
		}
	}
}
func icon(c canvas, x, y, n int) {
	win("DrawIconEx", uintptr(c), arg(px(x)), arg(px(y)), appIcon, arg(px(n)), arg(px(n)), 0, 0, 3)
}

type buttonFn func(int, int, int, int, int, string, int, int)

func (f *front) bar(c canvas, p palette, b buttonFn) {
	c.fill(-shift, -top, clientWidth, top, 0, p.paper)
	icon(c, 14-shift, -32, 24)
	c.text("Y O U Y U Q I N", 47-shift, -top, 112, top, 13, p.ink, 5, 0)
	c.text(pcVersion+"-"+edition+"  ·  "+duetVersion, 162-shift, -top, 275, top, 12, p.dim, 0, 0)
	miniName := hudThemes[f.prefs.Overlay]
	if f.prefs.Overlay == 0 {
		miniName = "同步"
	}
	if !f.settings {
		b(theme, 499, -36, 124, 31, "主题", p.surface, p.ink)
		b(mini, 626, -36, 119, 31, "小窗  ·  "+miniName, p.surface, p.ink)
	}
	label := "设置"
	if updates.notify && !busy() {
		label = "有更新"
	}
	if f.settings {
		label = "返回曲库"
		if f.editing {
			label = "返回编辑"
		}
	}
	b(settingsID, 750, -36, 99, 31, label, p.surface, p.accent)
	b(minimizeID, 868, -36, 40, 31, "—", p.surface, p.ink)
	b(closeID, 912, -36, 40, 31, "✕", p.surface, p.ink)
}
func (f *front) matches() []int {
	var out []int
	terms := strings.Fields(strings.ToLower(f.query))
	for i, v := range f.lib.songs {
		if f.groups.current != "" && !f.member(f.groups.current, i) {
			continue
		}
		if f.instrument != "" && !hasInstrument(v.instrument, f.instrument) {
			continue
		}
		if len(terms) > 0 {
			hay := strings.ToLower(songTitle(v))
			ok := true
			for _, word := range terms {
				if !strings.Contains(hay, word) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		out = append(out, i)
	}
	return out
}
func (f *front) move(delta int) {
	list := f.matches()
	if len(list) == 0 {
		return
	}
	for j, v := range list {
		if v == f.selected {
			f.choose(list[max(0, min(len(list)-1, j+delta))])
			return
		}
	}
	f.choose(list[0])
}
func (f *front) resultPage(idx int) int {
	for j, i := range f.matches() {
		if i == idx {
			return j / rows
		}
	}
	return 0
}
func (f *front) searchChange() {
	var buf [257]uint16
	user32.NewProc("GetWindowTextW").Call(f.search, uintptr(unsafe.Pointer(&buf[0])), 257)
	f.query = syscall.UTF16ToString(buf[:])
	f.page = 0
	f.invalidate()
}
func (f *front) setupSearch(inst uintptr) {
	f.search, _, _ = user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(u("EDIT"))), 0, wsChild|wsVisible|0x80|wsTab, arg(px(694+shift)), arg(px(top+28)), arg(px(177)), arg(px(22)), f.h, searchID, inst, 0)
	name := u("Microsoft YaHei UI")
	font, _, _ := gdi32.NewProc("CreateFontW").Call(arg(-px(14)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(name)))
	sendMessage.Call(f.search, wmSetFont, font, 1)
	sendMessage.Call(f.search, 0xc5, 256, 0)
	f.searchColors()
}
func (f *front) searchColors() {
	if f.brush != 0 {
		gd("DeleteObject", f.brush)
	}
	f.brush = gd("CreateSolidBrush", rgb(skins[f.prefs.Theme].surface))
	win("InvalidateRect", f.search, 0, 1)
}
func (f *front) list(c canvas, p palette, region func(int, int, int, int, int) bool, b buttonFn) {
	matches := f.matches()
	c.text("曲谱库", 433, 16, 90, 42, 24, p.ink, 1, 0)
	c.text(fmt.Sprintf("%d 首", len(matches)), 517, 19, 87, 38, 13, p.dim, 0, 0)
	c.fill(621, 18, 305, 37, 10, p.surface)
	c.symbol(0xe721, 625, 18, 32, 37, 15, p.dim)
	region(searchFocus, 621, 18, 266, 37)
	c.text("曲名", 659, 18, 34, 37, 13, p.dim, 0, 0)
	if f.query == "" {
		c.text("Ctrl F", 871, 18, 44, 37, 12, p.dim, 0, 2)
		region(searchFocus, 887, 18, 39, 37)
	}
	if f.query != "" {
		b(clearID, 888, 20, 34, 32, "×", p.surface, p.ink)
	}
	c.text("喜欢", 436, 66, 42, 23, 12, p.dim, 0, 1)
	group := f.groups.current
	if group == "" {
		group = allSongs
	}
	b(groupID, 480, 60, 181, 29, group, p.surface, p.ink)
	filter := f.instrument
	if filter == "" {
		filter = "全部乐器"
	}
	b(instrumentID, 668, 60, 104, 29, filter, p.surface, p.ink)
	c.text("下一首", 875, 66, 50, 23, 12, p.dim, 0, 1)
	c.text("时长", 773, 66, 52, 23, 12, p.dim, 0, 2)
	c.text("分组", 833, 66, 40, 23, 12, p.dim, 0, 1)
	for j := 0; j < rows; j++ {
		k := f.page*rows + j
		if k >= len(matches) {
			break
		}
		i := matches[k]
		song := f.lib.songs[i]
		y := 93 + 42*j
		hot := region(row+i, 478, y, 353, 40)
		ink := p.ink
		if i == f.selected {
			c.fill(432, y, 496, 40, 8, p.selected)
			ink = p.accent
			c.fill(432, y+10, 3, 20, 1, ink)
		} else if hot {
			c.fill(432, y, 496, 40, 8, p.surface)
		}
		heart, color := rune(0xeb51), p.dim
		if region(likeBase+i, 436, y, 42, 40) {
			color = p.accent
			c.fill(439, y+4, 36, 32, 7, p.surface)
		}
		if f.member(liked, i) {
			heart = 0xeb52
			color = p.accent
		}
		c.symbol(heart, 436, y, 42, 40, 16, color)
		color = p.dim
		if region(assignBase+i, 832, y, 41, 40) {
			color = p.accent
			c.fill(835, y+4, 35, 32, 7, p.surface)
		}
		filled := false
		for key := range f.groups.entries {
			if key != liked && f.member(key, i) {
				color = p.accent
				filled = true
				break
			}
		}
		// A filled folder marks songs in at least one custom group.
		c.fill(844, y+13, 8, 4, 1, color)
		if filled {
			c.fill(844, y+15, 17, 12, 2, color)
		} else {
			c.fill(844, y+15, 17, 1, 0, color)
			c.fill(844, y+15, 1, 12, 0, color)
			c.fill(860, y+15, 1, 12, 0, color)
			c.fill(844, y+26, 17, 1, 0, color)
		}
		name := songTitle(song)
		width := 180
		for _, other := range f.lib.songs[:i] {
			if other.sum == song.sum && other.name == song.name {
				width = 142
				c.text("副本", 626, y, 46, 40, 12, p.dim, 0, 1)
				break
			}
		}
		c.text(name, 483, y, width, 40, 15, ink, boolFace(i == f.selected), 0)
		c.text(song.instrument, 671, y, 99, 40, 13, p.dim, 0, 0)
		c.text(fmtDur(song.duration), 771, y, 54, 40, 14, p.dim, 0, 2)
		label := "＋"
		bg := p.surface
		if pos := f.queuePos(i); pos >= 0 {
			label = fmt.Sprintf("%d ×", pos+1)
			bg = p.selected
		}
		b(queueBase+i, 877, y+5, 44, 30, label, bg, p.accent)
	}
	if len(matches) == 0 {
		label := "没有匹配的曲谱"
		if f.query == "" && f.instrument == "" && f.groups.current != "" {
			label = "分组为空，请回到全部分组添加曲谱"
		} else if f.query == "" && f.instrument == "" {
			label = "把 JSON 曲谱拖到这里"
		}
		c.text(label, 432, 175, 496, 60, 17, p.dim, 0, 1)
	}
	b(importSong, 433, 356, 119, 34, "导入 JSON", p.surface, p.accent)
	b(orderID, 561, 356, 106, 34, orders[f.prefs.Order], p.surface, p.ink)
	if len(f.queue) > 0 {
		b(clearQueueID, 675, 356, 73, 34, fmt.Sprintf("清空 %d", len(f.queue)), p.surface, p.accent)
	}
	if len(matches) > rows {
		b(previous, 753, 356, 34, 34, "‹", p.surface, p.ink)
		b(next, 892, 356, 34, 34, "›", p.surface, p.ink)
		c.text(fmt.Sprintf("%d / %d", f.page+1, (len(matches)+rows-1)/rows), 788, 356, 103, 34, 13, p.dim, 0, 1)
	}
}
func (f *front) bgPath() string { return filepath.Join(filepath.Dir(f.config), "background.img") }
func loadBackground(path string) (image.Image, error) {
	file, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer file.Close()
	data, e := io.ReadAll(io.LimitReader(file, 20<<20+1))
	if e != nil || len(data) > 20<<20 {
		return nil, fmt.Errorf("图片超过 20 MB")
	}
	cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 32000000 {
		return nil, fmt.Errorf("请选择 3200 万像素以内的 PNG 或 JPEG")
	}
	img, _, e := image.Decode(bytes.NewReader(data))
	return img, e
}
func (f *front) pickBackground() {
	var buf [32768]uint16
	filter := append(syscall.StringToUTF16("PNG / JPEG"), syscall.StringToUTF16("*.png;*.jpg;*.jpeg")...)
	filter = append(filter, 0)
	data := openName{Owner: f.h, Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)), Title: u("选择左侧背景图"), Flags: 0x81008}
	data.Size = uint32(unsafe.Sizeof(data))
	ok, _, _ := getFile.Call(uintptr(unsafe.Pointer(&data)))
	if ok == 0 {
		return
	}
	path := syscall.UTF16ToString(buf[:])
	img, e := loadBackground(path)
	if e != nil {
		f.tip = e.Error()
		return
	}
	tmp, e := os.CreateTemp(filepath.Dir(f.config), "photo-*.tmp")
	if e != nil {
		f.tip = "无法写入程序目录"
		return
	}
	defer os.Remove(tmp.Name())
	e = saveImage(tmp, img)
	cl := tmp.Close()
	if e != nil || cl != nil || os.Rename(tmp.Name(), f.bgPath()) != nil {
		f.tip = "保存背景失败"
		return
	}
	f.prefs.Background = true
	paintImage(img)
	f.persist()
	f.tip = "已更新背景"
}
