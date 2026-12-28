package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type cueClock struct {
	fakeOut
	frames int
}

func (o *cueClock) progress() (int, bool, error) { return o.frames, false, nil }
func (o *cueClock) setPaused(bool) error         { return nil }

func midSong(t *testing.T, speed int, paused bool) *cueClock {
	isolatedStudio(t, false)
	ui.score = Score{Length: 120 * time.Second, Events: []Event{{0, "Z", true}, {time.Second, "Z", false}, {64 * time.Second, "Q", true}, {66 * time.Second, "Q", false}}}
	ui.mode = "试听"
	clock := &cueClock{frames: frameAt(5*time.Second, speed)}
	ui.active = play(ui.score, clock, speed, time.Now())
	ui.active.offset = time.Minute
	if paused {
		ui.active.pausedAt = time.Now()
	}
	return clock
}
func TestPreviewCountdownPosition(t *testing.T) {
	for _, speed := range []int{75, 100, 125} {
		for _, paused := range []bool{true, false} {
			t.Run(fmt.Sprintf("speed%d_paused%t", speed, paused), func(t *testing.T) {
				clock := midSong(t, speed, paused)
				home.click(perform)
				if !clock.closed || !ui.armed || ui.active != nil || ui.cue != 65*time.Second {
					t.Fatal(ui.cue, ui.armed)
				}
				now := ui.deadline
				if !strings.Contains(ui.countdownText(now.Add(-time.Second)), "01:05") {
					t.Fatal(ui.last)
				}
				ui.armed = false
				out := &fakeOut{available: true}
				ui.launch(out, now)
				ui.active.step(now)
				if len(out.actions) != 1 || out.actions[0] != "Q:true" {
					t.Fatal(out.actions)
				}
			})
		}
	}
}
func TestPreviewCancelRetry(t *testing.T) {
	midSong(t, 100, false)
	home.click(perform)
	home.click(perform)
	if ui.armed || ui.cue != 65*time.Second {
		t.Fatalf("cancel lost start %v", ui.cue)
	}
	home.click(perform)
	if !ui.armed || !strings.Contains(ui.last, "01:05") {
		t.Fatal(ui.last)
	}
	home.click(stop)
	if ui.armed || ui.cue != 0 {
		t.Fatal("explicit stop")
	}
}
func TestPreviewEndDoesNotRestart(t *testing.T) {
	c := midSong(t, 100, false)
	c.frames = frameAt(60*time.Second, 100)
	home.click(perform)
	if ui.armed {
		t.Fatal("end of preview armed at", ui.cue)
	}
}
func TestPreviewCountdownLocalScore(t *testing.T) {
	path := os.Getenv("YYQ_CUE_SCORE")
	if path == "" {
		t.Skip()
	}
	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	_, s, err := newEditor(b)
	if err != nil {
		t.Fatal(err)
	}
	midSong(t, 100, false)
	ui.score = s
	ui.active.score = s
	if s.Length <= 65*time.Second {
		t.Fatal(s.Length)
	}
	home.click(perform)
	if !ui.armed || ui.cue != 65*time.Second {
		t.Fatal(ui.cue)
	}
	now := ui.deadline
	ui.armed = false
	out := &fakeOut{available: true}
	ui.launch(out, now)
	if ui.active.pos(now) != 65*time.Second {
		t.Fatal(ui.active.pos(now))
	}
	for _, ev := range ui.active.score.Events[ui.active.idx:] {
		if ev.At <= 65*time.Second {
			t.Fatal("past event")
		}
	}
	t.Log(s.Name, ui.active.idx, len(s.Events))
}

func TestPreviewCountdownDevice(t *testing.T) {
	if os.Getenv("YYQ_CHECK_DEVICE") != "1" {
		t.Skip()
	}
	isolatedStudio(t, true)
	ui.score = Score{Length: 120 * time.Second, Events: []Event{{0, "Z", true}, {time.Second, "Z", false}, {64 * time.Second, "Q", true}, {66 * time.Second, "Q", false}}}
	ui.speed = 100
	home.areas = []area{{seekID, 426, 443, 508, 22}, {perform, 558, 513, 144, 43}}
	if err := ui.openPreview(&home, nil, false); err != nil {
		t.Fatal(err)
	}
	point := func(x, y int) uintptr { return uintptr(px(shift+x)) | uintptr(px(top+y))<<16 }
	frontProc(0, 0x201, 0, point(480, yTrack))
	frontProc(0, 0x200, 0, point(680, yTrack))
	frontProc(0, 0x202, 0, point(680, yTrack))
	if ui.active == nil || ui.active.offset != time.Minute {
		t.Fatal("seek")
	}
	limit := time.Now().Add(10 * time.Second)
	for ui.active.pos(time.Now()) < 65*time.Second {
		if time.Now().After(limit) {
			t.Fatal("silent device timeout")
		}
		time.Sleep(5 * time.Millisecond)
	}
	before := ui.active.pos(time.Now())
	frontProc(0, 0x201, 0, point(620, 535))
	frontProc(0, 0x202, 0, point(620, 535))
	if !ui.armed || ui.active != nil || ui.cue < before || ui.cue-before > 200*time.Millisecond || !strings.Contains(hud.text(&ui, nil), "01:05") {
		t.Fatal(before, ui.cue, ui.last)
	}
	t.Log(before, ui.cue, ui.last)
	at := ui.cue
	ui.cancelStart("未切回原神")
	if ui.armed || ui.cue != at {
		t.Fatal("retry")
	}
	home.click(perform)
	if !ui.armed || ui.cue != at {
		t.Fatal("retry changed position")
	}
}
