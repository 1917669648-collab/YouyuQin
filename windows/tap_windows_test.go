package main

import (
	"context"
	"math/rand"
	"os"
	"testing"
	"time"
)

func TestProcessTap(t *testing.T) {
	if os.Getenv("YYQ_TAP") == "" {
		t.Skip()
	}
	// Very low level non-musical probe, only this test process.
	n := sampleRate * 13
	samples := make([]int16, n)
	rng := rand.New(rand.NewSource(42))
	for i := range samples {
		if i/sampleRate%2 == 0 {
			samples[i] = int16(rng.Intn(81) - 40)
		}
	}
	plan := mixPlan{voices: []voice{{end: n, fade: n, samples: samples}}, end: n}
	o, e := openSamples(plan.from(0), false)
	if e != nil {
		t.Fatal(e)
	}
	defer o.Close()
	now := time.Now()
	x, end, e := listenProcess(context.Background(), uint32(os.Getpid()), sampleRate*12)
	if e != nil {
		t.Fatal(e)
	}
	t.Log(len(x), end.Sub(now))
	for j := 0; j < 12; j++ {
		var level int
		for _, v := range x[j*sampleRate+sampleRate/4 : j*sampleRate+sampleRate/2] {
			level += absMS(int(v))
		}
		t.Log(j, level)
		if (j%2 == 0) != (level > 12000) {
			t.Fatal("unexpected signal")
		}
	}
}
