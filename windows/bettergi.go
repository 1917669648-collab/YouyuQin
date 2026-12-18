package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Convert notation into the existing editor's time line. No script code is run.
type hit struct {
	at   float64
	key  string
	down bool
}
type timeline struct {
	hits []hit
	pos  float64
	warn bool
}

func validGroup(k string) bool {
	if k == "@" {
		return true
	}
	if k == "" || len(k) > 21 {
		return false
	}
	for i := range k {
		if strings.IndexByte(keys, k[i]) < 0 {
			return false
		}
	}
	return true
}
func (t *timeline) strike(k string, a, d float64) {
	if k == "@" || k == "0" {
		return
	}
	t.hits = append(t.hits, hit{a, k, true}, hit{a + d, k, false})
}

var yuanToken = regexp.MustCompile(`^(?:\(([A-Z0-9]*)\)|([A-Z0-9@%]))\[([0-9]+(?:\.[0-9]+)?|[&^])(?:-([*#%36]|[0-9]+\.[36$]))?\]`)

type yNote struct {
	k, mod  string
	d, beat float64
}

func (t *timeline) yuan(notes, ts string, bpm float64) error {
	unit := 4
	if ts != "" {
		_, x, ok := strings.Cut(ts, "/")
		v, e := strconv.Atoi(x)
		if !ok || e != nil || v < 1 || v > 128 {
			return fmt.Errorf("拍号格式错误")
		}
		unit = v
	}
	clean := strings.ToUpper(strings.NewReplacer("|", "", " ", "", "\n", "", "\t", "", "\r", "").Replace(notes))
	var seq []yNote
	for clean != "" {
		m := yuanToken.FindStringSubmatch(clean)
		if m == nil || len(seq) >= 150000 {
			return fmt.Errorf("原琴谱第 %d 个音符格式错误", len(seq)+1)
		}
		clean = clean[len(m[0]):]
		k := m[1] + m[2]
		if k == "" || strings.ContainsAny(k, "0123456789") {
			t.warn = true
			k = strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' {
					return -1
				}
				return r
			}, k)
			if k == "" {
				k = "@"
			}
		}
		mod := m[4]
		v, _ := strconv.ParseFloat(m[3], 64)
		if k == "%" || mod == "%" {
			if v < 1 || v > 2000 {
				return fmt.Errorf("变速超出范围")
			}
			bpm = v
			continue
		}
		if !validGroup(k) {
			return fmt.Errorf("非琴键 %s", k)
		}
		beat := 60 / bpm
		if m[3] == "^" || m[3] == "&" {
			seq = append(seq, yNote{k, m[3], 0, beat})
			continue
		}
		if v <= 0 || v > 100000 {
			return fmt.Errorf("音值无效")
		}
		d := beat * float64(unit) / v
		switch mod {
		case "*":
			d *= 1.5
		case "#":
			d = beat / 16
		case "3", "6":
			d /= float64(mod[0] - '0')
		}
		seq = append(seq, yNote{k, mod, d, beat})
	}
	for i := 0; i < len(seq); {
		if !strings.Contains(seq[i].mod, ".") {
			i++
			continue
		}
		j := i
		total := 0.0
		for ; j < len(seq); j++ {
			den, mark, ok := strings.Cut(seq[j].mod, ".")
			n, _ := strconv.Atoi(den)
			if !ok || n <= 0 {
				return fmt.Errorf("第 %d 个连音组格式错误", i+1)
			}
			total += 1 / float64(n)
			if mark == "$" {
				break
			}
		}
		if j == len(seq) {
			return fmt.Errorf("连音组缺少 .$ 结束标志")
		}
		dur := seq[j].d
		for ; i <= j; i++ {
			den, _, _ := strings.Cut(seq[i].mod, ".")
			n, _ := strconv.Atoi(den)
			seq[i].d = dur / float64(n) / total
		}
	}
	for i, x := range seq {
		if x.mod == "^" || x.mod == "&" {
			t.hits = append(t.hits, hit{t.pos, x.k, x.mod == "^"})
			continue
		}
		if x.mod != "#" {
			grace := 0.0
			for j := i + 1; j < len(seq) && seq[j].mod == "#"; j++ {
				grace += seq[j].d
			}
			if grace < x.d {
				x.d -= grace
			}
		}
		t.strike(x.k, t.pos, x.d)
		t.pos += x.d
	}
	return nil
}

type kbNode struct {
	op   byte
	list []kbNode
	mult int
}

