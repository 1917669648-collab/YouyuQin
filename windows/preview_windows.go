package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	toneID = 57
	foldID = 58
)

type previewState struct {
	banks          map[string]bankEntry
	lastErr        string
	resume, paused bool
}
type bankEntry struct {
	info os.FileInfo
	bank *soundBank
	err  error
}

// Inspect only on startup, opening the menu, and starting a preview.
// Retain decoded samples while their file identity, size and timestamp match.
func (f *front) inspect(t timbre) bankEntry {
	if f.audio.banks == nil {
		f.audio.banks = make(map[string]bankEntry)
	}
	root := filepath.Dir(f.config)
	info, err := os.Stat(filepath.Join(root, "preview-banks", t.id+".yyqpcm"))
	entry := f.audio.banks[t.id]
	if err == nil && entry.bank != nil && entry.info != nil && os.SameFile(info, entry.info) && info.Size() == entry.info.Size() && info.ModTime() == entry.info.ModTime() {
		return entry
	}
	bank, e := readBank(root, t)
	entry = bankEntry{info, bank, e}
	f.audio.banks[t.id] = entry
	return entry
}
func (f *front) scanBanks() {
	for _, t := range timbres {
		if t.rows > 0 {
			f.inspect(t)
		}
	}
}
func (f *front) hasBank(t timbre) bool { return f.audio.banks[t.id].bank != nil }
func (f *front) automaticTone(instrument string) timbre {
	return resolveTimbre("", instrument, f.hasBank)
}
func (f *front) tone() timbre {
	return resolveTimbre(f.prefs.PreviewTone, ui.score.Instrument, f.hasBank)
}
func (f *front) toneOptions() []string {
	labels := make([]string, len(timbres))
	for i, t := range timbres {
		if i == 0 {
			labels[i] = "跟随曲谱  ·  " + f.automaticTone(ui.score.Instrument).name
			continue
		}
		labels[i] = t.name
		if t.rows == 0 {
			continue
		}
		e := f.audio.banks[t.id]
		switch {
		case e.info == nil:
			labels[i] += "  ·  缺失"
		case e.bank == nil:
			labels[i] += "  ·  不可用"
		case t.rows == 2:
			labels[i] += "  ·  14 键"
		case t.releaseMS > 0:
			labels[i] += "  ·  21 键延音"
		default:
			labels[i] += "  ·  21 键"
		}
	}
	return labels
}
func (f *front) toneLabel() string {
	prefix := "音色 · "
	if f.prefs.PreviewTone == "" {
		prefix = "自动 · "
	}
	if ui.active != nil && ui.mode == "试听" {
		switch out := ui.active.out.(type) {
		case *sampleOut:
			return prefix + out.tone.name
		case *synthOut:
			return prefix + "系统 MIDI"
		}
	}
	return prefix + f.tone().name
}

func (f *front) bankFor(t timbre) (*soundBank, error) {
	if t.rows == 0 {
		return nil, nil
	}
	e := f.inspect(t)
	return e.bank, e.err
}

// Prepare the new renderer first. If the pack or device is unavailable,
// keep the current score, playback and position intact.
func (a *app) beginPreview(f *front, old *Player) error {
	return a.openPreview(f, old, old != nil && !old.pausedAt.IsZero())
}
func (a *app) openPreview(f *front, old *Player, paused bool) error {
	if timbreIndex(f.prefs.PreviewTone) == 0 {
		f.scanBanks()
	}
	t := f.tone()
	bank, err := f.bankFor(t)
	if err != nil {
		return err
	}
	s := spaceRepeats(a.score, a.speed)
	var mix *mixPlan
	var out output
	var midi *synthOut
	if old != nil {
		midi, _ = old.out.(*synthOut)
	}
	if bank != nil {
		mix = planSamples(s, a.speed, bank, f.prefs.FoldPreview)
		if len(mix.voices) == 0 {
			return errors.New("该谱没有可用键，请开启八度折叠或更换音色")
		}
	} else if midi != nil {
		out = old.out
	} else {
		syn, e := newSynth()
		if e != nil {
			return e
		}
		out = syn
	}
	// Freeze the old clock before reading the handoff point. Never run two
	// renderers together. Failed device setup resumes the original stream.
	frozen := old != nil && !paused && mix != nil
	if frozen {
		if err := old.pause(time.Now()); err != nil {
			return err
		}
	}
	restore := func(err error) error {
		if frozen {
			if resume := old.pause(time.Now()); resume != nil {
				return errors.Join(err, resume)
			}
		}
		return err
	}
	at := a.cue
	if f.roll.open {
		at = f.roll.cue
	}
	if old != nil {
		at = old.pos(time.Now())
	}
	var la, lb time.Duration
	if r := &f.roll; r.open && r.loop && r.a >= 0 && r.b <= s.Length && r.b-r.a >= 100*time.Millisecond {
		la, lb = r.a, r.b
		if at < la || at >= lb {
			at = la
		}
	}
	if old != nil && out == old.out {
		// MIDI loop edits need no device restart or retrigger inside the range.
		now := time.Now()
		jump := la < lb && (old.pos(now) < la || old.pos(now) >= lb)
		if !jump && old.speed == a.speed {
			old.loopA, old.loopB = la, lb
			f.audio.lastErr = ""
			return nil
		}
		if !paused && !old.prime && old.heldKeys() != "" {
			if err := old.out.Apply(old.heldKeys(), false); err != nil {
				return err
			}
		}
		old.speed, old.score, old.loopA, old.loopB = a.speed, s, la, lb
		old.locate(at, now)
		f.audio.lastErr = ""
		return nil
	}
	if mix != nil {
		render := mix.from(frameAt(at, a.speed))
		render.loopA, render.loopB = frameAt(la, a.speed), frameAt(lb, a.speed)
		stream, e := openSamples(render, true)
		if e != nil {
			return restore(e)
		}
		if !paused {
			if e = stream.setPaused(false); e != nil {
				stream.Close()
				return restore(e)
			}
		}
		stream.tone = t
		out = stream
	}
	if old != nil {
		old.stop()
	}
	now := time.Now()
	p := &Player{loopA: la, loopB: lb, score: s, out: out, speed: a.speed, started: now, offset: at}
	if paused {
		p.pausedAt = now
	}
	if bank == nil && (at > 0 || paused) {
		p.locate(at, now)
	}
	a.active = p
	a.mode = "试听"
	if f.roll.open {
		f.roll.cue = 0
	} else {
		a.cue = 0
	}
	f.audio.lastErr = ""
	if paused {
		a.state("试听已暂停 · " + t.name)
	} else {
		a.state("正在试听 · " + t.name)
	}
	return nil
}

