package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type song struct {
	path, name, instrument string
	duration               time.Duration
	sum                    [32]byte
}
type library struct {
	dir   string
	songs []song
}

func describe(path string, b []byte) (song, error) {
	s, e := parse(b)
	return song{path, s.Name, s.Instrument, s.Length, sha256.Sum256(b)}, e
}
func isScore(path string) bool {
	s := strings.ToLower(path)
	return strings.HasSuffix(s, ".json") || strings.HasSuffix(s, ".json.txt")
}
func (lib *library) scan() int {
	lib.songs = nil
	entries, _ := os.ReadDir(lib.dir)
	bad := 0
	for _, d := range entries {
		if !d.Type().IsRegular() || !isScore(d.Name()) {
			continue
		}
		path := filepath.Join(lib.dir, d.Name())
		b, e := readScoreFile(path)
		if e != nil {
			bad++
			continue
		}
		v, e := describe(path, b)
		if e != nil {
			bad++
			continue
		}
		lib.songs = append(lib.songs, v)
	}
	return bad
}

// Only absolute local regular files. A drop never executes the supplied path.
func (lib *library) add(path string) (int, bool, error) {
	fail := errors.New("仅接受本机 曲谱 JSON 文件")
	if !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 || strings.Contains(path[2:], ":") || !isScore(path) {
		return -1, false, fail
	}
	fi, e := os.Lstat(path)
	if e != nil || !fi.Mode().IsRegular() {
		return -1, false, fail
	}
	b, e := readScoreFile(path)
	if e != nil {
		return -1, false, e
	}
	v, e := describe(path, b)
	if e != nil {
		return -1, false, e
	}
	for i, x := range lib.songs {
		if v.sum == x.sum {
			// The library snapshot may predate a deletion or an external edit.
			live, err := readScoreFile(x.path)
			if err != nil || sha256.Sum256(live) != v.sum {
				continue
			}
			return i, false, nil
		}
	}
	if e = os.MkdirAll(lib.dir, 0700); e != nil {
		return -1, false, e
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if strings.HasSuffix(strings.ToLower(base), ".json") {
		base = base[:len(base)-5]
	}
	for i := 1; i <= 9999; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s (%d)", base, i)
		}
		dest := filepath.Join(lib.dir, name+".json")
		f, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(e) {
			continue
		}
		if e != nil {
			return -1, false, errors.New("曲库目录无法写入")
		}
		_, e = f.Write(b)
		cl := f.Close()
		if e != nil || cl != nil {
			_ = os.Remove(dest)
			return -1, false, errors.New("写入曲库失败")
		}
		v.path = dest
		lib.songs = append(lib.songs, v)
		return len(lib.songs) - 1, true, nil
	}
	return -1, false, fail
}

type preferences struct {
	MainRate, StudioRate int
	PreviewTone          string `json:",omitempty"`
	FoldPreview          bool   `json:",omitempty"`
	Background           bool
	Bindings             [6]int
	Order                int
	Theme, Overlay       int `json:"-"`
	MainSkin, MiniSkin   string
	Selected             string
}

func (p preferences) skin() int {
	if p.Overlay > 0 {
		return p.Overlay - 1
	}
	return p.Theme
}
func (p *preferences) load(path string) {
	b, e := os.ReadFile(path)
	if e != nil || json.Unmarshal(b, p) != nil {
		*p = preferences{MainSkin: qizhiName}
	}
	var old struct{ Bindings []int }
	if json.Unmarshal(b, &old) == nil && len(old.Bindings) == 5 {
		p.Bindings[5] = 'K'
		for _, k := range old.Bindings {
			if k == 'K' {
				p.Bindings[5] = 0
			}
		}
	}
	if p.Order < 0 || p.Order >= len(orders) {
		p.Order = 0
	}
	p.Theme = max(0, skinIndex(p.MainSkin))
	p.Overlay = 1 + skinIndex(p.MiniSkin)
}
func (p preferences) save(path string) error {
	p.MainSkin = themes[p.Theme]
	p.MiniSkin = ""
	if p.Overlay > 0 {
		p.MiniSkin = themes[p.Overlay-1]
	}
	b, _ := json.Marshal(p)
	tmp, e := os.CreateTemp(filepath.Dir(path), "theme-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(b)
	cl := tmp.Close()
	if e != nil {
		return e
	}
	if cl != nil {
		return cl
	}
	return os.Rename(tmp.Name(), path)
}
