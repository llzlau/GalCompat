package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unsafe"
)

type runtimeKit struct {
	version, arch, url, hash string
	needs                    []string
}

func packageFor(version, arch string) runtimeKit {
	k := runtimeKit{version: version, arch: arch}
	if arch != "x86" && arch != "x64" {
		return runtimeKit{}
	}
	switch version {
	case "2010":
		k.hash = "99DCE3C841CC6028560830F7866C9CE2928C98CF3256892EF8E6CF755147B0D8"
		if arch == "x64" {
			k.hash = "F3B7A76D84D23F91957AA18456A14B4E90609E4CE8194C5653384ED38DADA6F3"
		}
		k.url = "https://download.microsoft.com/download/1/6/5/165255e7-1014-4d0a-b094-b6a430a6bffc/vcredist_" + arch + ".exe"
	case "v14":
		k.hash = "0C09F2611660441084CE0DF425C51C11E147E6447963C3690F97E0B25C55ED64"
		if arch == "x64" {
			k.hash = "CC0FF0EB1DC3F5188AE6300FAEF32BF5BEEBA4BDD6E8E445A9184072096B713B"
		}
		k.url = "https://download.visualstudio.microsoft.com/download/pr/3d45ef10-4d79-4d96-ba6f-3b0615ee9602/" + k.hash + "/VC_redist." + arch + ".exe"
	default:
		return runtimeKit{}
	}
	return k
}

// Only explicit redistributable imports. Never derive a URL from an import name.
func runtimeVersion(name string) string {
	switch name {
	case "msvcr100.dll", "msvcp100.dll", "mfc100.dll", "mfc100u.dll", "vcomp100.dll":
		return "2010"
	case "vcruntime140.dll", "vcruntime140_1.dll", "msvcp140.dll", "msvcp140_1.dll", "msvcp140_2.dll", "msvcp140_atomic_wait.dll", "msvcp140_codecvt_ids.dll", "concrt140.dll", "vcomp140.dll", "mfc140.dll", "mfc140u.dll":
		return "v14"
	}
	return ""
}

func (s *scanner) plans(path string) []runtimeKit {
	if !regular(path) || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return nil
	}
	_, _, missing := s.analyze(path)
	arch := s.image(path).arch
	var result []runtimeKit
	for _, version := range []string{"2010", "v14"} {
		k := packageFor(version, arch)
		for _, name := range missing {
			if runtimeVersion(name) != version || slices.Contains(k.needs, name) {
				continue
			}
			sys := "System32"
			if arch == "x86" {
				sys = "SysWOW64"
			}
			if _, err := os.Lstat(filepath.Join(s.win, sys, name)); os.IsNotExist(err) {
				k.needs = append(k.needs, name)
			}
		}
		if len(k.needs) > 0 {
			result = append(result, k)
		}
	}
	return result
}

// ShellExecuteEx lets Windows honor each installer's elevation manifest.
// Keep the process handle so cleanup and the rescan wait for the wizard.
func runWizard(path string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := windows.NewLazySystemDLL("ole32.dll")
	if hr, _, _ := ole.NewProc("OleInitialize").Call(0); int32(hr) >= 0 {
		defer ole.NewProc("OleUninitialize").Call()
	}
	info := struct {
		size, mask                   uint32
		owner                        uintptr
		verb, file, args, dir        *uint16
		show                         int32
		instance, idList, class, key uintptr
		hotkey                       uint32
		icon                         uintptr
		process                      windows.Handle
	}{mask: 0x40 | 0x100 | 0x400, verb: ptr("open"), file: ptr(path), dir: ptr(filepath.Dir(path)), show: 1}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, err := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return err
	}
	if info.process == 0 {
		return errors.New("未取得安装向导进程")
	}
	defer windows.CloseHandle(info.process)
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return err
	}
	if code != 0 {
		return windows.Errno(code)
	}
	return nil
}
func (k runtimeKit) install(download func(string, string, string) error, run func(string) error) error {
	dir, err := os.MkdirTemp("", "GalCompat-VC-")
	if err != nil {
		return err
	}
	defer os.Remove(dir)
	file := filepath.Join(dir, "vcredist_"+k.arch+".exe")
	defer os.Remove(file)
	if err = download(k.url, file, k.hash); err != nil {
		return err
	}
	h, e := windows.CreateFile(ptr(file), windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if e != nil {
		return e
	}
	defer windows.CloseHandle(h)
	if e = verify(file, k.hash); e != nil {
		return e
	}
	return run(file)
}

func suggestRuntime(path string) {
	for _, k := range newScanner().plans(path) {
		label := "Microsoft Visual C++ " + k.version + " " + k.arch
		msg := path + "\n\n常见位置未找到 " + strings.Join(k.needs, "、") + "\n\n" + label + "\n只在游戏打不开时尝试。将从微软下载并验证安装包，打开安装向导，由你确认安装。\n\n这是系统共享组件，可能需要管理员权限。GalCompat 无法撤销系统安装。\n\n打开安装向导？选「否」跳过并查看体检报告。"
		if !dialog(msg, windows.MB_YESNO|windows.MB_DEFBUTTON2|windows.MB_ICONQUESTION) {
			break
		}
		err := progress("正在获取 "+label+"，请按微软向导操作…", func() error { return k.install(fetch, runWizard) })

		switch {
		case err == nil:
			remaining := false
			for _, next := range newScanner().plans(path) {
				if next.version == k.version {
					remaining = true
				}
			}
			if remaining {
				dialog("复查后仍然缺少组件。请查看报告，先别重复安装。", windows.MB_ICONWARNING)
				return
			}
		case errors.Is(err, windows.Errno(3010)):
			dialog("安装向导提示需要重启，请保存工作并自行重启后复查。", windows.MB_ICONINFORMATION)
			return
		case errors.Is(err, windows.ERROR_CANCELLED) || errors.Is(err, windows.Errno(1602)):
			return
		default:
			dialog(fmt.Sprintf("%s 未完成。\n%v\n\n请查看体检报告，必要时到微软官网核对运行库。", label, err), windows.MB_ICONWARNING)
			return
		}
	}
	return
}
