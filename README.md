# 幽鱼琴 · YouyuQin

为《原神》21 键乐器制作的本地曲谱播放器。导入 JSON 后可以先试听、调速、编辑延音，再用 Windows 键盘或 Android 触控演奏。无需登录。

| 版本 | 下载 | 开始使用 |
| --- | --- | --- |
| Windows x64 · 0.7.3 | [便携版 ZIP，含 159 份曲谱](https://github.com/1917669648-collab/YouyuQin/releases/download/pc-0.7.3-mobile-1.0/YouyuQin-0.7.3-Windows-x64.zip) | 完整解压，运行 YouyuQin.exe |
| Android 8.0+ · 幽鱼琴 M 1.0 | [签名 APK](https://github.com/1917669648-collab/YouyuQin/releases/download/pc-0.7.3-mobile-1.0/YouyuQinM-v1.0.apk) | 安装后先试听，游戏触控需要无障碍服务 |
| 曲库 | [单独下载 159 份曲谱](https://github.com/1917669648-collab/YouyuQin/releases/download/pc-0.7.3-mobile-1.0/YouyuQin-Scores.zip) | [按曲名和作者查找](scores/README.md) |

[使用说明](GUIDE.md) · [源码构建与测试](BUILD.md) · [发布记录及 SHA-256](https://github.com/1917669648-collab/YouyuQin/releases) · [反馈问题](https://github.com/1917669648-collab/YouyuQin/issues)

## 致敬 BetterGI

幽鱼琴从 [BetterGI](https://github.com/babalae/better-genshin-impact) 的自动演奏脚本中长出来。最初的想法很简单，让大家已经写好的 JSON 曲谱，在电脑和手机上都能继续奏响。

感谢 **BetterGI 团队**为自动演奏打下基础，感谢[脚本仓库](https://github.com/babalae/bettergi-scripts-list)的维护者和每一位脚本作者。也向逐音校对、编排和分享曲谱的朋友们致敬。没有你们的工作，就没有今天的幽鱼琴。

## 第一次试弹

选《8 Letters》，用 1.00× 试听。进入游戏，打开风物之诗琴的演奏界面。

- **电脑**　点击游戏演奏，倒计时结束前切回游戏。也可以在设置里绑定鼠标侧键，在游戏中按一次开始，再按一次停止。
- **手机**　先在系统设置中启用幽鱼琴 M 无障碍服务。选择「准备游戏演奏」并确认，切回横屏游戏。第一次按悬浮条提示校准四角，保存后点播放。

听前 15 秒，留意第一个音之后的和弦是否继续。切出游戏会停止发起新音。小窗显示的是输入进度，是否发声还要看游戏和乐器。

## 两端共用一份曲谱

支持 AutoYuanQin MIDI 型 JSON、BetterGI 的 midi、yuanqin、keyboard 谱及部分未标类型的旧谱。可在谱内写入延音，例如 `DAQ0~Q:200` 只把和弦里 Q 的松开推迟 200 毫秒。详见[编曲示例](GUIDE.md#延音与重弹)。

Windows 提供曲库搜索、拖放导入、快捷键和透明监测窗。Android 提供多选导入、收藏、触点校准和悬浮控制。公开版保留祁栀插画，晴岚使用原创云山背景，支持自定义背景。

## 注意

> **随附曲谱不可商用，不可借此牟利。** 请保留作者、原曲、编曲者及来源信息。感谢每一位制谱者愿意分享自己的劳动成果。

- [GPL-3.0-only](LICENSE) 适用于本项目自有程序代码。曲谱的非商业使用要求不限制 GPL 代码的使用。曲谱、角色插画和图标的权利说明见 [NOTICE.md](NOTICE.md)。
- 本项目为非官方工具，与游戏运营方无隶属关系。使用前请了解游戏规则。若游戏拒绝模拟输入，请停止使用。
- 提交问题时请注明平台、版本、曲名、倍速和停止提示。请遮挡 UID 等私人信息。

敬这世上所有为开源精神努力的人们！
