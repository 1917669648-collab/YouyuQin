package main

import (
	"testing"
	"time"
)

func TestReleasePartial(t *testing.T) {
	calls := 0
	g := &gameOut{inject: func(in []kinput) uintptr {
		calls++
		switch calls {
		case 1:
			eq(t, len(in), 3)
			return 2
		case 2:
			eq(t, len(in), 2)
			return 1
		default:
			eq(t, len(in), 1)
			eq(t, in[0].Flags, uint32(10))
			return 1
		}
	}}
	if g.send("AQW", true) == nil {
		t.Fatal("missed partial input")
	}
	eq(t, g.remaining(), "AQ")
	g.Close()
	eq(t, g.remaining(), "")
	eq(t, calls, 3)
	g.Close()
	eq(t, calls, 3)
}
func TestFailedRelease(t *testing.T) {
	g := &gameOut{inject: func(in []kinput) uintptr { return 0 }}
	g.pressed['Q'] = true
	a := app{active: play(Score{}, g, 100, time.Now())}
	if _, e := a.active.step(time.Now()); e == nil {
		t.Fatal("expected focus loss")
	}
	a.active.stop()
	eq(t, g.remaining(), "Q")
	g.inject = func(in []kinput) uintptr { eq(t, in[0].Flags, uint32(10)); return 1 }
	g.Close()
	eq(t, g.remaining(), "")
}
