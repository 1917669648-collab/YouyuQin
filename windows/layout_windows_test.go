//go:build windows && amd64

package main

import "unsafe"

// Verify that x64 Go declarations match the Win32 ABIs used by LazyProc.
var (
	_ [40]byte  = [unsafe.Sizeof(kinput{})]byte{}
	_ [40]byte  = [unsafe.Offsetof(kinput{}.Tail) + 8]byte{}
	_ [8]byte   = [unsafe.Offsetof(kinput{}.VK)]byte{}
	_ [24]byte  = [unsafe.Offsetof(kinput{}.Extra)]byte{}
	_ [80]byte  = [unsafe.Sizeof(wndClass{})]byte{}
	_ [48]byte  = [unsafe.Sizeof(msg{})]byte{}
	_ [152]byte = [unsafe.Sizeof(openName{})]byte{}
)
