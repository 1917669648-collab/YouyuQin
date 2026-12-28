package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const keys = "ZXCVBNMASDFGHJQWERTYU"
const maxBytes = 4 << 20

var actionPattern = regexp.MustCompile(`^([DU])([A-Z]+|@)([0-9]+)$`)

type Event struct {
	At   time.Duration
	Key  string
	Down bool
}
type Score struct {
	Name, Instrument string
	Events           []Event
	Length           time.Duration
}
type rawScore struct {
	Name       string          `json:"name"`
	Instrument string          `json:"instrument"`
	Type       string          `json:"type"`
	Notes      string          `json:"notes"`
	BPM        json.RawMessage `json:"bpm"`
	Ticks      json.RawMessage `json:"ticks"`
}

func number(raw json.RawMessage, def float64) (float64, error) {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return def, nil
	}
	s := string(raw)
	if strings.HasPrefix(s, "\"") {
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, err
		}
	}
	x, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(x, 0) || math.IsNaN(x) {
		return 0, errors.New("数字格式不正确")
	}
	return x, nil
}
func readScoreFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBytes {
		return nil, errors.New("JSON 超过 4 MB")
	}
	return b, nil
}
func load(path string) (Score, error) {
	b, e := readScoreFile(path)
	if e != nil {
		return Score{}, e
	}
	return parse(b)
}
func parse(b []byte) (Score, error) {
	flat, _, err := compileSustain(b)
	if err != nil {
		return Score{}, err
	}
	return parseBase(flat)
}
func parseBase(b []byte) (Score, error) {
	var r rawScore
	b = bytes.TrimPrefix(b, []byte{239, 187, 191})
	if err := json.Unmarshal(b, &r); err != nil {
		return Score{}, fmt.Errorf("不是有效的曲谱 JSON：%w", err)
	}
	if strings.TrimSpace(r.Type) != "midi" {
		return Score{}, errors.New("此版只支持 AutoYuanQin 导出的 MIDI 型 JSON（type: midi）")
	}
	bpm, err := number(r.BPM, 120)
	if err != nil || bpm < 20 || bpm > 400 {
		return Score{}, errors.New("BPM 必须在 20–400 之间")
	}
	ticks, err := number(r.Ticks, 480)
	if err != nil || ticks < 1 || ticks > 32767 || math.Floor(ticks) != ticks {
		return Score{}, errors.New("ticks 必须是 1–32767 之间的整数")
	}
	fields := strings.Split(strings.TrimSpace(r.Notes), "|")
	if len(fields) > 150000 {
		return Score{}, errors.New("按键事件太多")
	}
	s := Score{Name: strings.TrimSpace(r.Name), Instrument: strings.TrimSpace(r.Instrument)}
	if s.Name == "" {
		s.Name = "未命名曲谱"
	}
	if s.Instrument == "" {
		s.Instrument = "曲谱未标注"
	}
	var ns float64
	held := map[byte]bool{}
	for i, field := range fields {
		tok := strings.TrimSpace(field)
		if strings.HasPrefix(tok, "*") {
			bpm, err = number(json.RawMessage(tok[1:]), 0)
			if err != nil || bpm < 20 || bpm > 400 {
				return Score{}, fmt.Errorf("第 %d 段变速值不正确", i+1)
			}
			continue
		}
		m := actionPattern.FindStringSubmatch(tok)
		if m == nil {
			return Score{}, fmt.Errorf("第 %d 段按键格式不正确", i+1)
		}
		delta, err := strconv.ParseUint(m[3], 10, 31)
		if err != nil {
			return Score{}, fmt.Errorf("第 %d 段等待过长", i+1)
		}
		ns += float64(delta) * float64(time.Minute) / (bpm * ticks)
		if ns > float64(2*time.Hour) {
			return Score{}, errors.New("曲谱长于 2 小时")
		}
		if m[2] == "@" {
			continue
		}
		down := m[1] == "D"
		var emit strings.Builder
		for j := 0; j < len(m[2]); j++ {
			k := m[2][j]
			if !strings.ContainsRune(keys, rune(k)) {
				return Score{}, fmt.Errorf("第 %d 段用了非琴键 %c", i+1, k)
			}
			// Some published files redundantly repeat a press or release; keep only real transitions.
			if held[k] == down {
				continue
			}
			held[k] = down
			emit.WriteByte(k)
		}
		if emit.Len() > 0 {
			s.Events = append(s.Events, Event{time.Duration(ns), emit.String(), down})
		}
	}
	if len(s.Events) == 0 {
		return Score{}, errors.New("曲谱中没有可播放音符")
	}
	s.Length = time.Duration(ns)
	var pending strings.Builder
	for i := 0; i < len(keys); i++ {
		if held[keys[i]] {
			pending.WriteByte(keys[i])
		}
	}
	if pending.Len() > 0 {
		s.Length += 90 * time.Millisecond
		s.Events = append(s.Events, Event{s.Length, pending.String(), false})
	}
	return s, nil
}

type output interface {
	Ready() bool
	Apply(string, bool) error
	Close()
}

// Timeline outputs render key events on their own audio clock.
type timelineOutput interface {
	progress() (frames int, done bool, err error)
	setPaused(bool) error
}

// Phase is measured in wall time, before applying the score speed.
// Ramp at 20% of elapsed time so the event cursor never jumps or rewinds.
type duetPhase struct {
	base, target, at time.Duration
}