func readKeyGroup(s string, i *int, end byte, depth int) ([]kbNode, error) {
	if depth > 24 {
		return nil, fmt.Errorf("键盘谱嵌套太深")
	}
	var out []kbNode
	for *i < len(s) {
		ch := s[*i]
		*i++
		if ch == end && end != 0 {
			return out, nil
		}
		if strings.IndexByte("/>\r\n\t|", ch) >= 0 {
			continue
		}
		if ch == '-' {
			if len(out) == 0 {
				return nil, fmt.Errorf("延长线缺少前音")
			}
			out[len(out)-1].mult++
			continue
		}
		if ch == ' ' {
			ch = '0'
		}
		node := kbNode{op: ch, mult: 1}
		if at := strings.IndexByte("([{", ch); at >= 0 {
			group, e := readKeyGroup(s, i, ")]}"[at], depth+1)
			if e != nil {
				return nil, e
			}
			if len(group) == 0 {
				return nil, fmt.Errorf("空音组")
			}
			node.list = group
		} else if ch != '0' && strings.IndexByte(keys, ch) < 0 {
			return nil, fmt.Errorf("键盘谱第 %d 位无效", *i)
		}
		out = append(out, node)
	}
	if end != 0 {
		return nil, fmt.Errorf("键盘谱括号未闭合")
	}
	return out, nil
}
func (t *timeline) key(n kbNode, a, d float64) {
	if n.op == '0' {
		return
	}
	if len(n.list) == 0 {
		t.strike(string(n.op), a, d)
		return
	}
	if n.op == '[' {
		parts := 0
		for _, v := range n.list {
			parts += v.mult
		}
		for _, v := range n.list {
			span := d * float64(v.mult) / float64(parts)
			t.key(v, a, span)
			a += span
		}
	} else {
		for _, v := range n.list {
			t.key(v, a, d)
		}
	}
}
func (t *timeline) keyboard(s string, bpm float64) error {
	if len(s) > 300000 {
		return fmt.Errorf("键盘谱过长")
	}
	i := 0
	items, e := readKeyGroup(strings.ToUpper(s), &i, 0, 0)
	if e != nil {
		return e
	}
	for _, n := range items {
		d := 60 * float64(n.mult) / bpm
		t.key(n, t.pos, d)
		t.pos += d
	}
	// Adjacent equal keys in keyboard notation form one held note.
	sort.SliceStable(t.hits, func(i, j int) bool { return t.hits[i].at < t.hits[j].at })
	last := map[string]int{}
	for i, h := range t.hits {
		if h.down {
			if j, ok := last[h.key]; ok && math.Abs(h.at-t.hits[j].at) < 1e-8 {
				t.hits[j].key = ""
				t.hits[i].key = ""
			}
			delete(last, h.key)
		} else {
			last[h.key] = i
		}
	}
	return nil
}
func (t *timeline) encode(fields map[string]json.RawMessage, bpm float64) ([]byte, error) {
	if t.pos > 7200 || len(t.hits) > 300000 {
		return nil, fmt.Errorf("曲谱过长")
	}
	for bpm > 400 {
		bpm /= 2
	}
	for bpm < 20 {
		bpm *= 2
	}
	const ppq = 9600
	tick := func(s float64) int64 { return int64(math.Round(s * bpm * ppq / 60)) }
	sort.SliceStable(t.hits, func(i, j int) bool { return tick(t.hits[i].at) < tick(t.hits[j].at) })
	var parts []string
	var prev int64
	for i := 0; i < len(t.hits); {
		h := t.hits[i]
		at := tick(h.at)
		var group strings.Builder
		for ; i < len(t.hits) && tick(t.hits[i].at) == at && t.hits[i].down == h.down; i++ {
			group.WriteString(t.hits[i].key)
		}
		if group.Len() == 0 {
			continue
		}
		action := "U"
		if h.down {
			action = "D"
		}
		parts = append(parts, action+group.String()+strconv.FormatInt(at-prev, 10))
		prev = at
	}
	if tick(t.pos) > prev {
		parts = append(parts, fmt.Sprintf("D@%d", tick(t.pos)-prev))
	}
	fields["type"] = json.RawMessage(`"midi"`)
	fields["bpm"], _ = json.Marshal(bpm)
	fields["ticks"] = json.RawMessage("9600")
	fields["notes"], _ = json.Marshal(strings.Join(parts, "|"))
	return json.Marshal(fields)
}
func normalize(b []byte) ([]byte, error) {
	var raw rawScore
	clean := bytes.TrimPrefix(b, []byte{239, 187, 191})
	if e := json.Unmarshal(clean, &raw); e != nil {
		return nil, fmt.Errorf("曲谱 JSON 格式错误：%w", e)
	}
	kind := strings.TrimSpace(raw.Type)
	if kind == "midi" && !strings.Contains(raw.Notes, "K") {
		return b, nil
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(clean, &fields); e != nil || fields == nil {
		return nil, fmt.Errorf("需要 JSON 对象")
	}
	if kind == "midi" {
		parts := strings.Split(raw.Notes, "|")
		for i, a := range parts {
			if !strings.Contains(a, "K") {
				continue
			}
			m := actionPattern.FindStringSubmatch(strings.TrimSpace(a))
			if m == nil {
				return nil, fmt.Errorf("无效的扩展琴键")
			}
			k := strings.ReplaceAll(m[2], "K", "")
			if k == "" {
				k = "@"
			}
			parts[i] = m[1] + k + m[3]
		}
		fields["notes"], _ = json.Marshal(strings.Join(parts, "|"))
		fields["youyu_warning"] = json.RawMessage(`"K"`)
		return json.Marshal(fields)
	}
	bpm, e := number(raw.BPM, 120)
	if e != nil || bpm < 1 || bpm > 2000 {
		return nil, fmt.Errorf("BetterGI 曲谱速度无效")
	}
	var t timeline
	switch kind {
	case "yuanqin", "":
		var ts string
		_ = json.Unmarshal(fields["time_signature"], &ts)
		e = t.yuan(raw.Notes, ts, bpm)
	case "keyboard":
		e = t.keyboard(raw.Notes, bpm)
	default:
		return nil, fmt.Errorf("仅支持 midi、yuanqin 和 keyboard 曲谱")
	}
	if e != nil {
		return nil, e
	}
	if t.warn {
		fields["youyu_warning"] = json.RawMessage(`"非琴键或空和弦"`)
	}
	return t.encode(fields, bpm)
}
