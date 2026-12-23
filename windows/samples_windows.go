//go:build windows && amd64

package main

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

var (
	waveOpen      = winmm.NewProc("waveOutOpen")
	wavePrepare   = winmm.NewProc("waveOutPrepareHeader")
	waveWrite     = winmm.NewProc("waveOutWrite")
	wavePause     = winmm.NewProc("waveOutPause")
	waveRestart   = winmm.NewProc("waveOutRestart")
	waveReset     = winmm.NewProc("waveOutReset")
	waveUnprepare = winmm.NewProc("waveOutUnprepareHeader")
	waveClose     = winmm.NewProc("waveOutClose")
)

// Retain pins only if a broken driver refuses to release a prepared buffer.
var failedAudioBuffers []*sampleOut

const chunkFrames = 512

type waveHeader struct {
	data             uintptr
	length, recorded uint32
	user             uintptr
	flags, loops     uint32
	next, reserved   uintptr
}

const hdrSize = unsafe.Sizeof(waveHeader{})

var _ [48]byte = [hdrSize]byte{}

type audioBlock struct {
	h   waveHeader
	pcm [chunkFrames]int16
}
type audioRing [6]audioBlock

// The driver retains WAVEHDR addresses until unprepare. Pin the pointer-free ring,
// and keep all device mutations serialized with the buffer producer.
type sampleOut struct {
	tone                           timbre
	mu                             sync.Mutex
	handle                         uintptr
	pin                            runtime.Pinner
	ring                           *audioRing
	prepared, head, queued, played int
	renderer                       *renderer
	quit, exited                   chan struct{}
	paused, done                   bool
	err                            error
}

func openSamples(r *renderer, paused bool) (*sampleOut, error) {
	o := &sampleOut{renderer: r, paused: paused, quit: make(chan struct{}), exited: make(chan struct{})}
	// WAVE_FORMAT_PCM, mono, 44100 Hz, 16 bit.
	format := [9]uint16{1, 1, sampleRate, 0, 2 * sampleRate % 65536, 2 * sampleRate / 65536, 2, 16, 0}
	rc, _, _ := waveOpen.Call(uintptr(unsafe.Pointer(&o.handle)), 0xffffffff, uintptr(unsafe.Pointer(&format)), 0, 0, 0)
	if rc != 0 {
		return nil, fmt.Errorf("无法打开音频输出设备（%d），请检查 Windows 声音设置", rc)
	}
	o.ring = new(audioRing)
	o.pin.Pin(o.ring)
	if paused {
		if rc, _, _ = wavePause.Call(o.handle); rc != 0 {
			o.dispose()
			return nil, errors.New("无法暂停试听设备")
		}
	}
	for i := range o.ring {
		b := &o.ring[i]
		b.h.data = uintptr(unsafe.Pointer(&b.pcm[0]))
		b.h.length = 2 * chunkFrames
		if rc, _, _ = wavePrepare.Call(o.handle, uintptr(unsafe.Pointer(&b.h)), hdrSize); rc != 0 {
			o.dispose()
			return nil, fmt.Errorf("无法准备音频缓冲区（%d）", rc)
		}
		o.prepared++
	}
	o.feed()
	if o.err != nil {
		o.dispose()
		return nil, o.err
	}
	go o.run()
	return o, nil
}
func (o *sampleOut) feed() {
	for o.queued > 0 {
		b := &o.ring[o.head]
		if atomic.LoadUint32(&b.h.flags)&1 == 0 {
			break
		} // WHDR_DONE
		o.played += int(b.h.length / 2)
		o.head = (o.head + 1) % len(o.ring)
		o.queued--
	}
	for o.queued < len(o.ring) {
		b := &o.ring[(o.head+o.queued)%len(o.ring)]
		n := o.renderer.render(b.pcm[:])
		if n == 0 {
			break
		}
		b.h.length = uint32(n * 2)
		if rc, _, _ := waveWrite.Call(o.handle, uintptr(unsafe.Pointer(&b.h)), hdrSize); rc != 0 {
			o.err = fmt.Errorf("试听设备写入失败（%d）", rc)
			return
		}
		o.queued++
	}
	o.done = o.queued == 0
}
func (o *sampleOut) run() {
	defer close(o.exited)
	timer := time.NewTicker(4 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case <-o.quit:
			return
		case <-timer.C:
			o.mu.Lock()
			if !o.paused {
				o.feed()
			}
			stop := o.err != nil || o.done
			o.mu.Unlock()
			if stop {
				return
			}
		}
	}
}
func (o *sampleOut) progress() (int, bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.played, o.done, o.err
}
func (o *sampleOut) setPaused(pause bool) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	fn := waveRestart
	if pause {
		fn = wavePause
	}
	if rc, _, _ := fn.Call(o.handle); rc != 0 {
		return fmt.Errorf("切换试听状态失败（%d）", rc)
	}
	o.paused = pause
	return nil
}
func (o *sampleOut) Ready() bool { return o.handle != 0 }
func (o *sampleOut) Apply(string, bool) error {
	return errors.New("采样试听仅使用音频时间线")
}
func (o *sampleOut) Close() {
	if o.handle == 0 {
		return
	}
	close(o.quit)
	<-o.exited
	o.dispose()
}
func (o *sampleOut) dispose() {
	waveReset.Call(o.handle)
	safe := true
	for i := 0; i < o.prepared; i++ {
		if rc, _, _ := waveUnprepare.Call(o.handle, uintptr(unsafe.Pointer(&o.ring[i].h)), hdrSize); rc != 0 {
			safe = false
		}
	}
	waveClose.Call(o.handle)
	o.handle = 0
	// Never free a buffer still owned by a failing driver.
	if safe {
		o.pin.Unpin()
	} else {
		failedAudioBuffers = append(failedAudioBuffers, o)
	}
	o.ring = nil
}
