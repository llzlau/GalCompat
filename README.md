# GalCompat

给新版 Windows 上打不开的老 Galgame 做一点兼容检测和修复。

**[下载 GalCompat.exe · v0.5.0 预览版](https://github.com/llzlau/GalCompat/releases/download/v0.5.0/GalCompat.exe)**　[使用说明](docs/usage.md)　[版本记录](https://github.com/llzlau/GalCompat/releases)　[反馈问题](https://github.com/llzlau/GalCompat/issues)

Windows x64，单文件免安装。程序未签名，发布页附有 SHA-256。

## 最开始为啥想做这个

这次修的是《抬头看看吧，看那天上的繁星》本篇。以前下完一直打不开，后来发现有人和我一样，放了 sxs.dll 还是闪退。折腾通了就顺手做了个小工具。

后来翻了下硬盘 发现前奏诗的防乱码补丁我还专门给它留了个文件夹

12 月的夏娃更离谱 两个汉化放在一起 时间一长我自己都忘了当时点哪个能玩

就想着干脆一起收拾下 以后换台电脑也不用再去翻十年前的帖子了

要是你也有一部下完打不开 一放就是好几年的 gal 希望这玩意能帮上点忙

## 怎么用

- **一个游戏打不开**　把平时启动游戏的 EXE 拖到 GalCompat.exe 上。先看识别到的版本和提示，能正常玩的不用折腾。
- **想看看整个游戏库**　直接拖文件夹。只读扫描，不启动游戏、不安装东西。报告按 EXE 计数，汉化入口和卸载程序也算。
- **想还原**　退出游戏，再选一次原来的游戏程序。保留游戏目录里的修复记录。还原仅限工具做的本地修复。

v0.5 新增了 VC++ 2010 和 v14 安装助手。单独检查 EXE 时，如果找不到支持的必需组件，点「是」才会从微软下载并校验安装包。安装向导可能需要管理员权限，系统共享运行库不能用本工具撤销。

## 这几款游戏有单独适配

| 游戏 | 支持的版本 | 能做什么 |
| --- | --- | --- |
| 永不落幕的前奏诗 | 神风 V1.01 | 导入本地防乱码补丁，备份并还原原 DLL |
| 12月的夏娃（12月的EVE） | 神风 V1.0 | 补齐启动文件名，支持从本地 RAR 安装和还原 |
| 12月的夏娃 | 枫笛 V1.51 | 只读检查安装记录 |
| 抬头看看吧，看那天上的繁星 | 本篇 AUGUST 繁中 V1.10 | 检测、修复、还原 |

前奏诗和夏娃的补丁需要自己准备。[补丁文件名、来源和还原注意事项](docs/usage.md#前奏诗和-eve)

遇到问题欢迎提 Issue，写一下游戏名、汉化版本、Windows 版本和报错。发截图前记得遮住个人路径，不用上传游戏文件。

## 自己编译

Windows x64，Go 1.25 或更新版本。

```powershell
go test ./...
go vet ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o GalCompat.exe .
```

默认测试只用模拟文件。联网验证微软下载和提取步骤可运行 `$env:GALCOMPAT_NETWORK='1'; go test -count=1 -run "TestMicrosoft|TestRuntimeDownloads" .`。

[这次闪退是怎么查的](docs/miagete.md) · [后续计划](PLAN.md)

MIT 许可证仅适用于本项目自写代码。项目不附带游戏、汉化补丁或微软运行库。
