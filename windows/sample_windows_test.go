package main

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func fixtureBank(t timbre) *soundBank {
	pcm := make([]int16, sampleRate)
	for i := range pcm {
		pcm[i] = 10000
	}
	b := &soundBank{tone: t}
	for i := 0; i < t.rows*7; i++ {
		b.sounds = append(b.sounds, pcm)
	}
	return b
}
func TestPreviewRows(t *testing.T) {
	available := func(timbre) bool { return true }
	count := 0
	for _, tone := range timbres[1:10] {
		if resolveTimbre("", tone.name, available) != tone {
			t.Fatal(tone)
		}
		for i, k := range []byte(highFirst) {
			a, b := tone.slot(k, false), tone.slot(k, true)
			if i < tone.rows*7 {
				count++
				if a != i {
					t.Fatal(tone, i)
				}
			} else if a != -1 {
				t.Fatal(tone, i)
			}
			if b < 0 || b >= tone.rows*7 || b%7 != i%7 {
				t.Fatal(tone, i)
			}
		}
	}
	if count != 175 || timbres[4].slot('A', true) != 0 || timbres[9].slot('Z', true) != 7 || resolveTimbre("Lyre", "余音", available) != timbres[1] {
		t.Fatal(count)
	}
}
func TestPreviewClockAndReleases(t *testing.T) {
	ms := time.Millisecond
	s := Score{Events: []Event{{0, "QA", true}, {50 * ms, "Q", false}, {400 * ms, "A", false}, {500 * ms, "Q", true}, {550 * ms, "Q", false}}}
	p := planSamples(s, 100, fixtureBank(timbres[4]), true)
	if len(p.voices) != 2 || p.voices[0].fade != 17640 || p.voices[0].end != 30870 || p.voices[0].until() != 22050+sampleRate/125 || p.voices[1].fade != 30870 {
		t.Fatal("folded release / retrigger")
	}
	buf := make([]int16, p.end)
	p.from(0).render(buf)
	if buf[19845] < 6500 || buf[22050] < 12500 {
		t.Fatal("release ramp changed before next note")
	}
	seg := make([]int16, 6000)
	p.from(19000).render(seg)
	if !slices.Equal(seg, buf[19000:25000]) {
		t.Fatal("seek")
	}
	q := planSamples(s, 200, fixtureBank(timbres[1]), false)
	if q.voices[2].start != 11025 || q.end != 55125 || atFrame(11025, 200) != 500*ms {
		t.Fatal("shot truncated or retuned")
	}
	chord := planSamples(Score{Events: []Event{{0, highFirst, true}}}, 100, fixtureBank(timbres[1]), false)
	chord.from(0).render(seg)
	if seg[0] < 30000 || seg[0] > 32500 {
		t.Fatal("polyphony", seg[0])
	}
}
func TestPreviewExtendedChord(t *testing.T) {
	_, s, err := newEditor([]byte(`{"name":"延音","type":"midi","ticks":500,"bpm":120,"notes":"DAQ0~Q:200|UAQ200|DW500|UW150"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, speed := range []int{75, 100, 125} {
		p := planSamples(spaceRepeats(s, speed), speed, fixtureBank(timbres[8]), false)
		ms := time.Millisecond
		if len(p.voices) != 3 || p.voices[0].fade != frameAt(200*ms, speed) || p.voices[1].fade != frameAt(400*ms, speed) || p.voices[2].start != frameAt(700*ms, speed) {
			t.Fatalf("extended chord timing at %d", speed)
		}
	}
}

func TestPreviewRejectCorrupt(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "preview-banks")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, e := readBank(root, timbres[1]); e == nil {
		t.Fatal("missing")
	}
	data := []byte("YYQPCM01")
	for _, n := range []uint32{44100, 21} {
		data = binary.LittleEndian.AppendUint32(data, n)
	}
	data = append(data, "Lyre\x00"...)
	data = binary.LittleEndian.AppendUint32(data, 0xffffffff)
	sum := sha256.Sum256(data)
	data = append(data, sum[:]...)
	for i := 0; i < 2; i++ {
		if err := os.WriteFile(filepath.Join(dir, "Lyre.yyqpcm"), data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, e := readBank(root, timbres[1]); e != badBank {
			t.Fatal(e)
		}
		data[0] ^= 1
	}
}
func TestLocalPreview(t *testing.T) {
	root := os.Getenv("YYQ_PREVIEW")
	if root == "" {
		t.Skip()
	}
	var banks []*soundBank
	for _, tone := range timbres[1:10] {
		b, e := readBank(root, tone)
		if e != nil {
			t.Fatal(e)
		}
		banks = append(banks, b)
	}
	files, _ := filepath.Glob(filepath.Join(root, "scores", "*.json*"))
	if len(files) == 0 {
		t.Fatal("empty")
	}
	seen := map[[32]byte]bool{}
	var demo []byte
	for _, file := range files {
		data, e := readScoreFile(file)
		if e != nil {
			t.Fatal(e)
		}
		_, s, e := newEditor(data)
		if e != nil {
			t.Fatal(file, e)
		}
		s = spaceRepeats(s, 100)
		for _, b := range banks {
			p := planSamples(s, 100, b, true)
			if len(p.voices) == 0 {
				t.Fatal(file, b.tone)
			}
			first := p.voices[0].start
			fragment := make([]int16, sampleRate/3)
			p.from(first).render(fragment)
			if !slices.ContainsFunc(fragment, func(v int16) bool { return v > 10 || v < -10 }) {
				t.Fatal("silent first attack", file, b.tone)
			}
			if s.Name != "00 · 原琴试听对照" {
				continue
			}
			dst := make([]int16, p.end)
			r := p.from(0)
			for i := 0; i < len(dst); {
				n := r.render(dst[i:min(i+512, len(dst))])
				if n == 0 {
					t.Fatal(i)
				}
				i += n
			}
			var sum float64
			for _, v := range dst {
				sum += float64(v) * float64(v)
			}
			rms := math.Sqrt(sum / float64(len(dst)))
			if rms < 100 {
				t.Fatal("quiet")
			}
			raw, _ := binary.Append(nil, binary.LittleEndian, dst)
			seen[sha256.Sum256(raw)] = true
			t.Log(b.tone.name, len(dst), rms, len(demo)/2)
			demo = append(demo, raw...)
			demo = append(demo, make([]byte, sampleRate)...)
		}
	}
	if len(seen) != 9 {
		t.Fatal(len(seen))
	}
	t.Log("plans", len(files)*len(banks))
	if dest := os.Getenv("YYQ_DEMO"); dest != "" {
		if e := os.WriteFile(dest, demo, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if os.Getenv("YYQ_AUDIO") == "" {
		return
	}
	p := planSamples(Score{Events: []Event{{0, "A", true}}}, 100, banks[0], false)
	p.end = min(p.end, sampleRate/2)
	o, e := openSamples(p.from(0), true)
	if e != nil {
		t.Fatal(e)
	}
	defer o.Close()
	toggle := func(pause bool) {
		if e := o.setPaused(pause); e != nil {
			t.Fatal(e)
		}
	}
	toggle(false)
	time.Sleep(150 * time.Millisecond)
	toggle(true)
	n, _, e := o.progress()
	time.Sleep(100 * time.Millisecond)
	if m, _, _ := o.progress(); n != m || n == 0 || e != nil {
		t.Fatal(n, m, e)
	}
	toggle(false)
	time.Sleep(800 * time.Millisecond)
	if m, done, e := o.progress(); !done || m != p.end || e != nil {
		t.Fatal(m, done, e)
	} else {
		t.Log("waveOut", n, m)
	}
}
