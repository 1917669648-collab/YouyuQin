package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func rollFixture(t *testing.T) *app {
	t.Helper()
	e, s, err := newEditor([]byte("{\"name\":\"fixture\",\"type\":\"midi\",\"author\":\"test\",\"ticks\":500,\"bpm\":120,\"notes\":\"DAQ0~Q:200|UAQ200|D@300|*60|DW0|UW250|D@500\"}"))
	if err != nil {
		t.Fatal(err)
	}
	return &app{edit: e, score: s, speed: 100}
}
func TestStudioEdits(t *testing.T) {
	a := rollFixture(t)
	var r rollState
	r.reset(a)
	if len(r.notes) != 3 || r.notes[1].end != 400 || a.edit.tickFor(time.Second) != 750 {
		t.Fatal(r.notes)
	}
	old := a.edit
	n := r.notes[1]
	n.key = 'E'
	n.start = 50
	n.end = 600
	if err := r.commit(a, 1, &n); err != nil {
		t.Fatal(err)
	}
	eq(t, a.edit.timeAt(600), 700*time.Millisecond)
	eq(t, a.edit.spans('A')[0].to, uint64(200))
	eq(t, a.edit.spans('W')[0].from, uint64(500))
	eq(t, len(old.spans('Q')), 1)
	if r.commit(a, -1, &n) == nil {
		t.Fatal("overlap accepted")
	}
	r.undo(a, -1)
	eq(t, a.dirty, false)
	eq(t, a.edit, old)
	r.undo(a, 1)
	eq(t, a.dirty, true)
	path := filepath.Join(t.TempDir(), "studio.json")
	if err := a.edit.exportCopy(path, "studio"); err != nil {
		t.Fatal(err)
	}
	if old.exportCopy(path, "overwrite") == nil {
		t.Fatal("overwrite")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	e, s, err := newEditor(raw)
	if err != nil || s.Name != "studio" || strings.Contains(string(raw), "~") || string(e.fields["author"]) != "\"test\"" || !reflect.DeepEqual(a.score.Events, s.Events) {
		t.Fatal(err, string(raw))
	}
	if err := r.commit(a, r.selected, nil); err != nil {
		t.Fatal(err)
	}
	eq(t, len(r.notes), 2)
	if err := r.commit(a, -1, &rollNote{key: 'W', start: 100, end: 500}); err != nil {
		t.Fatal(err)
	}
	eq(t, len(a.edit.spans('W')), 2)
	r.undo(a, -1)
	if err := r.commit(a, -1, &rollNote{key: 'Q', start: 0, end: 40}); err != nil {
		t.Fatal(err)
	}
	r.undo(a, 1)
	eq(t, len(a.edit.spans('Q')), 1)
}
func TestStudioLoop(t *testing.T) {
	var r rollState
	if r.chooseLoop(0, 50*time.Millisecond, time.Second) || !r.chooseLoop(time.Second, 200*time.Millisecond, time.Second) {
		t.Fatal("range")
	}
	// Silence lets us check boundary and phase with no device or score playback.
	render := (&mixPlan{end: 2000}).from(400)
	render.loopA, render.loopB = 400, 900
	buf := make([]int16, 1717)
	eq(t, render.render(buf), len(buf))
	eq(t, render.frame, 617)
	a := rollFixture(t)
	now := time.Now()
	out := &fakeOut{available: true}
	p := play(a.score, out, 100, now)
	p.loopA, p.loopB = 100*time.Millisecond, 500*time.Millisecond
	p.locate(p.loopA, now)
	if _, e := p.step(now); e != nil {
		t.Fatal(e)
	}
	if done, e := p.step(now.Add(410 * time.Millisecond)); e != nil || done {
		t.Fatal(e)
	}
	eq(t, p.pos(now.Add(410*time.Millisecond)), 110*time.Millisecond)
	if len(out.actions) != 3 || strings.Contains(strings.Join(out.actions, " "), "W") {
		t.Fatal(out.actions)
	}
}
func TestStudioGestures(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	prev, player := home, ui
	defer func() { home, ui = prev, player }()
	home = front{config: filepath.Join(t.TempDir(), "prefs.json")}
	ui = *rollFixture(t)
	home.click(studioOpen)
	r := &home.roll
	r.span = 2000
	pt := func(x, y int) uintptr { return uintptr(px(x+shift)) | uintptr(px(y+top))<<16 }
	mouse := func(m uint32, x, y int) { frontProc(0, m, 0, pt(x, y)) }
	y := rowTop + 8
	mouse(0x201, 110, y)
	mouse(0x202, 226, y)
	eq(t, len(r.notes), 4)
	eq(t, r.notes[r.selected].key, byte('U'))
	mouse(0x201, 140, y)
	mouse(0x202, 199, y+rowHeight)
	eq(t, r.notes[r.selected].key, byte('Y'))
	_, end := r.bounds(r.notes[r.selected])
	before := r.notes[r.selected].end
	mouse(0x201, end-2, y+rowHeight)
	mouse(0x202, end+62, y+rowHeight)
	if r.notes[r.selected].end <= before {
		t.Fatal("resize")
	}
	mouse(0x201, 100, 90)
	mouse(0x202, 422, 90)
	if !r.loop || r.b <= r.a {
		t.Fatal("ruler")
	}
	home.click(studioDelete)
	eq(t, len(r.notes), 3)
	home.click(studioUndo)
	eq(t, len(r.notes), 4)
	home.click(studioBack)
	eq(t, home.editing, false)
}
func TestStudioLibraryRoundTrip(t *testing.T) {
	root := os.Getenv("YYQ_CHECK_BANKS")
	if root == "" {
		t.Skip()
	}
	files, _ := filepath.Glob(filepath.Join(root, "scores", "*.json*"))
	dir := t.TempDir()
	count := 0
	for _, path := range files {
		data, err := readScoreFile(path)
		if err != nil {
			t.Fatal(err)
		}
		e, s, err := newEditor(data)
		if err != nil {
			t.Fatal(path, err)
		}
		notes := e.notesForRoll()
		if len(notes) == 0 {
			t.Fatal("empty", path)
		}
		dst := filepath.Join(dir, filepath.Base(path)+".json")
		if err = e.exportCopy(dst, "test"); err != nil {
			t.Fatal(path, err)
		}
		raw, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		_, got, err := newEditor(raw)
		if err != nil || !reflect.DeepEqual(got.Events, s.Events) || s.Length != got.Length {
			t.Fatal(path, "roundtrip", err)
		}
		if len(notes) > 1 {
			i := len(notes) / 2
			changed, _, er := e.revise(notes, i, nil)
			if er != nil {
				t.Fatal(path, er)
			}
			left := changed.notesForRoll()
			if len(left) != len(notes)-1 {
				t.Fatal("lost chord", path)
			}
			for j, n := range left {
				k := j
				if k >= i {
					k++
				}
				before := notes[k]
				if n.key != before.key || n.start != before.start || n.end != before.end {
					t.Fatal("unrelated change", path, before, n)
				}
			}
		}
		count += len(notes)
	}
	t.Log(len(files), "scores", count, "notes")
}
func TestStudioScreen(t *testing.T) {
	out := os.Getenv("YYQ_STUDIO_IMAGE")
	if out == "" {
		t.Skip()
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	prev, player, sc := home, ui, scale
	defer func() { home, ui, scale = prev, player, sc }()
	scale = 1.25
	root := os.Getenv("YYQ_CHECK_BANKS")
	path := os.Getenv("YYQ_SCREEN_SCORE")
	data, err := readScoreFile(path)
	if err != nil {
		t.Fatal(err)
	}
	e, s, err := newEditor(data)
	if err != nil {
		t.Fatal(err)
	}
	home = front{config: filepath.Join(root, "preferences.json")}
	ui = app{edit: e, score: s, speed: 100}
	home.scanBanks()
	initIcon()
	tmp := bitmap(px(clientWidth), px(600+top))
	home.draw(tmp.dc)
	tmp.close()
	button := home.hit(px(850), px(480))
	if button != studioOpen {
		t.Fatal("missing studio entry", button)
	}
	home.click(button)
	if !home.roll.open {
		t.Fatal("studio unavailable")
	}
	r := &home.roll
	r.view = int64(e.ppq) * 16
	r.chooseLoop(e.atTick(r.view+r.span/4), e.atTick(r.view+r.span/2), s.Length)
	r.cue = r.a
	pic := bitmap(px(clientWidth), px(600+top))
	defer pic.close()
	gd("SetViewportOrgEx", uintptr(pic.dc), arg(px(shift)), arg(px(top)), 0)
	home.draw(pic.dc)
	if home.hit(px(745), px(25)) != studioExport || home.hit(px(137), px(490)) != studioLoop {
		t.Fatal("action routing")
	}
	gd("GdiFlush")
	img := image.NewRGBA(image.Rect(0, 0, pic.w, pic.h))
	for i, v := range pic.data {
		img.SetRGBA(i%pic.w, i/pic.w, color.RGBA{byte(v >> 16), byte(v >> 8), byte(v), 255})
	}
	fp, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer fp.Close()
	if err = png.Encode(fp, img); err != nil {
		t.Fatal(err)
	}
}

func TestStudioLiveLoopSilent(t *testing.T) {
	if os.Getenv("YYQ_CHECK_DEVICE") != "1" {
		t.Skip()
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	prev, player := home, ui
	defer func() { ui.halt("end"); home, ui = prev, player }()
	root := t.TempDir()
	silentBank(t, root, timbres[1])
	silentBank(t, root, timbres[2])
	home = front{config: filepath.Join(root, "preferences.json")}
	ui = *rollFixture(t)
	home.scanBanks()
	home.click(studioOpen)
	r := &home.roll
	r.chooseLoop(120*time.Millisecond, 290*time.Millisecond, ui.score.Length)
	home.click(listen)
	if ui.active == nil {
		t.Fatal(ui.last)
	}
	check := func() {
		t.Helper()
		if ui.active == nil {
			t.Fatal("stopped")
		}
		d := ui.active.pos(time.Now())
		if d < r.a || d >= r.b {
			t.Fatal("outside range", d)
		}
	}
	for i := 0; i < 12; i++ {
		time.Sleep(48 * time.Millisecond)
		check()
	}
	home.click(listen)
	at := ui.active.pos(time.Now())
	home.changeTone("Zither", false)
	if err := ui.retime(&home, 125); err != nil {
		t.Fatal(err)
	}
	if ui.active.pausedAt.IsZero() || ui.active.out.(*sampleOut).tone.id != "Zither" {
		t.Fatal("pause/switch")
	}
	if d := ui.active.pos(time.Now()) - at; d > time.Millisecond || d < -time.Millisecond {
		t.Fatal("lost cursor", d)
	}
	home.click(listen)
	time.Sleep(340 * time.Millisecond)
	check()
	home.click(studioClear)
	if ui.active == nil || ui.active.loopB != 0 {
		t.Fatal("loop did not clear")
	}
	home.click(studioBack)
	if ui.active != nil || home.roll.open {
		t.Fatal("leaked playback")
	}
}

func TestStudioLegacyTail(t *testing.T) {
	a := rollFixture(t)
	e, _, err := newEditor([]byte("{\"type\":\"midi\",\"ticks\":500,\"bpm\":120,\"notes\":\"DQ0\"}"))
	if err != nil {
		t.Fatal(err)
	}
	n := rollNote{key: 'W', start: 500, end: 550}
	out, _, err := e.revise(e.notesForRoll(), -1, &n)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, out.spans('Q')[0].to, uint64(90))
	var r rollState
	r.reset(a)
	for i := 0; i < 48; i++ {
		v := r.notes[0]
		v.end++
		if err := r.commit(a, 0, &v); err != nil {
			t.Fatal(err)
		}
	}
	eq(t, len(r.history), 40)
	for i := 0; i < 44; i++ {
		r.undo(a, -1)
	}
	eq(t, r.cursor, 0)
}

func TestStudioActionKeyChords(t *testing.T) {
	for _, k := range []byte{'D', 'U'} {
		e, _, err := newEditor([]byte("{\"type\":\"midi\",\"ticks\":500,\"bpm\":120,\"notes\":\"DADU0|UADU250\"}"))
		if err != nil {
			t.Fatal(err)
		}
		notes := e.notesForRoll()
		for i, n := range notes {
			if n.key != k {
				continue
			}
			n.key = 'Q'
			changed, _, err := e.revise(notes, i, &n)
			if err != nil {
				t.Fatal(err)
			}
			eq(t, len(changed.spans(k)), 0)
			eq(t, len(changed.spans('Q')), 1)
			eq(t, changed.spans('A')[0].to, uint64(250))
		}
		if _, err = e.extend(k, 0, 200); err != nil {
			t.Fatal(err)
		}
		eq(t, e.spans('A')[0].to, uint64(250))
		eq(t, e.spans(k)[0].to, uint64(450))
	}
	e, _, err := newEditor([]byte("{\"type\":\"midi\",\"ticks\":500,\"bpm\":120,\"notes\":\"DADU0~U:200|UADU250\"}"))
	if err != nil {
		t.Fatal(err)
	}
	eq(t, e.spans('A')[0].to, uint64(250))
	eq(t, e.spans('D')[0].to, uint64(250))
	eq(t, e.spans('U')[0].to, uint64(450))
}
