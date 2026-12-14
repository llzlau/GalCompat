# 繁星启动故障记录

## 已观察到的现象

Windows 11 22631，简体中文系统，32 位汉化入口 miagete_cht_170416.exe，已有 Win8 兼容设置。原版 AdvHD.exe 能到启动设置。汉化入口在系统自带 SxS 组件下报 0xc0000005。三种转区均未解决。首次异常的根本机制尚未证实。

在游戏目录加入微软签名的 x86 sxs.dll 10.0.17763.1 后，启动推进到加载 DirectX 和 Lua，随后报 0x505。该次异常涉及 ADVAPI32 的 ElfRegisterEventSourceW。sxstrace 另显示 vsfilter.dll 的 MFC 依赖解析失败。两者之间的完整因果关系仍需验证。

## 实际改动

微软 VC++ 2008 SP1 x86 包中 MFC 程序集的清单包含 assemblyIdentity 节点。按文本行比对，唯一变化是该节点的 version 属性。

- 原值 9.0.30729.6161
- 本地实验值 9.0.21022.8

后者是 vsfilter.dll 请求的身份。修改前日志明确报告 identity mismatch，修改后测试目录的激活上下文创建成功。游戏目录新增 Microsoft.VC90.MFC 子目录，包含该清单和 mfc90.dll、mfc90u.dll、mfcm90.dll、mfcm90u.dll。二进制文件仍是 6161 版。没有更改游戏 EXE。

本地组合测试出现中文标题窗口并响应约 15 秒。尚未确认正文、视频字幕、存读档、退出或重复启动。启动成功不能证明两个版本完全兼容。局部 sxs.dll 也可能影响同目录其他程序。

## 复核用 SHA-256

仅供对照，不作为发布许可或跨机器兼容证明。

- miagete_cht_170416.exe  BE8726CB250271267EBE927294192D43951C3576561141EE5CB8789A3E0FF3EF
- sxs.dll  335A2B2E9D5F97F3E736B7A03311C0C9C2C1C0FF0A88FBCCAF6DBEC410477658
- vcredist_x86.exe  8742BCBF24EF328A72D2A27B693CC7071E38D3BB4B9B44DEC42AA3D2C8D61D92

[微软运行库下载页](https://www.microsoft.com/en-us/download/details.aspx?id=26368) · [测试使用的微软符号服务器文件](https://msdl.microsoft.com/download/symbols/sxs.dll/4300C47A86000/sxs.dll)

## 发布前优先实验

在隔离环境比较系统原状、仅补 MFC、仅放旧 SxS、两者同时使用。每次恢复相同起点，记录实际加载路径和错误码。优先尝试官方运行库安装后的发布者策略或匹配版本的原始程序集。已有应用配置重定向尝试未奏效，不能由此推定所有标准方法都无效。若不需要旧 SxS 或改写清单，就移除相应步骤。
