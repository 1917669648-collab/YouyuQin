package main

import (
	"fmt"
	"sort"
	"time"
)

// Times are rounded as in Android Plan.parse. Only polyphony is a hard limit.
type touchRisk struct {
	source *editor
	speed  int
	marks  map[int64]string
	ticks  []int64
}

func scanTouch(e *editor, notes []rollNote, speed int) touchRisk {
	r := touchRisk{source: e, speed: speed, marks: map[int64]string{}}
	rate := []int64{100, 75, 100, 125}[speed]
	ms := func(t int64) int64 { return (int64(e.atTick(t))*100 + rate*500000) / (rate * 1000000) }
	ends := map[byte]int64{}
	var last int64 = -1000
	chain := 0
	for i := 0; i < len(notes); {
		t := notes[i].start
		at := ms(t)
		j := i
		for j < len(notes) && ms(notes[j].start) == at {
			j++
		}
		live := 0
		for _, end := range ends {
			if end > at {
				live++
			}
		}
		if live == 0 {
			chain = 0
		}
		chain += j - i
		msg := ""
		if at-last < 30 {
			msg = "连续起音不足 30 ms，调度可能吃紧"
		}
		if chain > 10 {
			msg = "连续延音链超过 10 次触控，手机可能缩短延音"
			chain = j - i
		}
		for _, n := range notes[i:j] {
			if end, ok := ends[n.key]; ok && at-end < 30 {
				msg = fmt.Sprintf("%c 重弹间隔不足 30 ms，检查延音", n.key)
			}
			ends[n.key] = max(at+1, ms(n.end))
		}
		if live+j-i > 10 {
			msg = fmt.Sprintf("同时需要 %d 个触点，手机上限 10，请拆分和弦或缩短延音", live+j-i)
		}
		if msg != "" {
			r.marks[t] = msg
			r.ticks = append(r.ticks, t)
		}
		last = at
		i = j
	}
	return r
}
func (r touchRisk) hint(view, span int64) string {
	if len(r.ticks) == 0 {
		return "手机检查 · 未发现常见风险，实际调度以手机为准"
	}
	i := sort.Search(len(r.ticks), func(i int) bool { return r.ticks[i] >= view })
	if i == len(r.ticks) {
		i = 0
	}
	t := r.ticks[i]
	where := "本屏"
	if t < view || t >= view+span {
		where = "其他位置"
	}
	return fmt.Sprintf("%s %s   %s   ·   标红仅提示，不修改曲谱", where, rollTime(time.Duration(r.source.atTick(t))), r.marks[t])
}
