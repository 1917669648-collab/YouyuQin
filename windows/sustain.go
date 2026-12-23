package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type editToken struct {
	tick  uint64
	token string
}
type span struct {
	from, to uint64
	release  int
}
type tempoPoint struct {
	tick          uint64
	ns, nsPerTick float64
}
type editor struct {
	annotated bool
	fields    map[string]json.RawMessage
	tokens    []editToken
	ppq       uint64
	tempo     []tempoPoint
}

func newEditor(b []byte) (*editor, Score, error) {
	flat, annotated, err := compileSustain(b)
	if err != nil {
		return nil, Score{}, err
	}
	e, score, err := newFlatEditor(flat)
	if e != nil {
		e.annotated = annotated
	}
	return e, score, err
}
func newFlatEditor(b []byte) (*editor, Score, error) {
	score, err := parseBase(b)
	if err != nil {
		return nil, Score{}, err
	}
	e := &editor{fields: make(map[string]json.RawMessage)}
	if err = json.Unmarshal(bytes.TrimPrefix(b, []byte{239, 187, 191}), &e.fields); err != nil {
		return nil, Score{}, err
	}
	ppq, _ := number(e.fields["ticks"], 480)
	e.ppq = uint64(ppq)
	var notes string
	_ = json.Unmarshal(e.fields["notes"], &notes)
	var tick uint64
	var held [256]bool
	for _, raw := range strings.Split(strings.TrimSpace(notes), "|") {
		tok := strings.TrimSpace(raw)
		if strings.HasPrefix(tok, "*") {
			e.tokens = append(e.tokens, editToken{tick, tok})
			continue
		}
		m := actionPattern.FindStringSubmatch(tok)
		if m == nil {
			return nil, Score{}, errors.New("无法读取延音编辑时间轴")
		}
		delta, _ := strconv.ParseUint(m[3], 10, 31)
		tick += delta
		group := m[2]
		if group != "@" {
			var clean strings.Builder
			down := m[1] == "D"
			for j := 0; j < len(group); j++ {
				k := group[j]
				if held[k] != down {
					held[k] = down
					clean.WriteByte(k)
				}
			}
			group = clean.String()
			if group == "" {
				group = "@"
			}
		}
		e.tokens = append(e.tokens, editToken{tick, m[1] + group})
	}
	initial, _ := number(e.fields["bpm"], 120)
	current := tempoPoint{0, 0, float64(time.Minute) / (initial * ppq)}
	e.tempo = append(e.tempo, current)
	for _, tok := range e.tokens {
		if strings.HasPrefix(tok.token, "*") {
			bpm, _ := number(json.RawMessage(tok.token[1:]), 0)
			current = tempoPoint{tok.tick, current.ns + float64(tok.tick-current.tick)*current.nsPerTick, float64(time.Minute) / (bpm * ppq)}
			e.tempo = append(e.tempo, current)
		}
	}
	return e, score, nil
}
func (e *editor) timeAt(tick uint64) time.Duration {
	i := sort.Search(len(e.tempo), func(i int) bool { return e.tempo[i].tick > tick }) - 1
	p := e.tempo[i]
	return time.Duration(p.ns + float64(tick-p.tick)*p.nsPerTick)
}
func (e *editor) spans(key byte) []span {
	var matches []span
	var from uint64
	open := false
	for i, tok := range e.tokens {
		if len(tok.token) < 2 || tok.token[0] == '*' || !strings.ContainsRune(tok.token[1:], rune(key)) {
			continue
		}
		if tok.token[0] == 'D' && !open {
			open = true
			from = tok.tick
		}
		if tok.token[0] == 'U' && open {
			open = false
			matches = append(matches, span{from, tok.tick, i})
		}
	}
	return matches
}
func (e *editor) scoreJSON(tokens []editToken, name string) ([]byte, error) {
	var parts []string
	var previous uint64
	for _, tok := range tokens {
		if len(tok.token) < 2 {
			continue
		}
		if strings.HasPrefix(tok.token, "*") {
			if tok.tick > previous {
				parts = append(parts, fmt.Sprintf("D@%d", tok.tick-previous))
			}
			parts = append(parts, tok.token)
		} else {
			parts = append(parts, fmt.Sprintf("%s%d", tok.token, tok.tick-previous))
		}
		previous = tok.tick
	}
	fields := make(map[string]json.RawMessage, len(e.fields))
	for k, v := range e.fields {
		fields[k] = v
	}
	fields["notes"], _ = json.Marshal(strings.Join(parts, "|"))
	if name != "" {
		fields["name"], _ = json.Marshal(name)
	}
	return json.MarshalIndent(fields, "", "  ")
}
func (e *editor) tickAfterMS(from uint64, ms int) uint64 {
	goal := e.timeAt(from) + time.Duration(ms)*time.Millisecond
	// Convert milliseconds through the original tempo map, including tempo
	// changes between the old and new release. Round to the closest tick.
	upper := int(uint64(ms)*400*e.ppq/60000) + 2
	delta := sort.Search(upper, func(i int) bool { return e.timeAt(from+uint64(i)) >= goal })
	nextOff := from + uint64(delta)
	if delta > 1 && goal-e.timeAt(nextOff-1) < e.timeAt(nextOff)-goal {
		nextOff--
	}
	if nextOff <= from {
		nextOff = from + 1
	}
	return nextOff
}
func (e *editor) extend(key byte, idx int, ms int) (Score, error) {
	if !strings.ContainsRune(keys, rune(key)) || ms < 25 || ms > 1000 {
		return Score{}, errors.New("请选择有效的琴键和延长时值")
	}
	spans := e.spans(key)
	if idx < 0 || idx >= len(spans) {
		return Score{}, errors.New("先选一个音符")
	}
	sp := spans[idx]
	nextOff := e.tickAfterMS(sp.to, ms)
	// Require a small physical gap before the next strike of this key.
	if idx+1 < len(spans) {
		nxt := spans[idx+1].from
		if nextOff >= nxt || e.timeAt(nxt)-e.timeAt(nextOff) < 30*time.Millisecond {
			return Score{}, errors.New("延音会碰到同键的下一个音，请选更短的延音时值")
		}
	}
	// Account for a last same-key press that has no matching release in older scores.
	for _, tok := range e.tokens[sp.release+1:] {
		if len(tok.token) > 1 && tok.token[0] == 'D' && strings.ContainsRune(tok.token[1:], rune(key)) {
			if nextOff >= tok.tick || e.timeAt(tok.tick)-e.timeAt(nextOff) < 30*time.Millisecond {
				return Score{}, errors.New("延音会碰到同键的下一个音，请选更短的延音时值")
			}
			break
		}
	}
	// Remove only this key from the original release. A simultaneous release
	// can carry several other keys, which remain at their original timestamp.
	ts := append([]editToken(nil), e.tokens...)
	ts[sp.release].token = withoutKey(ts[sp.release].token, key)
	ts = append(ts, editToken{nextOff, "U" + string(key)})
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].tick < ts[j].tick })
	data, err := e.scoreJSON(ts, "")
	if err != nil {
		return Score{}, err
	}
	if len(data) > maxBytes {
		return Score{}, errors.New("修改后曲谱超出 4 MB")
	}
	score, err := parse(data)
	if err != nil {
		return Score{}, err
	}
	e.tokens = ts
	return score, nil
}

// D and U are both action prefixes and valid pitches. Strip only the pitch.
func withoutKey(token string, k byte) string {
	return token[:1] + strings.ReplaceAll(token[1:], string(k), "")
}
