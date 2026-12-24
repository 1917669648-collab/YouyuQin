package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// A note references only the relevant key in its two original chord tokens.
type rollNote struct {
	key        byte
	start, end int64
	on, off    int
}

func (e *editor) notesForRoll() []rollNote {
	var notes []rollNote
	var held [256]int
	for i, t := range e.tokens {
		if len(t.token) < 2 || t.token[0] == '*' {
			continue
		}
		for j := 1; j < len(t.token); j++ {
			k := t.token[j]
			if k == '@' {
				continue
			}
			if t.token[0] == 'D' {
				notes = append(notes, rollNote{k, int64(t.tick), 0, i, -1})
				held[k] = len(notes)
			} else if held[k] != 0 {
				n := &notes[held[k]-1]
				n.end = int64(t.tick)
				n.off = i
				held[k] = 0
			}
		}
	}
	for _, idx := range held {
		if idx != 0 {
			notes[idx-1].end = int64(e.tickAfterMS(e.tokens[len(e.tokens)-1].tick, 90))
		}
	}
	return notes
}
func (e *editor) tickFor(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	i := sort.Search(len(e.tempo), func(i int) bool { return e.tempo[i].ns > float64(d) }) - 1
	p := e.tempo[i]
	return int64(p.tick) + int64((float64(d)-p.ns)/p.nsPerTick+.5)
}
func (e *editor) atTick(t int64) time.Duration { return e.timeAt(uint64(max(t, 0))) }
func (e *editor) revise(notes []rollNote, idx int, next *rollNote) (*editor, Score, error) {
	fail := func(s string) (*editor, Score, error) { return nil, Score{}, errors.New(s) }
	if idx < -1 || idx >= len(notes) || idx < 0 && next == nil {
		return fail("请先选择一个音符")
	}
	if next != nil {
		if next.start < 0 || next.end <= next.start || !strings.ContainsRune(keys, rune(next.key)) || e.atTick(next.end) > 2*time.Hour {
			return fail("请检查音高、起点和长度")
		}
		for j, n := range notes {
			if j == idx || n.key != next.key {
				continue
			}
			if next.start < n.end && n.start < next.end || n.start == next.start {
				return fail("同键音符重叠，请移开或缩短时值")
			}
		}
	}
	ts := append([]editToken(nil), e.tokens...)
	// Legacy files may end with a held key. Freeze its implicit tail before
	// appending any later note, so editing another key cannot stretch it.
	for i, n := range notes {
		if i != idx && n.off < 0 {
			ts = append(ts, editToken{uint64(n.end), "U" + string(n.key)})
		}
	}
	if idx >= 0 {
		n := notes[idx]
		for _, i := range []int{n.on, n.off} {
			if i >= 0 {
				ts[i].token = withoutKey(ts[i].token, n.key)
				// scoreJSON drops empty actions. Original rests and tempo anchors stay intact.
			}
		}
	}
	if next != nil {
		ts = append(ts, editToken{uint64(next.start), "D" + string(next.key)}, editToken{uint64(next.end), "U" + string(next.key)})
	}
	// The original tick order of zero-length pairs must not be reversed.
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].tick < ts[j].tick })
	if next != nil {
		// If a moved release touches a later attack, put the release first.
		for i := len(ts) - 1; i >= 0; i-- {
			if ts[i].tick == uint64(next.end) {
				j := i
				for j > 0 && ts[j-1].tick == ts[i].tick {
					j--
				}
				v := ts[i]
				copy(ts[j+1:i+1], ts[j:i])
				ts[j] = v
				break
			}
		}
	}
	data, err := e.scoreJSON(ts, "")
	if err != nil {
		return nil, Score{}, err
	}
	if len(data) > maxBytes {
		return fail("编辑后的 JSON 超过 4 MB")
	}
	out, s, err := newFlatEditor(data)
	if err != nil {
		return nil, Score{}, err
	}
	// Do not let JSON indentation rewrite unrelated metadata in editor snapshots.
	for k, v := range e.fields {
		if k != "notes" {
			out.fields[k] = v
		}
	}
	out.annotated = e.annotated
	return out, s, nil
}

