package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	if len(os.Args) != 2 {
		panic("usage: iconpack YouyuQin.exe")
	}
	embed(os.Args[1])
}
func embed(path string) {
	if filepath.Base(path) != "YouyuQin.exe" {
		panic("expected YouyuQin.exe")
	}
	dll := syscall.NewLazyDLL("kernel32.dll")
	ico, e := os.ReadFile("appicons/qizhi.ico")
	check(e)
	p, e := syscall.UTF16PtrFromString(path)
	check(e)
	h, _, e := dll.NewProc("BeginUpdateResourceW").Call(uintptr(unsafe.Pointer(p)), 0)
	if h == 0 {
		panic(e)
	}
	update := func(kind, id int, data []byte) {
		r, _, e := dll.NewProc("UpdateResourceW").Call(h, uintptr(kind), uintptr(id), 0, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
		if r == 0 {
			panic(e)
		}
	}
	group := append([]byte{}, ico[:6]...)
	for i := 0; i < int(ico[4]); i++ {
		entry := ico[6+16*i:]
		size := binary.LittleEndian.Uint32(entry[8:])
		start := binary.LittleEndian.Uint32(entry[12:])
		update(3, i+1, ico[start:start+size])
		group = append(group, entry[:12]...)
		group = append(group, byte(i+1), 0)
	}
	update(14, 1, group)
	r, _, e := dll.NewProc("EndUpdateResourceW").Call(h, 0)
	if r == 0 {
		panic(e)
	}
}
