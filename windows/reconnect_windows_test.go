package main

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"testing"
	"time"
)

func TestDuetSameName(t *testing.T) {
	rng := rand.New(rand.NewSource(458))
	var obs, hits []strikePoint
	for i := 0; i < 33; i++ {
		p := strikePoint{350*i + rng.Intn(110), rng.Intn(21), 1}
		obs = append(obs, p)
		p.ms += 41000
		hits = append(hits, p)
	}
	a := duetSong{song{name: "测试曲（电脑版）"}, hits}
	b := duetSong{song{name: "测试曲（手机适配版）"}, hits[1:]}
	ctx := context.Background()
	for _, other := range []duetSong{a, b} {
		f, e := fitDuet(ctx, []duetSong{a, other}, obs)
		if e != nil || f.index != 0 {
			t.Errorf("%v %v", f, e)
		}
	}
	if f, e := fitPreferred(ctx, []duetSong{a, a}, obs, 1); e != nil || f.index != 1 {
		t.Fatal("tied selection", f, e)
	}
	b.item.name = "另一首"
	if _, e := fitDuet(ctx, []duetSong{a, b, a}, obs); e == nil {
		t.Fatal("third candidate was hidden")
	}
}
func TestDuetReturnToForeground(t *testing.T) {
	old, prev := ui, home
	defer func() { cancelDuet(); ui, home = old, prev }()
	home = front{}
	ui = app{sideVK: 6, armed: true}
	ctx, cancel := context.WithCancel(context.Background())
	d := &duetSession{game: &gameOut{window: 123, pid: 17}, cancel: cancel, started: time.Now(), results: make(chan duetResult, 1)}
	duet = d
	d.tick(time.Now())
	if ctx.Err() == nil || duet == nil || !ui.armed || duet.game != nil || duet.results != nil || ui.active != nil {
		t.Fatal("did not return to listening standby")
	}
}
func TestDuetLateResultAndRetry(t *testing.T) {
	old, prev := ui, home
	defer func() { cancelDuet(); ui, home = old, prev }()
	home = front{}
	ui = app{sideVK: 6, armed: true}
	now := time.Now()
	d := &duetSession{game: &gameOut{window: 123, pid: 17}}
	duet = d
	release := make(chan struct{})
	d.begin(now, func(ctx context.Context, pid uint32, items []song, p int, c chan time.Time) duetResult {
		<-release
		return duetResult{fit: duetFit{rate: 119}}
	})
	first := d.results
	d.tick(now)
	d.game = &gameOut{window: 123, pid: 17}
	d.begin(now, func(ctx context.Context, pid uint32, items []song, p int, c chan time.Time) duetResult {
		return duetResult{streamFailed: true, err: errors.New("drop")}
	})
	close(release)
	select {
	case <-first:
	case <-time.After(time.Second):
		t.Fatal("lost isolation")
	}
	for i := 0; i < 2; i++ {
		select {
		case r := <-d.results:
			d.results <- r
		case <-time.After(time.Second):
			t.Fatal("no result")
		}
		d.follow(now, false)
		if !d.retry || d.result.fit.rate != 0 {
			t.Fatal("stale candidate")
		}
		if i == 0 {
			if d.failure != "" || d.results != nil {
				t.Fatal("no retry")
			}
			d.results = make(chan duetResult, 1)
			d.results <- duetResult{streamFailed: true, err: errors.New("drop again")}
		} else if d.failure == "" {
			t.Fatal("retry loop")
		}
	}
}
func TestProcessTapReopen(t *testing.T) {
	if os.Getenv("YYQ_TAP") == "" {
		t.Skip()
	}
	pid := uint32(os.Getpid())
	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		_, _, e := listenStream(ctx, pid, sampleRate, make(chan time.Time, 1))
		cancel()
		if !errors.Is(e, context.DeadlineExceeded) {
			t.Fatal(e)
		}
	}
	// A muted lead-in must not consume any of the listening window.
	n := 2 * sampleRate
	samples := make([]int16, n)
	rng := rand.New(rand.NewSource(29))
	for i := sampleRate / 2; i < n; i++ {
		samples[i] = int16(rng.Intn(161) - 80)
	}
	plan := mixPlan{voices: []voice{{end: n, fade: n, samples: samples}}, end: n}
	start := time.Now()
	o, e := openSamples(plan.from(0), false)
	if e != nil {
		t.Fatal(e)
	}
	defer o.Close()
	ch := make(chan time.Time, 1)
	pcm, _, e := listenStream(context.Background(), pid, sampleRate, ch)
	if e != nil {
		t.Fatal(e)
	}
	wait := (<-ch).Sub(start)
	t.Log(wait, len(pcm))
	if wait < 300*time.Millisecond || len(pcm) != sampleRate {
		t.Fatal("silent lead-in")
	}
}