type rollSnapshot struct {
	e        *editor
	score    Score
	selected int
}
type rollState struct {
	mobileCheck      bool
	risk             touchRisk
	cue              time.Duration
	previousSpeed    int
	open             bool
	notes            []rollNote
	selected         int
	view, span, grid int64
	snap             int
	a, b             time.Duration
	loop, follow     bool
	drag             int
	scrollX          int
	scrollView       int64
	anchor           int64
	ghost            rollNote
	message          string
	history          []rollSnapshot
	cursor           int
	saved            *editor
}

func (r *rollState) reset(a *app) {
	*r = rollState{open: true, notes: a.edit.notesForRoll(), selected: -1, span: int64(a.edit.ppq) * 16, snap: 2, grid: max(1, int64(a.edit.ppq)/4), follow: true}
	r.previousSpeed = a.speed
	r.cue = a.cue
	if !a.dirty {
		r.saved = a.edit
	}
	r.history = []rollSnapshot{{a.edit, a.score, -1}}
	if len(r.notes) > 0 {
		r.view = max(0, r.notes[0].start-r.span/8)
	}
	if a.cue > 0 {
		r.view = max(0, a.edit.tickFor(a.cue)-r.span/4)
	}
}
func (r *rollState) round(t int64) int64 { return max(0, (t+r.grid/2)/r.grid*r.grid) }
func (r *rollState) chooseLoop(x, y time.Duration, length time.Duration) bool {
	if y < x {
		x, y = y, x
	}
	x = max(0, x)
	y = min(y, length)
	if y-x < 100*time.Millisecond {
		return false
	}
	r.a, r.b, r.loop = x, y, true
	return true
}
func (r *rollState) commit(a *app, idx int, n *rollNote) error {
	if a.active != nil || a.armed {
		return errors.New("先停止试听，再编辑音符")
	}
	e, s, err := a.edit.revise(r.notes, idx, n)
	if err != nil {
		return err
	}
	notes := e.notesForRoll()
	sel := -1
	if n != nil {
		for i, v := range notes {
			if v.key == n.key && v.start == n.start && v.end == n.end {
				sel = i
				break
			}
		}
		if sel < 0 {
			return errors.New("时间轴冲突，修改未应用")
		}
	}
	r.history[r.cursor].selected = r.selected
	clear(r.history[r.cursor+1:])
	r.history = append(r.history[:r.cursor+1], rollSnapshot{e, s, sel})
	r.cursor++
	// Bound retained token and event arrays for long arrangements.
	total := 0
	for i := r.cursor; i >= 0; i-- {
		total += len(r.history[i].e.tokens)
		if i > 0 && (total >= 300000 || r.cursor-i >= 39) {
			r.history = append([]rollSnapshot(nil), r.history[i:]...)
			r.cursor -= i
			break
		}
	}
	r.apply(a, notes)
	return nil
}
func (r *rollState) apply(a *app, notes []rollNote) {
	v := r.history[r.cursor]
	a.edit = v.e
	a.dirty = a.edit != r.saved
	cue := r.cue
	a.updateScore(v.score)
	r.cue = min(cue, max(0, v.score.Length-time.Millisecond))
	r.selected = v.selected
	r.notes = notes
	if r.b > v.score.Length {
		r.b = min(r.b, v.score.Length)
		if r.b-r.a < 100*time.Millisecond {
			r.a, r.b, r.loop = 0, 0, false
		}
	}
	r.message = ""
}
func (r *rollState) undo(a *app, d int) {
	i := r.cursor + d
	if a.active != nil || a.armed || i < 0 || i >= len(r.history) {
		return
	}
	r.history[r.cursor].selected = r.selected
	r.cursor = i
	r.apply(a, r.history[i].e.notesForRoll())
}
func rollTime(d time.Duration) string {
	return fmt.Sprintf("%02d:%02d.%03d", int(d/time.Minute), int(d/time.Second)%60, int(d/time.Millisecond)%1000)
}

func (e *editor) exportCopy(path, name string) error {
	data, err := e.scoreJSON(e.tokens, name)
	if err != nil || len(data) > maxBytes {
		return errors.New("导出失败，文件过大或格式无效")
	}
	if _, _, err = newEditor(data); err != nil {
		return fmt.Errorf("导出校验失败：%w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("无法新建文件，请选择可写目录和未使用的文件名")
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		os.Remove(path)
		return errors.New("写入失败，请检查磁盘空间")
	}
	return nil
}
