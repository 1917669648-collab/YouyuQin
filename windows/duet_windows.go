package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"time"
)

const duetVersion = "共鸣 0.5 测试版"
const resonanceID = 11500000
const singleDuetID = resonanceID + 1
const duetLead = 300 * time.Millisecond

type duetEvidence struct {
	obs []strikePoint
	end time.Time
}
type duetResult struct {
	evidence     *duetEvidence
	fit          duetFit
	item         song
	index        int
	end          time.Time
	err          error
	streamFailed bool
	lastAttack   time.Duration
}

func (r duetResult) position(now time.Time) time.Duration {
	return time.Duration(r.fit.offset)*time.Millisecond + (now.Sub(r.end)+hearMS*time.Millisecond)*time.Duration(r.fit.rate)/100
}
func (r duetResult) entry(s Score, now time.Time) (time.Duration, time.Time, error) {
	pos := r.position(now)
	if now.Before(r.end) || r.fit.rate < 70 || r.fit.rate > 130 {
		return 0, time.Time{}, errors.New("识别已过期")
	}
	i := sort.Search(len(s.Events), func(i int) bool { return s.Events[i].At >= pos+duetLead*time.Duration(r.fit.rate)/100 })
	for _, e := range s.Events[i:] {
		if !e.Down {
			continue
		}
		wait := (e.At - pos) * 100 / time.Duration(r.fit.rate)
		if s.Length-e.At >= time.Second {
			return e.At, now.Add(wait), nil
		}
	}
	return 0, time.Time{}, errors.New("已到曲尾，没有可加入的起音")
}

type duetTarget struct {
	index int
	item  song
}
type duetSession struct {
	prior                          *duetEvidence
	only                           *duetTarget
	cancel                         context.CancelFunc
	game                           *gameOut
	deadline, started, join, shown time.Time
	results                        chan duetResult
	audioStart                     chan time.Time
	resumePID                      uint32
	retry                          bool
	result                         duetResult
	at                             time.Duration
	failure                        string
}

var duet *duetSession

func cancelDuet() {
	if duet != nil {
		duet.cancel()
		duet = nil
	}
}
func startDuet(single bool) {
	if duet != nil {
		ui.cancelStart("已取消共鸣")
		return
	}
	if busy() || ui.dirty || home.dragging {
		ui.state("请先停止播放并保存修改")
		return
	}
	if len(ui.score.Events) == 0 || len(home.lib.songs) == 0 {
		ui.state("请先选择一首曲谱")
		return
	}
	if ui.sideVK == 0 {
		ui.state("请先设置启停键，用于确认合奏")
		return
	}
	var only *duetTarget
	if single {
		i := home.selected
		if i < 0 || i >= len(home.lib.songs) {
			ui.state("请先选择曲库中的曲谱")
			return
		}
		only = &duetTarget{i, home.lib.songs[i]}
	}
	duet = &duetSession{only: only, cancel: func() {}, deadline: time.Now().Add(15 * time.Second)}
	hud.output = nil
	ui.armed = true
	ui.buttons()
	if only != nil {
		ui.state("15 秒内切回原神 · 只识别 " + only.item.name)
	} else {
		ui.state("全库共鸣 · 15 秒内切到原神乐器界面")
	}
}

