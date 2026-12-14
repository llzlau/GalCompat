# GalCompat

给新版 Windows 上打不开的老 Galgame 做一点兼容修复。

**[下载 GalCompat.exe · v0.1.0 预览版](https://github.com/llzlau/GalCompat/releases/download/v0.1.0/GalCompat.exe)**　[版本记录](https://github.com/llzlau/GalCompat/releases)　[反馈问题](https://github.com/llzlau/GalCompat/issues)

这次修的是《抬头看看吧，看那天上的繁星》本篇。以前下完一直打不开，后来发现有人和我一样，放了 sxs.dll 还是闪退。折腾通了就顺手做了个小工具。

## 怎么用

1. 先退出游戏。双击 GalCompat.exe，选游戏目录里的 `miagete_cht_170416.exe`。工具放在游戏目录里就不用选了。
2. 看一下检测到的目录，点「是」。第一次修复需要联网从微软下载约 5 MB，不用自己找 DLL。
3. 提示修复完成后，双击原来的汉化程序玩。想还原就退出游戏，再运行一次工具。

已经能玩的不用折腾。工具未做代码签名，可以在发布页核对 SHA-256 或自行编译。

## 目前认得哪些版本

| 项目 | v0.1.0 |
| --- | --- |
| 游戏 | 本篇，AUGUST 中文化委员会繁体中文版 V1.10，2017-04-16 |
| 检测 | 启动文件名和 SHA-256 均匹配才提供修复 |
| 测试环境 | Windows 11 x64，内部版本 22631，NTFS |
| 暂未支持 | 其他汉化、Steam 版、FD 和其他游戏 |

检测通过只代表文件版本匹配。是否闪退还取决于本机环境。简中版也可能遇到类似依赖问题，不能直接套这套方案。

## 会改哪些文件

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
