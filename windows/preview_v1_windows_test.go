package main

import (
	"crypto/sha256"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func silentBank(t *testing.T, root string, tone timbre) string {
	t.Helper()
	dir := filepath.Join(root, "preview-banks")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	b := []byte("YYQPCM01")
	b = binary.LittleEndian.AppendUint32(b, sampleRate)
	b = binary.LittleEndian.AppendUint32(b, uint32(7*tone.rows))
	b = append(b, tone.id+"\x00"...)
	for i := 0; i < 7*tone.rows; i++ {
		b = binary.LittleEndian.AppendUint32(b, sampleRate/10)
		b = append(b, make([]byte, sampleRate/5)...)
	}
	hash := sha256.Sum256(b)
	path := filepath.Join(dir, tone.id+".yyqpcm")
	if err := os.WriteFile(path, append(b, hash[:]...), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCatalogFallbackAndRepair(t *testing.T) {
	root := t.TempDir()
	f := front{config: filepath.Join(root, "preferences.json")}
	f.scanBanks()
	if f.automaticTone("镜花之琴").id != "midi" || !strings.Contains(f.toneOptions()[2], "缺失") {
		t.Fatal("missing")
	}
	silentBank(t, root, timbres[1])
	file := silentBank(t, root, timbres[2])
	f.scanBanks()
	if f.automaticTone("晚风圆号、镜花之琴").id != "Zither" {
		t.Fatal("multi")
	}
	bank := f.audio.banks["Zither"].bank
	f.scanBanks()
	if bank != f.audio.banks["Zither"].bank {
		t.Fatal("uncached")
	}
	if err := os.WriteFile(file, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	f.scanBanks()
	if f.automaticTone("镜花之琴").id != "Lyre" || !strings.Contains(f.toneOptions()[2], "不可用") {
		t.Fatal("bad fallback")
	}
	f.prefs.PreviewTone = "Zither"
	if _, e := f.bankFor(f.tone()); e == nil {
		t.Fatal("explicit tone must report failure")
	}
	silentBank(t, root, timbres[2])
	f.scanBanks()
	if f.automaticTone("镜花之琴").id != "Zither" {
		t.Fatal("repair")
	}
}

func TestPreviewDragMode(t *testing.T) {
	var s previewState
	s.captureSeek(nil)
	if s.resume || s.paused {
		t.Fatal("idle")
	}
	s.captureSeek(&Player{})
	if !s.resume || s.paused {
		t.Fatal("playing")
	}
	s.captureSeek(&Player{pausedAt: time.Now()})
	if !s.resume || !s.paused {
		t.Fatal("pause")
	}
}

func TestPreviewLocalPlans(t *testing.T) {
	root := os.Getenv("YYQ_CHECK_BANKS")
	if root == "" {
		t.Skip()
	}
	f := front{config: filepath.Join(root, "preferences.json")}
	f.scanBanks()
	files, err := filepath.Glob(filepath.Join(root, "scores", "*.json*"))
	if err != nil || len(files) == 0 {
		t.Fatal("missing scores")
	}
	n := 0
	for _, path := range files {
		data, e := readScoreFile(path)
		if e != nil {
			t.Fatal(e)
		}
		_, s, e := newEditor(data)
		if e != nil {
			t.Fatal(path, e)
		}
		for _, speed := range []int{75, 100, 125} {
			s1 := spaceRepeats(s, speed)
			for _, tone := range timbres[1:10] {
				bank := f.audio.banks[tone.id].bank
				if bank == nil {
					t.Fatal(tone.id)
				}
				plan := planSamples(s1, speed, bank, true)
				if len(plan.voices) == 0 || plan.end < frameAt(s1.Length, speed) {
					t.Fatal(path, tone.id)
				}
				n++
			}
		}
	}
	t.Log(len(files), "scores", n, "plans")
}

// Exercise WinMM with silent data only. Requires a real default audio endpoint.
func TestPreviewDeviceTransitions(t *testing.T) {
	if os.Getenv("YYQ_CHECK_DEVICE") != "1" {
		t.Skip()
	}
	root := t.TempDir()
	for _, tone := range timbres[1:10] {
		silentBank(t, root, tone)
	}
	f := front{config: filepath.Join(root, "preferences.json")}
	f.scanBanks()
	a := app{score: Score{Length: 4 * time.Second, Events: []Event{{0, "Q", true}, {time.Second, "Q", false}}}, speed: 100, cue: time.Second}
	defer func() {
		if a.active != nil {
			a.active.stop()
		}
	}()
	if e := a.openPreview(&f, nil, true); e != nil {
		t.Fatal(e)
	}
	for _, tone := range timbres[1:10] {
		f.prefs.PreviewTone = tone.id
		if e := a.beginPreview(&f, a.active); e != nil {
			t.Fatal(e)
		}
		if a.active.pausedAt.IsZero() || a.active.pos(time.Now()) != time.Second {
			t.Fatal(tone.id)
		}
	}
	if err := a.retime(&f, 125); err != nil {
		t.Fatal(err)
	}
	if a.active.speed != 125 || a.active.pos(time.Now()) != time.Second || a.active.pausedAt.IsZero() {
		t.Fatal("speed")
	}
	if e := a.active.pause(time.Now()); e != nil {
		t.Fatal(e)
	}
	time.Sleep(240 * time.Millisecond)
	at := a.active.pos(time.Now())
	if at <= time.Second {
		t.Fatal("clock")
	}
	f.prefs.PreviewTone = "Lyre"
	if err := a.retime(&f, 75); err != nil {
		t.Fatal(err)
	}
	if !a.active.pausedAt.IsZero() || a.active.offset < at {
		t.Fatal("position reset")
	}
	prev := a.active
	if err := os.Remove(filepath.Join(root, "preview-banks", "Lyre.yyqpcm")); err != nil {
		t.Fatal(err)
	}
	if err := a.retime(&f, 100); err == nil || a.speed != 75 || a.active != prev || !prev.out.Ready() {
		t.Fatal("lost original")
	}
	t.Log("nine paused switches, live retime, failed change preserved")
}

func TestPreviewSeekDevice(t *testing.T) {
	if os.Getenv("YYQ_CHECK_DEVICE") != "1" {
		t.Skip()
	}
	old, oldUI := home, ui
	defer func() { ui.halt("end"); home, ui = old, oldUI }()
	root := t.TempDir()
	silentBank(t, root, timbres[1])
	home = front{config: filepath.Join(root, "prefs.json"), areas: []area{{seekID, 426, 443, 508, 22}}}
	ui = app{score: Score{Length: 4 * time.Second, Events: []Event{{0, "Q", true}, {3 * time.Second, "Q", false}}}, speed: 100}
	where := uintptr(px(shift+680)) | uintptr(px(top+yTrack))<<16
	drag := func() {
		frontProc(0, 0x201, 0, where)
		frontProc(0, 0x202, 0, where)
	}
	drag()
	if ui.active != nil || ui.cue != 2*time.Second {
		t.Fatal("idle")
	}
	for _, paused := range []bool{true, false} {
		if e := ui.openPreview(&home, nil, paused); e != nil {
			t.Fatal(e)
		}
		drag()
		if ui.active == nil || ui.active.offset != 2*time.Second || ui.active.pausedAt.IsZero() == paused {
			t.Fatal("wrong state", paused)
		}
		ui.halt("end")
	}
	ui.armed = true
	drag()
	if ui.armed || ui.active != nil || ui.cue != 2*time.Second {
		t.Fatal("countdown")
	}
}
