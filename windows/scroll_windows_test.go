package main

import "testing"

func TestOverviewDrag(t *testing.T) {
	isolatedStudio(t, false)
	home.click(studioOpen)
	r := &home.roll
	total := ui.edit.tickFor(ui.score.Length)
	r.span = total / 4
	r.view = total / 4
	send := func(m uint32, x, y int) {
		t.Helper()
		if !home.rollMouse(0, m, 0, uintptr(uint16(px(x+shift)))|uintptr(uint16(px(y+top)))<<16) {
			t.Fatal("event lost", m)
		}
	}
	start := r.view
	send(0x201, 270, 60)
	if r.view != start {
		t.Fatal("thumb jumped on press", r.view, start)
	}
	send(0x200, 310, 61)
	mid := r.view
	send(0x200, 360, 250)
	if mid <= start || r.view <= mid {
		t.Fatal("not following pointer")
	}
	send(0x200, 270, 60)
	if r.view != start {
		t.Fatal("drift")
	}
	send(0x200, -35, 250)
	if r.view != 0 {
		t.Fatal("left")
	}
	send(0x202, 990, 300)
	if r.view != total-r.span || r.drag != 0 || ui.dirty || r.follow {
		t.Fatal("release")
	}
	send(0x201, 480, 60)
	if absRoll(int(r.view+r.span/2-total/2)) > 2 {
		t.Fatal("track click")
	}
	home.rollMouse(0, 0x215, 0, 0)
	if r.drag != 0 || ui.dirty {
		t.Fatal("capture lost")
	}
}

func TestOverviewSizes(t *testing.T) {
	r := rollState{span: 100}
	for _, total := range []int64{1, 100, 101, 1000000} {
		r.view = 0
		x, w, limit := r.overview(total)
		if x != 24 || w < 20 || w > 912 || limit != max(0, total-r.span) {
			t.Fatal(x, w, limit)
		}
		r.view = limit
		x, w, _ = r.overview(total)
		if x+w != 936 {
			t.Fatal("end", x, w)
		}
	}
}
