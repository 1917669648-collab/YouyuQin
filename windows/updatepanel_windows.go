package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	versionID = 700 + iota
	autoID
	channelID
	checkID
	installID
	laterID
	skipID
)

type updatePrefs struct {
	Auto, Test bool
	Last       int64
	Skip       int
}
type updateState struct {
	updatePrefs
	page, running, notify bool
	status, stage         string
	offer                 *updateInfo
}

var updates updateState
var inbox = make(chan func(), 2)

func pollUpdate() {
	select {
	case done := <-inbox:
		done()
		home.invalidate()
	default:
	}
}
func updatePath() string { return filepath.Join(filepath.Dir(home.config), "updates.json") }
func (s *updateState) load() {
	data, e := os.ReadFile(updatePath())
	if e == nil {
		json.Unmarshal(data, &s.updatePrefs)
	}
	if s.Auto && time.Now().Unix()-s.Last >= 86400 {
		s.check(false)
	}
}
func (s *updateState) save() {
	data, _ := json.Marshal(s.updatePrefs)
	if os.WriteFile(updatePath(), data, 0600) != nil {
		s.status = "无法写入更新设置，请检查目录权限"
	}
}
func (s *updateState) discardStage() {
	if s.stage == "" {
		return
	}
	if stageName.MatchString(filepath.Base(s.stage)) && filepath.Dir(s.stage) == filepath.Dir(home.config) {
		for _, name := range []string{"helper.exe", "new.bin", "signed.json"} {
			os.Remove(filepath.Join(s.stage, name))
		}
		os.Remove(s.stage)
	}
	s.stage = ""
}
func (s *updateState) check(manual bool) {
	if s.running {
		return
	}
	s.running = true
	s.status = "正在检查 GitHub…"
	s.offer = nil
	s.notify = false
	s.discardStage()
	test := s.Test
	go func() {
		m, err := findPC(test, fetchUpdate, publicKey)
		inbox <- func() {
			s.running = false
			s.Last = time.Now().Unix()
			if err != nil {
				s.status = err.Error()
			} else if m == nil || !manual && s.Skip == m.Build {
				s.status = "暂无可用更新"
			} else {
				s.offer = m
				s.notify = true
				s.status = "发现新版本 " + m.Version
			}
			s.save()
		}
	}()
}
func (s *updateState) click(id int) {
	if id == versionID {
		s.page = !s.page
		return
	}
	if s.running {
		return
	}
	switch id {
	case autoID:
		s.Auto = !s.Auto
		s.save()
	case channelID:
		s.Test = !s.Test
		s.notify = false
		s.offer = nil
		s.discardStage()
		s.status = "通道已切换，请检查更新"
		s.Last = 0
		s.save()
	case checkID:
		s.check(true)
	case laterID:
		s.notify = false
		s.page = false
	case skipID:
		if s.offer != nil {
			s.Skip = s.offer.Build
			s.notify = false
			s.offer = nil
			s.discardStage()
			s.status = "已跳过，手动检查可再次查看"
			s.save()
		}
	case installID:
		if s.offer == nil || busy() || ui.dirty {
			s.status = "请先停止演奏并保存编辑"
			return
		}
		if s.stage != "" {
			if e := startHelper(s.stage); e != nil {
				s.status = "无法启动更新，请重新下载"
				s.discardStage()
				return
			}
			s.stage = "" // The installer owns this directory now.
			ui.halt("正在更新")
			win("DestroyWindow", ui.win)
			win("DestroyWindow", home.h)
			return
		}
		s.running = true
		s.status = "正在下载并校验…"
		m := s.offer
		go func() {
			dir, e := downloadPC(m)
			inbox <- func() {
				s.running = false
				if e != nil {
					s.status = e.Error()
				} else {
					s.stage = dir
					s.status = "校验通过，确认后重启。只替换 EXE"
				}
			}
		}()
	}
}
func (s *updateState) panel(c canvas, p palette, b buttonFn) {
	c.text("版本与更新", 434, 15, 255, 44, 23, p.ink, 1, 0)
	b(versionID, 804, 21, 122, 32, "返回设置", p.surface, p.accent)
	c.text("幽鱼琴  "+pcVersion+"-"+edition+" · Windows x64", 434, 75, 320, 36, 16, p.ink, 1, 0)
	title := "检查更新"
	if s.running {
		title = "请稍候…"
	}
	b(checkID, 804, 74, 122, 36, title, p.accent, p.on)
	last := "尚未检查"
	if s.Last != 0 {
		last = time.Unix(s.Last, 0).Format("2006-01-02 15:04")
	}
	c.text("上次检查   "+last, 434, 114, 480, 26, 13, p.dim, 0, 0)
	c.fill(434, 152, 492, 1, 0, p.line)
	channel := "正式版"
	if s.Test {
		channel = "含测试版"
	}
	auto := "关闭"
	if s.Auto {
		auto = "开启"
	}
	c.text("更新通道", 434, 166, 240, 35, 15, p.ink, 0, 0)
	b(channelID, 782, 166, 144, 34, channel, p.surface, p.accent)
	c.text("启动时自动检查   ·   每天最多一次", 434, 213, 330, 35, 14, p.ink, 0, 0)
	b(autoID, 782, 213, 144, 34, auto, p.surface, p.accent)
	c.text(s.status, 434, 270, 492, 35, 15, p.accent, 1, 0)
	if m := s.offer; m != nil {
		c.text(fmt.Sprintf("Windows x64   ·   %s    %.1f MB", m.Version, float64(m.Size)/1048576), 434, 312, 492, 30, 14, p.ink, 1, 0)
		notes := []rune(m.Notes)
		for i := 0; i < 4 && len(notes) > 0; i++ {
			n := min(33, len(notes))
			c.text(string(notes[:n]), 434, 348+i*23, 492, 23, 13, p.ink, 0, 0)
			notes = notes[n:]
		}
		label := "下载更新"
		if s.stage != "" {
			label = "安装并重启"
		}
		b(installID, 434, 450, 166, 40, label, p.accent, p.on)
		b(laterID, 612, 450, 143, 40, "稍后", p.surface, p.ink)
		b(skipID, 767, 450, 159, 40, "跳过此版", p.surface, p.ink)
	}
	c.text("仅向 GitHub 请求公开版本和安装包，不上传曲谱或设置。", 434, 516, 492, 25, 13, p.dim, 0, 0)
	c.text("只更新程序，保留曲库、主题、背景和快捷键。", 434, 544, 492, 25, 13, p.dim, 0, 0)
}