func (d duetPhase) value(elapsed time.Duration) time.Duration {
	limit := max(0, elapsed-d.at) / 5
	return d.base + max(-limit, min(limit, d.target-d.base))
}
func (p *Player) adjustPhase(now time.Time, delta time.Duration) {
	if !p.duet || !p.pausedAt.IsZero() {
		return
	}
	elapsed := now.Sub(p.started)
	target := max(-time.Second, min(time.Second, p.phase.target+delta))
	if delta == 0 {
		target = 0
	}
	p.phase = duetPhase{base: p.phase.value(elapsed), target: target, at: elapsed}
}

type Player struct {
	phase             duetPhase
	duet              bool
	loopA, loopB      time.Duration
	offset            time.Duration
	prime             bool
	score             Score
	out               output
	idx, speed        int
	started, pausedAt time.Time
	held              [256]bool
}

func play(s Score, o output, speed int, now time.Time) *Player {
	return &Player{score: spaceRepeats(s, speed), out: o, speed: speed, started: now}
}
func (p *Player) pos(now time.Time) time.Duration {
	if o, ok := p.out.(timelineOutput); ok {
		frames, _, _ := o.progress()
		if p.loopB > p.loopA {
			a, b := frameAt(p.loopA, p.speed), frameAt(p.loopB, p.speed)
			frame := frameAt(p.offset, p.speed) + frames
			if frame >= b {
				frame = a + (frame-b)%(b-a)
			}
			return max(p.loopA, atFrame(frame, p.speed))
		}
		return min(p.score.Length, p.offset+atFrame(frames, p.speed))
	}
	if !p.pausedAt.IsZero() {
		now = p.pausedAt
	}
	elapsed := now.Sub(p.started)
	if p.duet {
		elapsed += p.phase.value(elapsed)
	}
	return p.offset + time.Duration(float64(elapsed)*float64(p.speed)/100)
}

// Locate only on a fresh or paused output. Work on the already spaced
// events so a cut inside a repeated key's release gap stays silent.
func (p *Player) locate(at time.Duration, now time.Time) {
	p.phase = duetPhase{}
	p.offset = max(0, min(at, p.score.Length))
	p.started = now
	if !p.pausedAt.IsZero() {
		p.pausedAt = now
	}
	p.held = [256]bool{}
	p.idx = 0
	for p.idx < len(p.score.Events) && p.score.Events[p.idx].At <= p.offset {
		e := p.score.Events[p.idx]
		for i := range e.Key {
			p.held[e.Key[i]] = e.Down
		}
		p.idx++
	}
	p.prime = p.pausedAt.IsZero()
}
func (p *Player) heldKeys() string {
	var s strings.Builder
	for i := 0; i < len(keys); i++ {
		if p.held[keys[i]] {
			s.WriteByte(keys[i])
		}
	}
	return s.String()
}
func (p *Player) pause(now time.Time) error {
	if o, ok := p.out.(timelineOutput); ok {
		pause := p.pausedAt.IsZero()
		if err := o.setPaused(pause); err != nil {
			return err
		}
		if pause {
			p.pausedAt = now
		} else {
			p.pausedAt = time.Time{}
		}
		return nil
	}
	if !p.out.Ready() {
		return errors.New("目标窗口已切走，播放停止")
	}
	hs := p.heldKeys()
	if p.pausedAt.IsZero() {
		if hs != "" && !p.prime {
			if err := p.out.Apply(hs, false); err != nil {
				return err
			}
		}
		p.prime = false
		p.pausedAt = now
	} else {
		if hs != "" {
			if err := p.out.Apply(hs, true); err != nil {
				return err
			}
		}
		p.started = p.started.Add(now.Sub(p.pausedAt))
		p.pausedAt = time.Time{}
	}
	return nil
}
func (p *Player) stop() {
	// Output owns the actual pressed set, so even a partial send is cleaned up.
	p.out.Close()
	p.held = [256]bool{}
}
func (p *Player) step(now time.Time) (bool, error) {
	if o, ok := p.out.(timelineOutput); ok {
		_, done, err := o.progress()
		return done, err
	}
	if !p.out.Ready() {
		return false, errors.New("目标窗口已切走，播放停止")
	}
	elapsed := p.pos(now)
	if !p.pausedAt.IsZero() {
		return false, nil
	}
	if p.loopB > p.loopA && elapsed >= p.loopB {
		if ks := p.heldKeys(); ks != "" && !p.prime {
			if err := p.out.Apply(ks, false); err != nil {
				return false, err
			}
		}
		elapsed = p.loopA + (elapsed-p.loopB)%(p.loopB-p.loopA)
		p.locate(elapsed, now)
	}
	if p.prime {
		p.prime = false
		if ks := p.heldKeys(); ks != "" {
			if err := p.out.Apply(ks, true); err != nil {
				return false, err
			}
		}
	}
	for p.idx < len(p.score.Events) && p.score.Events[p.idx].At <= elapsed {
		e := p.score.Events[p.idx]
		// A duet joins on a fresh attack. Ignore releases of notes
		// that started before the join and were never pressed here.
		if p.duet && !e.Down {
			var owned strings.Builder
			for j := range e.Key {
				if p.held[e.Key[j]] {
					owned.WriteByte(e.Key[j])
				}
			}
			e.Key = owned.String()
			if e.Key == "" {
				p.idx++
				continue
			}
		}
		if err := p.out.Apply(e.Key, e.Down); err != nil {
			return false, err
		}
		for j := 0; j < len(e.Key); j++ {
			p.held[e.Key[j]] = e.Down
		}
		p.idx++
	}
	return p.idx == len(p.score.Events) && elapsed >= p.score.Length, nil
}
