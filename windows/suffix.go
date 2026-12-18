package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var suffixMS = regexp.MustCompile(`^[0-9]{1,4}$`)

type scoreKey struct {
	index int
	key   byte
}
type sustainAt struct {
	down, up int
	next     uint64
	hasNext  bool
}

// compileSustain takes the annotated composition score and returns a plain
// AutoYuanQin JSON with the exact same onsets and computed release positions.
func compileSustain(src []byte) ([]byte, bool, error) {
	src, normalizeErr := normalize(src)
	if normalizeErr != nil {
		return nil, false, normalizeErr
	}
	if !bytes.ContainsRune(src, '~') {
		return src, false, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimPrefix(src, []byte{239, 187, 191}), &fields); err != nil {
		return nil, false, fmt.Errorf("曲谱 JSON 无效：%w", err)
	}
	var notes string
	_ = json.Unmarshal(fields["notes"], &notes)
	if !strings.Contains(notes, "~") {
		return src, false, nil
	}
	parts := strings.Split(strings.TrimSpace(notes), "|")
	if len(parts) > 150000 {
		return nil, false, fmt.Errorf("按键事件太多")
	}
	added := make(map[scoreKey]int)
	seen := map[byte]bool{}
	for i, tok := range parts {
		plain, suffix, ok := strings.Cut(strings.TrimSpace(tok), "~")
		if !ok {
			continue
		}
		parts[i] = plain
		m := actionPattern.FindStringSubmatch(plain)
		fail := func(message string) ([]byte, bool, error) {
			return nil, false, fmt.Errorf("第 %d 段延音后缀：%s", i+1, message)
		}
		if m == nil || m[1] != "D" || m[2] == "@" {
			return fail("只能加在按下琴键的 D 事件后面")
		}
		specs := strings.Split(suffix, ",")
		for _, spec := range specs {
			k, ms, named := strings.Cut(spec, ":")
			if !named {
				if len(m[2]) != 1 || len(specs) != 1 {
					return fail("和弦需要写出对应的琴键，例如 ~Q:200")
				}
				k = m[2]
				ms = spec
			}
			if len(k) != 1 || !strings.Contains(m[2], k) || !strings.Contains(keys, k) {
				return fail("后缀琴键不在这次按下里")
			}
			if !suffixMS.MatchString(ms) {
				return fail("请输入 1–5000 的整数毫秒数")
			}
			count, _ := strconv.Atoi(ms)
			if count < 1 || count > 5000 {
				return fail("请输入 1–5000 的整数毫秒数")
			}
			id := scoreKey{i, k[0]}
			if _, ok := added[id]; ok {
				return fail("同一个琴键只可写一次")
			}
			added[id] = count
			seen[k[0]] = true
		}
	}
	fields["notes"], _ = json.Marshal(strings.Join(parts, "|"))
	plain, err := json.Marshal(fields)
	if err != nil {
		return nil, false, err
	}
	e, _, err := newFlatEditor(plain)
	if err != nil {
		return nil, false, err
	}
	ts := append([]editToken(nil), e.tokens...)
	pending := make(map[scoreKey]bool, len(added))
	for id := range added {
		pending[id] = true
	}
	for _, key := range []byte(keys) {
		if !seen[key] {
			continue
		}
		var strikes []sustainAt
		idx := -1
		for i, t := range e.tokens {
			if len(t.token) < 2 || t.token[0] == '*' || !strings.ContainsRune(t.token[1:], rune(key)) {
				continue
			}
			if t.token[0] == 'D' {
				if idx >= 0 {
					strikes[idx].hasNext = true
					strikes[idx].next = t.tick
				}
				strikes = append(strikes, sustainAt{down: i, up: -1})
				idx++
			} else if idx >= 0 {
				strikes[idx].up = i
			}
		}
		for _, s := range strikes {
			id := scoreKey{s.down, key}
			ms, ok := added[id]
			if !ok {
				continue
			}
			delete(pending, id)
			if s.up < 0 {
				return nil, false, fmt.Errorf("第 %d 段延音缺少 %c 键的 U 松键事件", s.down+1, key)
			}
			from := e.tokens[s.up].tick
			to := e.tickAfterMS(from, ms)
			if s.hasNext {
				deadline := e.timeAt(s.next) - 30*time.Millisecond
				if e.timeAt(to) > deadline {
					// Keep the original release if there is no room for any extension.
					if e.timeAt(from) >= deadline {
						continue
					}
					to = from + uint64(sort.Search(int(to-from), func(i int) bool { return e.timeAt(from+uint64(i)) > deadline })) - 1
				}
			}
			if to <= from {
				continue
			}
			ts[s.up].token = strings.ReplaceAll(ts[s.up].token, string(key), "")
			ts = append(ts, editToken{to, "U" + string(key)})
		}
	}
	if len(pending) > 0 {
		first := -1
		for id := range pending {
			if first < 0 || id.index < first {
				first = id.index
			}
		}
		return nil, false, fmt.Errorf("第 %d 段延音没有对应的新按下事件", first+1)
	}
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].tick < ts[j].tick })
	flat, err := e.scoreJSON(ts, "")
	if len(flat) > maxBytes {
		return nil, false, fmt.Errorf("展开延音后的曲谱超出 4 MB")
	}
	return flat, true, err
}
