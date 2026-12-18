package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"runtime"
	"syscall"
	"unsafe"
)

//go:embed xiao.png
var artwork []byte

type palette struct{ paper, ink, dim, line, surface, selected, accent, on, hud, glow int }

var skins = []palette{
	{0xf4fbf9, 0x143c41, 0x4f6e70, 0xcde4df, 0xe2f2ef, 0xc6efe5, 0x08776e, 0xffffff, 0x133f49, 0xa4ffdd},
	{0xf8f4e9, 0x213a39, 0x586f6b, 0xdad9cb, 0xede9dc, 0xd2e6da, 0x176a5e, 0xffffff, 0x382924, 0xffdf9e},
	{0xfffaf4, 0x352d50, 0x625876, 0xd6cde0, 0xebe6f5, 0xdcd5fa, 0x5943a0, 0xfffaff, 0x27203f, 0xffdc98},
}

const portraitWidth = 500
const shift = portraitWidth - 400
const clientWidth = 960 + shift

var scale = 1.0

func px(n int) int {
	if n < 0 {
		return -px(-n)
	}
	return int(float64(n)*scale + 0.5)
}
func arg(i int) uintptr { return uintptr(i) }
func rgb(c int) uintptr { return uintptr((c&255)<<16 | c&0xff00 | (c>>16)&255) }

type rect struct{ l, t, r, b int32 }

func box(x, y, w, h int) rect {
	return rect{int32(px(x)), int32(px(y)), int32(px(x + w)), int32(px(y + h))}
}
func win(s string, v ...uintptr) uintptr { r, _, _ := user32.NewProc(s).Call(v...); return r }
func gd(s string, v ...uintptr) uintptr  { r, _, _ := gdi32.NewProc(s).Call(v...); return r }

type canvas uintptr

var fonts = map[[3]int]uintptr{}

func (c canvas) text(s string, x, y, w, h, size, color, face, align int) {
	if s == "" {
		return
	}
	key := [3]int{size, face, px(size)}
	f := fonts[key]
	if f == 0 {
		family := []string{"Microsoft YaHei UI", "Microsoft YaHei UI", "KaiTi", "Segoe MDL2 Assets", "Georgia", "Segoe UI Semibold"}[face]
		weight := 400
		if face == 1 {
			weight = 650
		}
		name := u(family)
		f = gd("CreateFontW", arg(-px(size)), 0, 0, 0, arg(weight), 0, 0, 0, 1, 0, 0, 5, 0, pptr(unsafe.Pointer(name)))
		runtime.KeepAlive(name)
		fonts[key] = f
	}
	dc := uintptr(c)
	old := gd("SelectObject", dc, f)
	gd("SetBkMode", dc, 1)
	gd("SetTextColor", dc, rgb(color))
	r := box(x, y, w, h)
	p := u(s)
	user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), arg(0x8824|align))
	gd("SelectObject", dc, old)
}
func (c canvas) fill(x, y, w, h, radius, color int) {
	dc := uintptr(c)
	b := gd("CreateSolidBrush", rgb(color))
	old := gd("SelectObject", dc, b)
	pen := gd("SelectObject", dc, gd("GetStockObject", 8))
	gd("RoundRect", dc, arg(px(x)), arg(px(y)), arg(px(x+w)+1), arg(px(y+h)+1), arg(px(radius*2)), arg(px(radius*2)))
	gd("SelectObject", dc, old)
	gd("SelectObject", dc, pen)
	gd("DeleteObject", b)
}

type info struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Rest          [6]uint32
}
type surface struct {
	dc          canvas
	bitmap, old uintptr
	data        []uint32
	w, h        int
}

func bitmap(w, h int) surface {
	header := info{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, Bits: 32}
	var ptr *uint32
	dc := gd("CreateCompatibleDC", 0)
	b, _, _ := gdi32.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&ptr)), 0, 0)
	return surface{canvas(dc), b, gd("SelectObject", dc, b), unsafe.Slice(ptr, w*h), w, h}
}
func (s surface) close() {
	gd("SelectObject", uintptr(s.dc), s.old)
	gd("DeleteObject", s.bitmap)
	gd("DeleteDC", uintptr(s.dc))
}

var painting surface

func prepareArt() {
	if home.prefs.qizhiArt() {
		if painting.bitmap != 0 {
			painting.close()
		}
		painting = qizhiScene()
		return
	}
	src, e := png.Decode(bytes.NewReader(artwork))
	if e != nil {
		return
	}
	paintImage(src)
}
func paintImage(src image.Image) {
	if painting.bitmap != 0 {
		painting.close()
	}
	w, h := px(portraitWidth), px(600)
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	cw, ch := max(1, min(sw, sh*portraitWidth/600)), max(1, min(sh, sw*600/portraitWidth))
	ox, oy := (sw-cw)/2, (sh-ch)/2
	if !home.prefs.Background {
		oy = 0
		ox = sw - cw
	}
	painting = bitmap(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, b uint32
			for _, dy := range []int{1, 3} {
				for _, dx := range []int{1, 3} {
					a, d, f, _ := src.At(ox+(4*x+dx)*cw/(4*w), oy+(4*y+dy)*ch/(4*h)).RGBA()
					r += a
					g += d
					b += f
				}
			}
			if y > h*4/5 {
				shade := uint32(100 - (y-h*4/5)*318/h)
				if !home.prefs.Background {
					shade += (100 - shade) * uint32(min(w, 2*x)) / uint32(w)
				}
				r = r * shade / 100
				g = g * shade / 100
				b = b * shade / 100
			}
			painting.data[y*w+x] = (r>>10)<<16 | (g>>10)<<8 | (b >> 10)
		}
	}
}
func initScale() {
	user32.NewProc("SetProcessDPIAware").Call()
	dc := win("GetDC", 0)
	scale = float64(gd("GetDeviceCaps", dc, 88)) / 96
	win("ReleaseDC", 0, dc)
	scale = min(scale, float64(win("GetSystemMetrics", 0))/(clientWidth+38), float64(win("GetSystemMetrics", 1))/755)
}

// Keyboard and mouse events are handled by the visible library window only.
func register(name string, fn any, inst uintptr) {
	class := u(name)
	wc := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), Proc: syscall.NewCallback(fn), Instance: inst, Cursor: win("LoadCursorW", 0, 32512), ClassName: class}
	user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(class)
}
