package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

type skinFile struct {
	Name      string
	Main, HUD map[string]string
}

func parseSkin(b []byte) (string, palette, bool) {
	var spec skinFile
	if json.Unmarshal(bytes.TrimPrefix(b, []byte{239, 187, 191}), &spec) != nil || strings.TrimSpace(spec.Name) == "" || utf8.RuneCountInString(spec.Name) > 4 || strings.ContainsAny(spec.Name, "\r\n\t&\x00") {
		return "", palette{}, false
	}
	var p palette
	values := []string{"paper", "ink", "dim", "line", "surface", "selected", "accent", "on", "wash", "glow"}
	for i, out := range []*int{&p.paper, &p.ink, &p.dim, &p.line, &p.surface, &p.selected, &p.accent, &p.on, &p.hud, &p.glow} {
		colors := spec.Main
		if i >= 8 {
			colors = spec.HUD
		}
		s := colors[values[i]]
		if len(s) != 7 || s[0] != '#' {
			return "", palette{}, false
		}
		n, e := strconv.ParseUint(s[1:], 16, 24)
		if e != nil {
			return "", palette{}, false
		}
		*out = int(n)
	}
	if p.hud == 0 {
		p.hud = 1
	}
	return spec.Name, p, true
}
func loadSkins(root string) {
	list, _ := os.ReadDir(root)
	for _, v := range list {
		if !v.Type().IsRegular() || !strings.EqualFold(filepath.Ext(v.Name()), ".json") {
			continue
		}
		b, e := readScoreFile(filepath.Join(root, v.Name()))
		if e != nil {
			continue
		}
		name, p, ok := parseSkin(b)
		if !ok || skinIndex(name) >= 0 || name == "同步" {
			continue
		}
		themes = append(themes, name)
		hudThemes = append(hudThemes, name)
		skins = append(skins, p)
	}
}
func skinIndex(name string) int {
	if name == "青夜" {
		name = "晴岚"
	}
	for i, n := range themes {
		if name == n {
			return i
		}
	}
	return -1
}
