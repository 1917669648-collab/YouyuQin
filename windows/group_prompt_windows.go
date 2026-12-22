package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// A standard modal dialog supplies native IME, focus, Enter and Escape handling.
func groupDialog(title string) []uint16 {
	var b []uint16
	dword := func(v uint32) { b = append(b, uint16(v), uint16(v>>16)) }
	text := func(s string) { w, _ := syscall.UTF16FromString(s); b = append(b, w...) }
	dword(0x80c808c0) // popup, caption, system menu, center, modal frame, font
	dword(0)
	b = append(b, 3, 0, 0, 208, 66, 0, 0)
	text(title)
	b = append(b, 10)
	text("Microsoft YaHei UI")
	add := func(style uint32, x, y, w, h, id, kind uint16, label string) {
		if len(b)%2 != 0 {
			b = append(b, 0)
		}
		dword(style | 0x50010000)
		dword(0)
		b = append(b, x, y, w, h, id, 0xffff, kind)
		text(label)
		b = append(b, 0)
	}
	add(0x00800080, 10, 10, 188, 17, 101, 0x81, "")
	add(1, 90, 37, 52, 19, 1, 0x80, "确定")
	add(0, 146, 37, 52, 19, 2, 0x80, "取消")
	return b
}

var groupInput struct{ value string }
var groupDialogProc = syscall.NewCallback(func(h, msg, w, l uintptr) uintptr {
	switch msg {
	case 0x110:
		e := win("GetDlgItem", h, 101)
		sendMessage.Call(e, 0xc5, 48, 0)
		put(e, groupInput.value)
		sendMessage.Call(e, 0xb1, 0, ^uintptr(0))
		return 1
	case 0x111:
		switch w & 65535 {
		case 1:
			var b [50]uint16
			user32.NewProc("GetDlgItemTextW").Call(h, 101, uintptr(unsafe.Pointer(&b[0])), 50)
			groupInput.value = syscall.UTF16ToString(b[:])
			win("EndDialog", h, 1)
			return 1
		case 2:
			win("EndDialog", h, 0)
			return 1
		}
	case 0x10:
		win("EndDialog", h, 0)
		return 1
	}
	return 0
})

func groupPrompt(owner uintptr, title, initial string) (string, bool) {
	groupInput.value = initial
	b := groupDialog(title)
	r, _, _ := user32.NewProc("DialogBoxIndirectParamW").Call(0, uintptr(unsafe.Pointer(&b[0])), owner, groupDialogProc, 0)
	runtime.KeepAlive(b)
	return groupInput.value, r == 1
}
