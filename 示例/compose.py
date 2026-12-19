"""Python 3.9+ · 从同一条旋律生成两种编配，无第三方依赖。"""
import json
from pathlib import Path

KEYS = "QWERTYUASDFGHJZXCVBNM"
# (起音 tick, 键位, 持续 tick)，120 BPM、500 ticks/拍时 1 tick = 1 ms
MELODY = [(i * 250, k, 175) for i, k in enumerate("ASDFGHGFDSAQWESA")]


def encode(rows):
    events = []
    for at, keys, length in rows:
        if at < 0 or length <= 0 or not keys or any(k not in KEYS for k in keys):
            raise ValueError((at, keys, length))
        # 同一时刻先松后按
        events.extend([(at, 1, keys), (at + length, 0, keys)])
    last, held, tokens, groups = 0, set(), [], {}
    for t, down, keys in sorted(events):
        for key in keys:
            if down:
                if key in held or t - groups.get(key, -1000) < 45:
                    raise ValueError(f"{key} 重叠或重弹间隔过短 @ {t}")
                held.add(key)
            else:
                held.remove(key)
                groups[key] = t
        tokens.append(("D" if down else "U") + keys + str(t - last))
        last = t
    if held:
        raise ValueError(held)
    return "|".join(tokens)


def main():
    parts = {
        "电脑高还原版": [(0, "ZCB", 1875), (2000, "XVN", 1875)],
        "手机适配版": [(0, "ZC", 875), (1000, "B", 875),
                  (2000, "XV", 875), (3000, "N", 875)],
    }
    for edition, bass in parts.items():
        name = f"溪声（{edition}）"
        score = dict(name=name, author="幽鱼琴项目", type="midi", bpm=120,
                     ticks=500, time_signature="4/4", instrument="风物之诗琴",
                     notes=encode(MELODY + bass))
        path = Path(__file__).with_name(name + ".json")
        path.write_bytes((json.dumps(score, ensure_ascii=False, indent=2) + "\n").encode("utf-8"))

        print(path.name)


if __name__ == "__main__":
    main()
