# 源码构建与测试

在 Windows x64 下使用 PowerShell 7，建议将项目放在简短的英文路径。以下命令从仓库根目录运行。发布时使用 Go 1.27.5、JDK 25 和 Android API 35。

## 同时构建 Studio 与 Play

配置下述两端环境后在仓库根目录运行 `./editions.ps1`，也可加 `-WindowsOnly` 或 `-AndroidOnly`。默认输出到 android/out/editions。下方单独构建命令默认生成 Studio。参见[双版本说明](双版本与工作室.md)。

## Windows

安装 Go 1.23 或更新版本，确保 go 在 PATH 中。

```powershell
$env:YOUYU_SCORES = (Resolve-Path scores).Path
Push-Location windows
go test -count=1 ./...
go build -trimpath -buildvcs=false -ldflags '-H=windowsgui -s -w' -o ../YouyuQin.exe .
go run ./cmd/iconpack ../YouyuQin.exe
Pop-Location
```

保留 EXE 同目录下的 scores 和 themes。测试通过模拟输出核对事件，不需要启动游戏。

## Android

安装 JDK、Android SDK Platform 35 和 Build Tools 35.0.0。将 ANDROID_HOME 指向 SDK，javac.exe 加入 PATH。若安装在其他位置，可传入 -Platform 和 -Tools 指向具体版本目录。

```powershell
./android/test.ps1
./android/build.ps1
```

测试包括 50,000 次固定随机种子的队列操作，覆盖谱面转换、时间轴、延音、多指衔接，并读取 tests/letters-android14.csv 回放既有模拟器记录。它不会启动手机或游戏。

APK 在 android/out 下。首次构建会在当前用户的 LocalAppData 下创建 YouyuQinM-TestSigning 签名目录。密钥和本机保护的密码仅供本地使用，请勿提交。自编译签名与发布版不同，无法直接覆盖安装发布版。

## 发布前检查

更新清单及双端发布步骤见[维护者说明](release/README.md)。

确认两端能加载随附曲谱，检查签名和文件摘要。公开发行时保留对应版本的源代码、完整 GPL 文本、第三方声明和曲谱署名。
