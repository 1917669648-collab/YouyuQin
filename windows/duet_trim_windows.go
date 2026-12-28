package main

import (
	"fmt"
	"time"
)

// Keep hit testing and drawing in the same logical coordinates at every DPI.
var trimControls = [...]struct {
	left, width, ms int
	label           string
}{
	{6, 72, 100, "提前100"},
	{83, 65, 20, "提前20"},
	{153, 110, 0, ""},
	{268, 65, -20, "延后20"},
	{338, 72, -100, "延后100"},
}

func (s *gameStrip) height() int {
	if s.owner != nil && s.owner.duet {
		return 80
	}
	return 34
}
func (s *gameStrip) trimHit(x, y int) int {
	if s.owner == nil || !s.owner.duet || !s.owner.pausedAt.IsZero() || y < px(38) || y >= px(75) {
		return 0
	}
	for i, b := range trimControls {
		if x >= px(b.left) && x < px(b.left+b.width) {
			return i + 1
		}
	}
	return 0
}
func phaseLabel(v time.Duration) string {
	if v > 0 {
		return fmt.Sprintf("提前 %d ms", v.Milliseconds())
	}
	if v < 0 {
		return fmt.Sprintf("延后 %d ms", -v.Milliseconds())
	}
	return "时差 0 ms"
}
func (s *gameStrip) paintTrim(c canvas, p palette) {
	paused := !s.owner.pausedAt.IsZero()
	for i, b := range trimControls {
		bg, fg := p.glow, p.hud
		if s.trimButton == i+1 {
			bg = 0xffffff
		}
		if paused {
			bg, fg = p.hud, 0xaaaaaa
		}
		if b.ms == 0 {
			hint := "点击归零"
			if paused {
				hint = "继续后可调"
			} else if s.owner.phase.value(time.Since(s.owner.started)) != s.owner.phase.target {
				hint = "调整中 · 归零"
			}
			c.text(phaseLabel(s.owner.phase.target), b.left, 37, b.width, 20, 13, 0xffffff, 1, 1)
			c.text(hint, b.left, 57, b.width, 18, 11, p.glow, 0, 1)
			continue
		}
		c.fill(b.left, 38, b.width, 37, 7, bg)
		c.text(b.label, b.left, 38, b.width, 37, 13, fg, 1, 1)
	}
}
