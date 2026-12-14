# GalCompat

给新版 Windows 上打不开的老 Galgame 做一点兼容检测和修复。

**[下载 GalCompat.exe · v0.2.0 预览版](https://github.com/llzlau/GalCompat/releases/download/v0.2.0/GalCompat.exe)**　[版本记录](https://github.com/llzlau/GalCompat/releases)　[反馈问题](https://github.com/llzlau/GalCompat/issues)

## 怎么用

下载上面的 EXE 就行，不用安装。把游戏主程序拖到 GalCompat.exe 上，或者双击工具选游戏主程序。工具放在游戏根目录时会先自动识别，不用自己找版本。

| 游戏 | 支持的版本 | 能做什么 |
| --- | --- | --- |
| 永不落幕的前奏诗 | 神风 V1.01 | 只读检测。区分原汉化 DLL 和已知的 Win10 防乱码补丁 |
| 12月的夏娃（12月的EVE） | 枫笛 V1.51、神风 V1.0 | 只读检测。双汉化放在一起也会分开显示 |
| 抬头看看吧，看那天上的繁星 | 本篇 AUGUST 繁中 V1.10 | 检测、修复、还原 |

## 前奏诗和 EVE

只看当前目录，不运行游戏、不联网、不写文件或注册表。用文件大小和 SHA-256 识别已知样本，改过名字也能认。未匹配不代表文件损坏，也不保证识别出的游戏能正常运行。

- 前奏诗会检查 MinoriPatch.dll。已经匹配防乱码补丁就不用再换。
- EVE 枫笛版只查询 32 位安装记录中的 InstallDir 和字段名称，不读取序列号或安装码的内容。
- EVE 神风版会检查 MinoriPatch.dll、Win10 启动器、字体补丁和启动目标。启动器找不到 12eve_chs.exe 时，请先确认神风汉化程序是否改过名。枫笛版也可能用这个名字，别直接覆盖。

## 繁星修复

退出游戏，选择 miagete_cht_170416.exe。确认目录后点「是」，首次修复需要联网从微软下载约 5 MB。完成后双击原来的汉化程序。想还原就先退出游戏，再运行工具。

正常能玩的不用修。请只在独立游戏目录使用。测试环境为 Windows 11 x64 22631、NTFS。工具本身未签名，可以在发布页核对 SHA-256 或自行编译。

在游戏目录新增 `sxs.dll` 和 `Microsoft.VC90.MFC` 文件夹。后者包含四个 DLL、一份本地调整的程序集清单和一份还原记录。不会修改游戏 EXE、系统目录或注册表。旧版 sxs.dll 也可能影响同目录的其他程序，建议只在独立的游戏目录使用。

遇到已有同名文件不会覆盖。手动装过的文件不归工具接管。移动到其他磁盘、修改或替换修复文件可能让还原检查拒绝操作。修复时请别同时启动游戏或移动文件。

手工部署这套组件后，测试机能打开中文窗口。工具在独立副本上完成了下载、校验、修复和还原。原游戏运行期间副本启动即退出，尚未独立验证第二个窗口、正文、视频和存档。欢迎反馈实际游玩情况，请勿上传游戏文件或含个人路径的完整日志。

## 自己编译

Windows x64，Go 1.25 或更新版本。

```powershell
go test ./...
go vet ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o GalCompat.exe .
```

默认测试只用模拟文件。联网验证微软下载和提取步骤可运行 `$env:GALCOMPAT_NETWORK='1'; go test -count=1 -run TestMicrosoft .`。

[这次闪退是怎么查的](docs/miagete.md) · [后续计划](PLAN.md)

MIT 许可证仅适用于本项目自写代码。项目不附带游戏、汉化补丁或微软运行库。
