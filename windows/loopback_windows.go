package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Process-loopback only. Never fall back to a microphone or desktop mix.
var (
	processActivation = syscall.NewLazyDLL("mmdevapi.dll").NewProc("ActivateAudioInterfaceAsync")
	loopOLE           = syscall.NewLazyDLL("ole32.dll")
	audioIID          = syscall.GUID{Data1: 0x1cb9ad4c, Data2: 0xdbfa, Data3: 0x4c32, Data4: [8]byte{0xb1, 0x78, 0xc2, 0xf5, 0x68, 0xa7, 3, 0xb2}}
	captureIID        = syscall.GUID{Data1: 0xc8adbd64, Data2: 0xe71e, Data3: 0x48a0, Data4: [8]byte{0xa4, 0xde, 0x18, 0x5c, 0x39, 0x5c, 0xd3, 0x17}}
	pendingTaps       sync.Map
	tapVT             = [4]uintptr{syscall.NewCallback(tapQuery), syscall.NewCallback(tapAdd), syscall.NewCallback(tapDrop), syscall.NewCallback(tapReady)}
)

type tapHandler struct {
	vt    *[4]uintptr
	refs  atomic.Int32
	ready chan struct{}
}

func tapQuery(h *tapHandler, id *syscall.GUID, out *unsafe.Pointer) uintptr {
	*out = nil
	switch *id {
	case syscall.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}},
		syscall.GUID{Data1: 0x94ea2b94, Data2: 0xe9cc, Data3: 0x49e0, Data4: [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}},
		syscall.GUID{Data1: 0x41d949ab, Data2: 0x9862, Data3: 0x444a, Data4: [8]byte{0x80, 0xf6, 0xc2, 0x61, 0x33, 0x4d, 0xa5, 0xeb}}:
		tapAdd(h)
		*out = unsafe.Pointer(h)
		return 0
	}
	return 0x80004002
}
func tapAdd(h *tapHandler) uintptr { return uintptr(h.refs.Add(1)) }
func tapDrop(h *tapHandler) uintptr {
	n := h.refs.Add(-1)
	if n == 0 {
		pendingTaps.Delete(h)
	}
	return uintptr(n)
}
func tapReady(h *tapHandler, op unsafe.Pointer) uintptr { close(h.ready); return 0 }

//go:uintptrescapes
func tapCall(obj unsafe.Pointer, method int, args ...uintptr) error {
	table := *(**[15]uintptr)(obj)
	hr, _, _ := syscall.SyscallN(table[method], append([]uintptr{uintptr(obj)}, args...)...)
	return tapHR(hr)
}
func tapHR(hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("进程音频不可用 (0x%08X)", uint32(hr))
	}
	return nil
}

func openTap(ctx context.Context, pid uint32) (unsafe.Pointer, error) {
	if processActivation.Find() != nil {
		return nil, errors.New("当前 Windows 不支持进程音频")
	}
	h := &tapHandler{vt: &tapVT, ready: make(chan struct{})}
	pendingTaps.Store(h, true)
	tapAdd(h)
	defer tapDrop(h)
	// PROPVARIANT VT_BLOB containing AUDIOCLIENT_ACTIVATION_PARAMS, include process tree.
	params := &[3]uint32{1, pid, 0}
	variant := struct {
		kind, size uint64
		data       *[3]uint32
	}{65, 12, params}
	var op, client unsafe.Pointer
	hr, _, _ := processActivation.Call(uintptr(unsafe.Pointer(u("VAD\\Process_Loopback"))), uintptr(unsafe.Pointer(&audioIID)), uintptr(unsafe.Pointer(&variant)), uintptr(unsafe.Pointer(h)), uintptr(unsafe.Pointer(&op)))
	if e := tapHR(hr); e != nil {
		return nil, e
	}
	defer tapCall(op, 2)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(3 * time.Second):
		return nil, errors.New("音频启动超时")
	case <-h.ready:
	}
	var status uint32
	if e := tapCall(op, 3, uintptr(unsafe.Pointer(&status)), uintptr(unsafe.Pointer(&client))); e != nil {
		return nil, e
	}
	return client, tapHR(uintptr(status))
}

