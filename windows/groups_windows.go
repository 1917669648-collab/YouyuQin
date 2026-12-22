package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

const (
	groupID    = 39
	assignID   = 59
	likeBase   = 1000000
	assignBase = 2000000
	liked      = "喜欢"
	allSongs   = "全部分组"
)

// Paths are relative to scores, so moving the entire application keeps the groups.
type songGroups map[string]map[string]bool
type groupState struct {
	entries  songGroups
	current  string
	target   int
	original []byte
	blocked  bool
}

func (f *front) groupPath() string { return filepath.Join(filepath.Dir(f.config), "groups.json") }
func (f *front) loadGroups() error {
	data, err := os.ReadFile(f.groupPath())
	g := songGroups{}
	if !os.IsNotExist(err) && (err != nil || json.Unmarshal(data, &g) != nil || g == nil) {
		f.groups.blocked = true
		return errors.New("分组读取失败，已保护原 groups.json，请检查后重启")
	}
	for name, set := range g {
		if name == "" || name == allSongs || name != strings.TrimSpace(name) || strings.ContainsAny(name, "\r\n\t") || set == nil {
			f.groups.blocked = true
			return errors.New("分组格式异常，已保护原 groups.json")
		}
	}
	f.groups = groupState{entries: g, original: data}
	return nil
}
func (f *front) saveGroups(g songGroups) error {
	path := f.groupPath()
	// Serialize concurrent players, then check that the last loaded file is still current.
	lock, e := syscall.UTF16PtrFromString(path + ".lock")
	if e != nil {
		return e
	}
	const temporary, deleteOnClose = 0x100, 0x04000000
	h, e := syscall.CreateFile(lock, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, temporary|deleteOnClose, 0)
	if e != nil {
		return errors.New("分组文件正在使用或目录不可写，请稍后重试")
	}
	defer syscall.CloseHandle(h)
	old, err := os.ReadFile(path)
	if f.groups.blocked || (err != nil && !os.IsNotExist(err)) || !bytes.Equal(old, f.groups.original) {
		return errors.New("分组文件已变化或无法读取，请检查 groups.json 并重启")
	}
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "groups-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	f.groups.entries = g
	f.groups.original = data
	return nil
}
func (v song) groupKey() string { return filepath.Base(v.path) }
func (f *front) member(name string, i int) bool {
	return f.groups.entries[name][f.lib.songs[i].groupKey()]
}
func (f *front) changeGroup(old, name string, index int) error {
	name = strings.TrimSpace(name)
	g := make(songGroups)
	for key, set := range f.groups.entries {
		g[key] = set
	}
	current := f.groups.current
	if old == "" || old != name {
		if old == liked {
			return errors.New("不能修改内置分组")
		}
		if (name == "" && old == "") || name == allSongs || name == liked || utf8.RuneCountInString(name) > 24 || strings.ContainsAny(name, "\r\n\t") {
			return errors.New("请输入 1 至 24 字的自定义组名")
		}
		for key := range g {
			if key != old && strings.EqualFold(key, name) {
				return errors.New("已有同名分组")
			}
		}
		if old != "" {
			if _, ok := g[old]; !ok {
				return errors.New("找不到该分组")
			}
			if current == old {
				current = name
			}
		}
		if name != "" {
			g[name] = g[old]
			if g[name] == nil {
				g[name] = map[string]bool{}
			}
		}
		if old != "" {
			delete(g, old)
		}
	}
	if index >= 0 {
		if index >= len(f.lib.songs) || name == "" {
			return errors.New("请重新选择歌曲")
		}
		set := make(map[string]bool)
		for k, v := range g[name] {
			set[k] = v
		}
		k := f.lib.songs[index].groupKey()
		if set[k] {
			delete(set, k)
		} else {
			set[k] = true
		}
		g[name] = set
	}
	if err := f.saveGroups(g); err != nil {
		return err
	}
	f.groups.current = current
	f.page = min(f.page, max(0, (len(f.matches())-1)/rows))
	if f == &home && !busy() {
		msg := "已新建分组「" + name + "」"
		switch {
		case index >= 0:
			verb := "已加入"
			if !f.member(name, index) {
				verb = "已移出"
			}
			msg = verb + "「" + name + "」 · " + songTitle(f.lib.songs[index])
		case name == "":
			msg = "已删除分组，曲谱文件已保留"
		case old != "":
			msg = "分组已更名为「" + name + "」"
		}
		ui.state(msg)
	}
	return nil
}
func (f *front) groupNames() []string {
	var names []string
	for k := range f.groups.entries {
		if k != liked {
			names = append(names, k)
		}
	}
	slices.Sort(names)
	return names
}
func (f *front) groupOptions() ([]string, int, int, int) {
	names := f.groupNames()
	if f.popup == assignID {
		labels := []string{"＋ 新建并加入"}
		for _, k := range append([]string{liked}, names...) {
			prefix := "＋ "
			if f.member(k, f.groups.target) {
				prefix = "✓ "
			}
			labels = append(labels, prefix+k)
		}
		return labels, -1, 680, 92
	}
	labels := []string{allSongs, liked, "＋ 新建分组"}
	cur := 0
	if f.groups.current == liked {
		cur = 1
	}
	if f.groups.current != "" && f.groups.current != liked {
		labels = append(labels, "重命名当前组", "删除当前组")
		cur = len(labels) + slices.Index(names, f.groups.current)
	}
	return append(labels, names...), cur, 476, 92
}
func (f *front) groupResult(err error) {
	if err != nil {
		win("MessageBoxW", f.h, uintptr(unsafe.Pointer(u(err.Error()))), uintptr(unsafe.Pointer(u("分组未保存"))), 0x30)
	}
}
func (f *front) groupSelect(kind, i int, labels []string) {
	if kind == assignID {
		if i == 0 {
			if name, ok := groupPrompt(f.h, "新建分组并加入这首歌", ""); ok {
				f.groupResult(f.changeGroup("", name, f.groups.target))
			}
		} else {
			name := append([]string{liked}, f.groupNames()...)[i-1]
			f.groupResult(f.changeGroup(name, name, f.groups.target))
		}
		return
	}
	old := f.groups.current
	switch {
	case i == 0:
		f.groups.current = ""
	case i == 1:
		f.groups.current = liked
	case i == 2:
		if name, ok := groupPrompt(f.h, "新建分组", ""); ok {
			f.groupResult(f.changeGroup("", name, -1))
		}
		return
	case old != "" && old != liked && i == 3:
		if name, ok := groupPrompt(f.h, "重命名分组", old); ok {
			if strings.TrimSpace(name) == "" {
				f.groupResult(errors.New("组名不能为空"))
				return
			}
			f.groupResult(f.changeGroup(old, name, -1))
		}
		return
	case old != "" && old != liked && i == 4:
		msg := fmt.Sprintf("删除分组「%s」？曲谱文件和其他分组都将保留。", old)
		if win("MessageBoxW", f.h, uintptr(unsafe.Pointer(u(msg))), uintptr(unsafe.Pointer(u("删除分组"))), 0x124) == 6 {
			f.groupResult(f.changeGroup(old, "", -1))
		}
		return
	default:
		f.groups.current = labels[i]
	}
	f.page = 0
}

// Remove instrument annotations even when they follow the artist in a title.
// Keep ordinary parentheses such as song subtitles intact.
func songTitle(v song) string {
	s := v.name
	for _, pair := range [][2]string{{"（", "）"}, {"(", ")"}, {"【", "】"}, {"[", "]"}} {
		for pos := 0; pos < len(s); {
			a := strings.Index(s[pos:], pair[0])
			if a < 0 {
				break
			}
			a += pos
			start := a + len(pair[0])
			z := strings.Index(s[start:], pair[1])
			if z < 0 {
				break
			}
			z += start
			info := s[start:z]
			pos = z + len(pair[1])
			for _, instrument := range []string{"风物之诗琴", "镜花之琴", "老旧的诗琴", "晚风圆号", "悠可琴", "余音", "跃律琴", "谐律键琴", "沃雅妮莎"} {
				if strings.Contains(info, instrument) {
					s = s[:a] + s[pos:]
					pos = a
					break
				}
			}
		}
	}
	if strings.TrimSpace(s) == "" {
		return v.name
	}
	return strings.TrimSpace(s)
}
