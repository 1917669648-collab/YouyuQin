# 双端更新发布

旧版没有检查入口，先按[升级说明](../GUIDE.md#应用内更新)手动升级一次。新版只识别 GitHub 仓库 1917669648-collab/YouyuQin 最近 100 个公开 Release 中符合通道的签名版本。每个通道取首个带清单的匹配版本，含测试版时比较两个通道的构建号。按递增构建号发布，避免乱序补发旧版本。禁止复用版本标签。

## 发布前

1. 修改 Windows 的 windows/updates.go 中的 pcVersion、pcBuild，或 AndroidManifest.xml 的 versionName、versionCode 及 android/build.ps1 的文件名和界面版本。每个平台的正式版和测试版共享递增构建号，测试版基础版本以 -test 结尾。当前为 1003 和 16。Android 的 versionName 在基础版本后追加 -Studio 或 -Play。
2. 按 BUILD.md 构建并测试。Windows x64 先写入图标。Android 必须沿用原包名和签名证书。检查成品版本，准备脚本从源码取版本号，无法识别拿错的旧 EXE。
3. 在签名工作站的 PowerShell 7 运行以下命令。输出使用新目录，脚本只准备本地文件，不发布。

本次 pc-1.0.3-editions 与 mobile-1.3.0-test-editions 是同构建号的手动选择页，保留旧标签。自动更新器跳过这两个页面。后续构建号增加时，恢复使用 pc-基础版本 或 mobile-基础版本 标签。

~~~powershell
foreach ($edition in 'Studio','Play') {
  ./release/Prepare.ps1 windows "./android/out/editions/YouyuQin-1.0.3-$edition/YouyuQin.exe" ./dist/pc '双版本' -Edition $edition
  ./release/Prepare.ps1 android "./android/out/editions/YouyuQinM-v1.3.0-test-$edition.apk" ./dist/mobile '双版本' -Edition $edition
}
~~~

4. 每个平台独立发布。上传两份程序及对应的 yyq-windows-Studio.json 和 yyq-windows-Play.json，安卓使用 yyq-android-Studio.json 和 yyq-android-Play.json。不要混用文件或重命名清单。测试通道勾选预发布。正式版另附首次安装 ZIP。
5. 对照草稿附件名、大小和摘要，先上传程序再附清单，确认无误后公开。在上一个带更新入口的版本上实测。校验失败时保留现有安装，排查网络、签名、版本、摘要与附件是否完整。错误版本请发更高构建号的修正版。

## 信任和密钥

- 独立清单使用 RSA 3072、SHA-256、PKCS#1 v1.5。data 是 UTF-8 清单原始字节的 Base64，signature 是对原始字节签名后的 Base64。客户端限定 HTTPS 主机及附件名，最高 128 MiB。Windows 最低系统字段为 10，Android 为 API 26。清单签名与 Windows Authenticode、Android APK 签名分别独立。
- 当前使用本机签名，未将私钥交给 GitHub Actions。只提交 release/public.b64、windows/release.b64 和 android/assets/release.b64 三份一致的公钥。发布私钥在当前 Windows 用户 LocalAppData 下的 YouyuQin-Release/release.dpapi。Android 签名另存于 YouyuQinM-TestSigning。两者都要保护。DPAPI 依赖原 Windows 账户环境，单独复制加密文件不足以保证换机恢复。迁移或重装前在受控环境完成加密备份并验证可恢复，不能把密钥、密码或备份上传到仓库。
- Sign.ps1 -Init 仅用于全新独立项目，已有公钥或私钥会拒绝覆盖。当前用户不要重新初始化。更换公钥前需先用旧密钥发布能识别新公钥的过渡版，否则既有客户端不能自动接受更新。

## 回归步骤

用临时目录及独立模拟器。保留旧版真实数据的副本，记录曲谱、偏好、背景和校准。用低一号的测试构建读取本地模拟的 Releases 列表和真实签名附件，只替换测试副本的网络读取。核对更新前后曲谱与设置，验证测试通道、跳过、故障回滚、手动恢复。禁止将模拟列表、测试取包逻辑和个人数据打进发布包。

敬这世上所有为开源精神努力的人们！