func listenProcess(ctx context.Context, pid uint32, frames int) ([]int16, time.Time, error) {
	return listenStream(ctx, pid, frames, nil)
}
func listenStream(ctx context.Context, pid uint32, frames int, started chan time.Time) ([]int16, time.Time, error) {
	if ctx.Err() != nil {
		return nil, time.Time{}, ctx.Err()
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var end time.Time
	hr, _, _ := loopOLE.NewProc("CoInitializeEx").Call(0, 0)
	if e := tapHR(hr); e != nil {
		return nil, end, e
	}
	defer loopOLE.NewProc("CoUninitialize").Call()
	client, e := openTap(ctx, pid)
	if e != nil {
		return nil, end, e
	}
	defer tapCall(client, 2)
	format := [9]uint16{1, 2, sampleRate, 0, 4 * sampleRate % 65536, 4 * sampleRate / 65536, 4, 16, 0}
	if e = tapCall(client, 3, 0, 0x80020000, 2000000, 0, uintptr(unsafe.Pointer(&format)), 0); e != nil {
		return nil, end, e
	}
	var capClient unsafe.Pointer
	if e = tapCall(client, 14, uintptr(unsafe.Pointer(&captureIID)), uintptr(unsafe.Pointer(&capClient))); e != nil {
		return nil, end, e
	}
	defer tapCall(capClient, 2)
	if e = tapCall(client, 10); e != nil {
		return nil, end, e
	}
	defer tapCall(client, 11)
	pcm := make([]int16, 0, frames)
	until := time.Now().Add(time.Duration(frames)*time.Second/sampleRate + 2*time.Second)
	soundDeadline := time.Now().Add(4 * time.Second)
	for len(pcm) < frames {
		if started != nil && time.Now().After(soundDeadline) {
			return nil, end, errors.New("未收到游戏声音，请检查游戏音量")
		}
		if ctx.Err() != nil {
			return nil, end, ctx.Err()
		}
		if time.Now().After(until) {
			return nil, end, errors.New("没有收到足够的游戏音频")
		}
		var data *int16
		var n, flags uint32
		if e = tapCall(capClient, 3, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&flags)), 0, 0); e != nil {
			return nil, end, e
		}
		if n == 0 {
			time.Sleep(4 * time.Millisecond)
			continue
		}
		if started != nil {
			audible := false
			if flags&2 == 0 && data != nil {
				for _, v := range unsafe.Slice(data, int(n)*2) {
					if v > 12 || v < -12 {
						audible = true
						break
					}
				}
			}
			if !audible {
				if e = tapCall(capClient, 4, uintptr(n)); e != nil {
					return nil, end, e
				}
				continue
			}
			now := time.Now()
			started <- now
			started = nil
			until = now.Add(time.Duration(frames)*time.Second/sampleRate + 2*time.Second)
		}
		take := min(int(n), frames-len(pcm))
		now := time.Now()
		if len(pcm) > 0 && (flags&1 != 0 || now.Sub(end) > 90*time.Millisecond) {
			tapCall(capClient, 4, uintptr(n))
			return nil, end, errors.New("游戏音频中断，请重试")
		}
		end = now.Add(-time.Duration(int(n)-take) * time.Second / sampleRate)
		if flags&2 != 0 || data == nil {
			pcm = pcm[:len(pcm)+take]
		} else {
			raw := unsafe.Slice(data, take*2)
			for j := 0; j < len(raw); j += 2 {
				pcm = append(pcm, int16((int(raw[j])+int(raw[j+1]))/2))
			}
		}
		if e = tapCall(capClient, 4, uintptr(n)); e != nil {
			return nil, end, e
		}
	}
	return pcm, end, nil
}
