package main

import "testing"

func TestSideToggleAndForegroundGuard(t *testing.T) {
	var gate sideGate
	decide := func(down, loaded, game, busy, preview bool) sideCommand {
		return sideDecision(gate.press(down), loaded, game, busy, preview)
	}
	eq(t, decide(true, true, false, false, false), sideIgnore)
	eq(t, decide(true, true, true, false, false), sideIgnore) // held across focus
	eq(t, decide(false, true, true, false, false), sideIgnore)
	eq(t, decide(true, true, true, false, false), sideStart)
	eq(t, decide(true, true, true, true, false), sideIgnore)
	eq(t, decide(false, true, true, true, false), sideIgnore)
	eq(t, decide(true, true, true, true, false), sideStop)
	eq(t, decide(true, true, true, false, false), sideIgnore) // still holding
	eq(t, decide(false, true, true, false, false), sideIgnore)
	eq(t, decide(true, true, true, false, true), sideIgnore)
	eq(t, decide(false, true, true, false, false), sideIgnore)
	eq(t, decide(true, false, true, false, false), sideIgnore)
}
