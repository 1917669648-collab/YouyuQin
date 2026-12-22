package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTitleFilter(t *testing.T) {
	f := front{config: filepath.Join(t.TempDir(), "preferences.json")}
	f.lib.songs = []song{
		{name: "暮春（Vuxa·风物之诗琴）", instrument: "风物之诗琴"},
		{name: "送别(晚风圆号·抒情)", instrument: "晚风圆号"},
		{name: "起风了（钢琴版）", instrument: "风物之诗琴"},
		{name: "夜曲", path: "夜曲-风.json", instrument: "风物之诗琴"},
	}
	f.query = "风"
	eq(t, len(f.matches()), 1)
	eq(t, f.matches()[0], 2)
	f.instrument = "晚风圆号"
	eq(t, len(f.matches()), 0)
	f.query = "送别"
	eq(t, len(f.matches()), 1)
}
func TestGroups(t *testing.T) {
	f := front{config: filepath.Join(t.TempDir(), "preferences.json")}
	f.lib.songs = []song{{name: "春风", instrument: "风物之诗琴", path: "1.json"}, {name: "春风", path: "2.json", instrument: "晚风圆号"}}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(f.loadGroups())
	f.click(likeBase)
	check(f.changeGroup("", "春日", 0))
	check(f.changeGroup("", "演出", 0))
	check(f.changeGroup("演出", "演出", 1))
	check(f.loadGroups())
	if !f.member(liked, 0) || !f.member("春日", 0) || !f.member("演出", 0) || f.member(liked, 1) {
		t.Fatal(f.groups)
	}
	f.groups.current = "演出"
	f.query = "风"
	f.instrument = "晚风圆号"
	eq(t, f.matches()[0], 1)
	eq(t, f.upcoming(false), 1)
	f.instrument = ""
	check(f.changeGroup("演出", "合奏", -1))
	eq(t, f.groups.current, "合奏")
	eq(t, len(f.matches()), 2)
	for _, bad := range []string{"", liked, allSongs, " 合奏 ", strings.Repeat("x", 25)} {
		if f.changeGroup("", bad, 0) == nil {
			t.Fatal(bad)
		}
	}
	check(f.changeGroup("合奏", "合奏", 1))
	eq(t, len(f.matches()), 1)
	check(f.changeGroup("合奏", "", -1))
	eq(t, f.groups.current, "")
	eq(t, len(f.lib.songs), 2)
	check(f.loadGroups())
	if !f.member(liked, 0) || !f.member("春日", 0) || f.member("合奏", 0) {
		t.Fatal("delete")
	}
	f.groups.current = liked
	f.click(likeBase)
	eq(t, len(f.matches()), 0)
	check(os.WriteFile(f.groupPath(), []byte("{"), 0600))
	if f.changeGroup("春日", "春日", 0) == nil || !f.member("春日", 0) {
		t.Fatal("stale write")
	}
	if f.loadGroups() == nil || f.changeGroup("春日", "春日", 0) == nil {
		t.Fatal("corrupt")
	}
	data, e := os.ReadFile(f.groupPath())
	check(e)
	eq(t, string(data), "{")
}
func TestLocalWind(t *testing.T) {
	dir := os.Getenv("YYQ_GROUP_LIBRARY")
	if dir == "" {
		t.Skip()
	}
	f := front{}
	f.lib.dir = dir
	bad := f.lib.scan()
	old := 0
	for _, v := range f.lib.songs {
		if strings.Contains(v.name+" "+v.instrument+" "+filepath.Base(v.path), "风") {
			old++
		}
	}
	f.query = "风"
	m := f.matches()
	t.Log("loaded", len(f.lib.songs), "invalid", bad, "old", old, "now", len(m))
	for _, i := range m {
		t.Log(f.lib.songs[i].name)
	}
	if len(m) == 0 || len(m) >= old {
		t.Fail()
	}
}
