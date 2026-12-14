# GalCompat

给新版 Windows 上打不开的老 Galgame 做一点兼容检测和修复。

**[下载 GalCompat.exe · v0.3.0 预览版](https://github.com/llzlau/GalCompat/releases/download/v0.3.0/GalCompat.exe)**　[版本记录](https://github.com/llzlau/GalCompat/releases)　[反馈问题](https://github.com/llzlau/GalCompat/issues)

## 怎么用

下载上面的 EXE 就行，不用安装。把游戏主程序拖到 GalCompat.exe 上，或者双击工具选游戏主程序。工具放在游戏根目录时会先自动识别，不用自己找版本。

| 游戏 | 支持的版本 | 能做什么 |
| --- | --- | --- |
| 永不落幕的前奏诗 | 神风 V1.01 | 导入本地防乱码补丁，备份并还原原 DLL |
| 12月的夏娃（12月的EVE） | 神风 V1.0 | 补齐启动文件名，支持从本地 RAR 安装和还原 |
| 12月的夏娃 | 枫笛 V1.51 | 只读检查安装记录 |
| 抬头看看吧，看那天上的繁星 | 本篇 AUGUST 繁中 V1.10 | 检测、修复、还原 |

## 前奏诗和 EVE

先退出游戏，把手头已有的补丁放到游戏根目录或下面的「补丁」目录。打开工具核对游戏和操作，点「是」。找不到补丁时会弹窗让你自己选。完成后按提示启动游戏。再次运行可以还原。

**前奏诗**　支持 4.MinoriPatch.dll 或 gal_patch-master.zip，也可以手动选择已改名的已知 DLL 或 ZIP。已有防乱码补丁不用重复安装。原汉化 DLL 会保留备份，遇到不认识的 DLL 会停止。

**EVE 神风版**　需要先装好神风 V1.0 汉化。已有匹配的启动器和字体补丁时，工具可以直接把改过名字的神风主程序复制为 12eve_chs.exe。两者都没有时，支持导入 2017 年的 12eve_win10_fix.rar（207024 字节）。之后用工具提示的 Win10 启动器打开。组件不全、版本未知或同名目标被枫笛版占用时不会覆盖。

**EVE 枫笛版**　只查询 32 位安装记录的 InstallDir 和字段名。不读取序列号、安装码的内容，不修改注册表。两个汉化版本同目录也会分开显示。

### 补丁来源和限制

- [gal_patch 收录页](https://gitee.com/chinanoahli/gal_patch)将该 DLL 标为来源暂缺。[MinoriPatch 相关源码](https://github.com/Inori/FuckGalEngine/tree/master/Minori/Minori/MinoriPatch)仅作技术参考。没有确认 DLL 与具体源码版本的对应关系。
- EVE 兼容补丁来自玩家本地的 12eve_win10_fix 包。未确认上述补丁的再分发授权，工具不附带也不代下载。请使用自己有权使用且信任的副本。哈希只用于识别版本。
- 这两款修复离线运行，使用 NTFS 硬链接记录本工具新增的文件。保留游戏目录里的 .galcompat-minori-v1 文件夹，切勿手动清理。移动到其他磁盘、修改或替换文件可能导致无法自动还原。
- 在副本上验证了文件部署与还原，未验证游戏内文字和实际游玩。工具不会自动运行游戏。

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