func analyzeGame(prior *duetEvidence, ctx context.Context, pid uint32, items []song, preferred int, started chan time.Time) duetResult {
	pcm, end, err := listenStream(ctx, pid, hearMS*sampleRate/1000, started)
	if err != nil {
		return duetResult{err: err, streamFailed: true}
	}
	obs := hearNotes(pcm)
	lib := make([]duetSong, len(items))
	for i, v := range items {
		if ctx.Err() != nil {
			return duetResult{err: ctx.Err()}
		}
		data, e := readScoreFile(v.path)
		if e != nil || sha256.Sum256(data) != v.sum {
			continue
		}
		s, e := parse(data)
		if e == nil {
			lib[i] = duetSong{v, indexSong(s)}
		}
	}
	var history []strikePoint
	gap := 0
	if prior != nil {
		history = prior.obs
		gap = int(end.Sub(prior.end).Milliseconds())
	}
	fit, e := fitSequence(ctx, lib, obs, preferred, history, gap)
	if prior == nil && (errors.Is(e, errDuetConflict) || errors.Is(e, errDuetRepeat)) {
		return duetResult{err: e, evidence: &duetEvidence{obs, end}}
	}
	if e != nil {
		return duetResult{err: e}
	}
	item := items[fit.index]
	hits := lib[fit.index].hits
	for j := len(hits) - 1; j >= 0; j-- {
		at := time.Duration(hits[j].ms) * time.Millisecond
		if item.duration-at >= time.Second {
			return duetResult{fit: fit, item: item, index: fit.index, end: end, lastAttack: at}
		}
	}
	return duetResult{err: errors.New("曲尾没有可加入的起音")}
}
func (d *duetSession) fail(reason string) {
	d.cancel()
	d.prior = nil
	d.failure = reason
	ui.state("共鸣 · " + reason)
}
func (d *duetSession) message() string {
	title := "全库共鸣"
	if d.only != nil {
		title = "单曲共鸣 · " + d.only.item.name
	}
	hint := "只听游戏声音 · 不发键"
	if d.prior != nil {
		hint = "首段有歧义 · 正在核对第二段"
	}
	if d.failure != "" {
		hint = "按 " + keyLabel(int(ui.sideVK)) + " 重新聆听 · 切出结束"
	} else if d.result.fit.rate > 0 {
		title = "共鸣 · " + d.result.item.name
		hint = "按 " + keyLabel(int(ui.sideVK)) + " 加入 · 再按停止"
		if k := home.prefs.Bindings[5]; k != 0 {
			hint = "按 " + keyLabel(int(ui.sideVK)) + " 加入 · " + keyLabel(k) + " 重听"
		}
		if !d.join.IsZero() {
			hint = "按启停键取消"
		}
	}
	return "  " + title + "\r\n  " + ui.last + "\r\n  " + hint
}
func (d *duetSession) tick(now time.Time) {
	pressed := ui.sideEdge.press(mouseDown(ui.sideVK)) && !modifiedKey()
	again := false
	if key := home.prefs.Bindings[5]; key != 0 {
		again = home.nextEdge.press(mouseDown(uintptr(key))) && !modifiedKey()
	}
	if home.editing || home.popup != 0 || home.settings || home.h != 0 && win("IsWindowEnabled", home.h) == 0 {
		ui.cancelStart("共鸣已取消")
		return
	}
	if d.game == nil {
		if now.After(d.deadline) {
			ui.cancelStart("共鸣等待超时")
			return
		}
		w, pid, e := target()
		if e != nil {
			if e == lower {
				ui.cancelStart(e.Error())
			}
			return
		}
		if d.resumePID != 0 && pid != d.resumePID {
			ui.cancelStart("游戏进程已变化，请重新共鸣")
			return
		}
		d.game = &gameOut{window: w, pid: pid}
		d.started = now
		ui.state("等待游戏声音恢复…")
		return
	}
	if !d.game.Ready() {
		if d.failure == "" && d.join.IsZero() && d.game.pid != 0 {
			pid := d.game.pid
			d.cancel()
			*d = duetSession{only: d.only, cancel: func() {}, resumePID: pid, deadline: now.Add(15 * time.Second)}
			ui.state("共鸣已暂停 · 15 秒内切回原神重新听")
			return
		}
		reason := "切出游戏，共鸣取消"
		if d.failure != "" {
			reason = d.failure
		}
		ui.cancelStart(reason)
		return
	}
	if d.failure != "" {
		if pressed {
			d.relisten(now)
		}
		return
	}
	if again && d.join.IsZero() && d.result.fit.rate != 0 {
		d.relisten(now)
		return
	}
	if d.results == nil && d.failure == "" {
		if pressed {
			d.fail("已取消识别")
			return
		}
		if now.Sub(d.started) < 600*time.Millisecond {
			return
		}
		prior := d.prior
		d.begin(now, func(ctx context.Context, pid uint32, items []song, preferred int, started chan time.Time) duetResult {
			return analyzeGame(prior, ctx, pid, items, preferred, started)
		})
		return
	}
	d.follow(now, pressed)
}

func (d *duetSession) relisten(now time.Time) {
	d.cancel()
	*d = duetSession{only: d.only, game: d.game, cancel: func() {}, started: now}
	ui.state("准备重新聆听 · 不会自动加入")
}