func (f *front) changeTone(id string, fold bool) {
	if ui.armed || ui.active != nil && ui.mode != "试听" {
		ui.state("游戏演奏期间不能切换试听音色")
		return
	}
	prev, prevFold := f.prefs.PreviewTone, f.prefs.FoldPreview
	if prev == id && prevFold == fold && ui.active == nil {
		if _, err := f.bankFor(f.tone()); err != nil {
			f.audio.lastErr = err.Error()
		} else {
			f.audio.lastErr = ""
		}
		return
	}
	f.prefs.PreviewTone = id
	f.prefs.FoldPreview = fold
	t := f.tone()
	var err error
	if ui.active != nil {
		actual := timbres[len(timbres)-1]
		if o, ok := ui.active.out.(*sampleOut); ok {
			actual = o.tone
		}
		if actual != t || prevFold != fold {
			err = ui.beginPreview(f, ui.active)
		}
	} else {
		_, err = f.bankFor(t)
	}
	if err != nil {
		f.prefs.PreviewTone = prev
		f.prefs.FoldPreview = prevFold
		f.audio.lastErr = err.Error()
		return
	}
	f.audio.lastErr = ""
	f.persist()
	if ui.active == nil {
		ui.state("试听音色 · " + t.name + "　仅影响本地试听")
	}
}

func (f *front) soundStatus(status string) string {
	if f.audio.lastErr != "" {
		return f.audio.lastErr
	}
	if ui.active != nil && ui.mode == "试听" {
		if !ui.active.pausedAt.IsZero() {
			return "试听已暂停 · 拖动定位，点继续播放"
		}
		if _, ok := ui.active.out.(*synthOut); ok && f.prefs.PreviewTone == "" {
			return "自动试听 · 未找到匹配音源，正在使用系统 MIDI"
		}
		if o, ok := ui.active.out.(*sampleOut); ok {
			t := o.tone
			plan := o.renderer.plan
			if plan.skipped > 0 {
				return fmt.Sprintf("原键 · 全曲跳过 %d 个低排音，可切换折叠", plan.skipped)
			}
			if plan.folded > 0 {
				return fmt.Sprintf("音区适配 · 全曲重映射 %d 个音", plan.folded)
			}
			if ui.active.pos(time.Now()) >= ui.score.Length {
				return "试听 · 自然余音"
			}
			switch t.id {
			case "Ukulele", "LingeringEuphonia":
				return "试听 · Q–U 触发乐器自带的和弦录音"
			case "Vintage-Lyre":
				return "试听 · 老旧的诗琴使用独立音阶"
			case "Zither":
				return "试听 · A、D 使用原录音，音高仍待核实"
			}
		}
	}
	return status
}

func (s *previewState) captureSeek(p *Player) {
	s.resume = p != nil
	s.paused = p != nil && !p.pausedAt.IsZero()
	s.lastErr = ""
}
func (f *front) finishSeek() {
	resume, paused := f.audio.resume, f.audio.paused
	f.audio.resume = false
	if !resume || busy() || len(ui.score.Events) == 0 {
		return
	}
	if err := ui.openPreview(f, nil, paused); err != nil {
		ui.state(err.Error())
		return
	}
	ui.buttons()
}
func (a *app) retime(f *front, speed int) error {
	if a.active == nil || a.mode != "试听" || a.armed || speed <= 0 {
		return errors.New("只能在试听中调整倍速")
	}
	old := a.speed
	a.speed = speed
	if err := a.beginPreview(f, a.active); err != nil {
		a.speed = old
		return err
	}
	return nil
}
