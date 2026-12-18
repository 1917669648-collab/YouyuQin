package main

type sideGate struct{ down bool }

// Record every sample, even outside the game. A held button cannot start a
// song again just because focus changed or the last song finished.
func (g *sideGate) press(down bool) bool {
	edge := down && !g.down
	g.down = down
	return edge
}

type sideCommand uint8

const (
	sideIgnore sideCommand = iota
	sideStart
	sideStop
)

func sideDecision(edge, ready, foreground, gameBusy, previewing bool) sideCommand {
	if !edge || !ready || !foreground || previewing {
		return sideIgnore
	}
	if gameBusy {
		return sideStop
	}
	return sideStart
}