// Each capture owns its channels. A late result after Alt-Tab can
// never land in the next capture, even if the old worker is still exiting.
func (d *duetSession) begin(now time.Time, read func(context.Context, uint32, []song, int, chan time.Time) duetResult) {
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Second)
	results, started := make(chan duetResult, 1), make(chan time.Time, 1)
	d.cancel = cancel
	d.results, d.audioStart = results, started
	d.started = now
	pid, preferred := d.game.pid, home.selected
	only := d.only
	var items []song
	if only != nil {
		items = []song{only.item}
		preferred = 0
	} else {
		items = append([]song(nil), home.lib.songs...)
	}
	go func() {
		r := read(ctx, pid, items, preferred, started)
		if only != nil && r.err == nil {
			r.index = only.index
			r.fit.index = only.index
		}
		results <- r
	}()
}
func (d *duetSession) follow(now time.Time, pressed bool) {
	if d.failure != "" {
		return
	}
	if !d.join.IsZero() {
		if pressed {
			d.fail("已取消加入")
			return
		}
		if now.Before(d.join) {
			ui.state(fmt.Sprintf("将在 %s 切入 · 还剩 %.1f 秒", fmtDur(d.at), d.join.Sub(now).Seconds()))
			return
		}
		if now.Sub(d.join) > 60*time.Millisecond {
			d.fail("错过切入点")
			return
		}
		p := play(ui.score, d.game, d.result.fit.rate, d.join)
		p.duet = true
		p.offset = d.at
		p.idx = sort.Search(len(p.score.Events), func(i int) bool { return p.score.Events[i].At >= d.at })
		if !d.game.Ready() || time.Since(d.join) > 60*time.Millisecond {
			d.fail("错过切入点")
			return
		}
		cancelDuet()
		ui.armed = false
		ui.cue = 0
		ui.speed = p.speed
		ui.mode = "游戏演奏"
		hud.output = d.game
		ui.active = p
		ui.buttons()
		return
	}
	if d.result.fit.rate == 0 {
		if pressed {
			d.fail("已取消识别")
			return
		}
		select {
		case r := <-d.results:
			d.cancel()
			if r.streamFailed && !d.retry {
				d.prior = nil
				d.retry = true
				d.results = nil
				d.audioStart = nil
				d.started = now
				ui.state("游戏音频未就绪 · 正在重新连接")
				return
			}
			if r.evidence != nil && d.prior == nil {
				d.prior = r.evidence
				d.results = nil
				d.audioStart = nil
				d.started = now
				ui.state("段落相似 · 再听 12 秒核对")
				return
			}
			d.prior = nil
			if r.err != nil {
				d.fail(r.err.Error())
				return
			}
			d.result = r
			d.shown = now
		default:
			if d.audioStart != nil {
				select {
				case d.started = <-d.audioStart:
					d.audioStart = nil
				default:
					if now.Sub(d.started) > 24*time.Second {
						d.fail("游戏音频连接超时")
					} else {
						ui.state("等待游戏声音 · 请确认游戏未静音")
					}
					return
				}
			}
			secs := int(now.Sub(d.started) / time.Second)
			if secs >= 20 {
				d.fail("识别超时")
			} else if secs >= 12 {
				ui.state("正在比对本地曲库…")
			} else {
				ui.state(fmt.Sprintf("聆听中 · %d / 12 秒", secs))
			}
			return
		}
	}
	r := d.result
	pos := r.position(now)
	if r.lastAttack > 0 && pos+duetLead*time.Duration(r.fit.rate)/100 > r.lastAttack {
		d.fail("已到曲尾，没有可加入的起音")
		return
	}
	ui.state(fmt.Sprintf("预计 %s / %s · %.2f×", fmtDur(pos), fmtDur(r.item.duration), float64(r.fit.rate)/100))
	if !pressed || now.Sub(d.shown) < 300*time.Millisecond {
		return
	}
	if ui.dirty || r.index >= len(home.lib.songs) || home.lib.songs[r.index] != r.item {
		d.fail("曲库已变化")
		return
	}
	data, e := readScoreFile(r.item.path)
	if e != nil || sha256.Sum256(data) != r.item.sum {
		d.fail("曲谱已变化")
		return
	}
	ed, s, e := newEditor(data)
	if e != nil {
		d.fail("无法读取曲谱")
		return
	}
	at, join, e := r.entry(s, time.Now())
	if e != nil {
		d.fail(e.Error())
		return
	}
	d.at = at
	d.join = join
	ui.edit = ed
	ui.updateScore(s)
	ui.refreshSpans(0)
	home.selected = r.index
	home.page = home.resultPage(r.index)
	home.prefs.Selected = filepath.Base(r.item.path)
	ui.state(fmt.Sprintf("准备切入 %s · %.2f×", fmtDur(at), float64(r.fit.rate)/100))
}
