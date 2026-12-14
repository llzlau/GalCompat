package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const title = "GalCompat v0.5.0  ·  游戏兼容检测（预览版）"
const game = "《抬头看看吧，看那天上的繁星》本篇\nAUGUST 繁中汉化 v1.10"

func ptr(s string) *uint16 { return windows.StringToUTF16Ptr(s) }
func dialog(msg string, style uint32) bool {
	answer, _ := windows.MessageBox(0, ptr(msg), ptr(title), style|windows.MB_SETFOREGROUND)
	return answer == 6 // IDYES
}

// OPENFILENAMEW for the native file picker.
type openFile struct {
	size                           uint32
	owner, instance                uintptr
	filter, custom                 *uint16
	maxCustom, index               uint32
	file                           *uint16
	maxFile                        uint32
	fileTitle                      *uint16
	maxTitle                       uint32
	initial, title                 *uint16
	flags                          uint32
	offset, ext                    uint16
	defaultExt                     *uint16
	data, hook, template, reserved uintptr
	reservedSize, flagsEx          uint32
}

func choose(caption, label, pattern string) string {
	var buf [32768]uint16
	filter := append(windows.StringToUTF16(label), windows.StringToUTF16(pattern)...)
	filter = append(filter, 0)
	o := openFile{filter: &filter[0], file: &buf[0], maxFile: uint32(len(buf)), title: ptr(caption), flags: 0x1000 | 0x800 | 0x8 | 0x80000}
	o.size = uint32(unsafe.Sizeof(o))
	ok, _, _ := windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&o)))
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

func progress(caption string, task func() error) error {
	u := windows.NewLazySystemDLL("user32.dll")
	w, _, _ := u.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(ptr("STATIC"))), uintptr(unsafe.Pointer(ptr(caption))), 0x90C00201, 0x80000000, 0, 440, 110, 0, 0, 0, 0)
	if w == 0 {
		return task()
	}
	defer u.NewProc("DestroyWindow").Call(w)
	result := make(chan error, 1)
	go func() { result <- task() }()
	// Keep the progress window responsive even when the download is slow.
	peek := u.NewProc("PeekMessageW")
	dispatch := u.NewProc("DispatchMessageW")
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	var msg [8]uintptr
	for {
		select {
		case err := <-result:
			return err
		case <-tick.C:
			for {
				ok, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
				if ok == 0 {
					break
				}
				dispatch.Call(uintptr(unsafe.Pointer(&msg)))
			}
		}
	}
}
func run() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	path := filepath.Join(dir, launcher)
	if len(os.Args) > 1 {
		path = os.Args[1]
		if path == "--scan" && len(os.Args) == 3 {
			report, e := scanReport(os.Args[2])
			if e != nil {
				fmt.Fprintln(os.Stderr, e)
				os.Exit(1)
			}
			fmt.Print(report)
			return nil
		}
		if st, e := os.Stat(path); e == nil && st.IsDir() {
			return showScan(path)
		}
	} else if _, e := os.Stat(path); os.IsNotExist(e) {
		handled, e := showMinori(dir)
		if e != nil || handled {
			return e
		}
		answer, _ := windows.MessageBox(0, ptr("是　选择单个游戏 EXE（支持专项修复）\n否　选择文件夹，给整个游戏库做只读体检\n\n也可以直接把 EXE 或文件夹拖到 GalCompat 上。"), ptr(title), windows.MB_YESNOCANCEL)
		switch answer {
		case 6:
			path = choose("选择游戏主程序", "游戏程序 (*.exe)", "*.exe")
		case 7:
			folder := pickFolder()
			if folder == "" {
				return nil
			}
			return showScan(folder)
		default:
			return nil
		}
	}
	if path == "" {
		return nil
	}
	dir, err = filepath.Abs(filepath.Dir(path))
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Base(path), launcher) {
		if strings.EqualFold(filepath.Ext(path), ".exe") {
			handled, e := showMinori(dir)
			if e != nil || handled {
				return e
			}
		}
		suggestRuntime(path)
		return showScan(path)
	}
	if err = checkGame(dir); err != nil {
		return err
	}
	st, err := inspect(dir)
	if err != nil {
		return err
	}
	head := game + "\n" + dir + "\n\n"
	switch st {
	case manual:
		dialog(head+"已有匹配的修复文件。没有本工具的安装记录，保留原状。", windows.MB_ICONINFORMATION)
	case installed, incomplete:
		msg := "已修复。正常游玩请点「否」。"
		if st == incomplete {
			msg = "上次操作未完成。还原后可以重新修复。"
		}
		if dialog(head+msg+"\n\n请先退出游戏。是否还原本工具添加的文件？", windows.MB_YESNO|windows.MB_DEFBUTTON2|windows.MB_ICONQUESTION) {
			if err = restore(dir); err != nil {
				return err
			}
			dialog("已还原。", windows.MB_ICONINFORMATION)
		}
	case clean:
		if !dialog(head+"版本匹配。仅在启动闪退时使用，请先退出游戏。\n\n从微软下载约 5 MB，在游戏目录添加旧版 sxs.dll 和 Microsoft.VC90.MFC 文件夹。同目录其他程序也可能加载该 DLL。再次运行可还原。\n\n现在修复？", windows.MB_YESNO|windows.MB_ICONQUESTION) {
			return nil
		}
		err = progress("正在从微软下载并校验组件，请稍候…", func() error { return install(dir, prepare) })
		if err != nil {
			return err
		}
		if st, err = inspect(dir); err != nil {
			return err
		}
		if st != installed {
			return fmt.Errorf("修复文件不完整，请重新检测")
		}
		dialog("修复文件已校验。请双击游戏目录里的\n\n"+launcher+"\n\n实际启动游戏。再次运行 GalCompat 可以还原。", windows.MB_ICONINFORMATION)
	}
	return nil
}

func main() {
	runtime.LockOSThread()
	if err := run(); err != nil {
		dialog("操作未完成\n\n"+err.Error()+"\n\n请检查文件版本和目录权限。", windows.MB_ICONERROR)
	}
}

func showMinori(dir string) (bool, error) {
	found, err := minoriFiles(dir, minoriSamples)
	if err != nil {
		return false, err
	}
	report := describe(dir, minoriSamples, eveRegistry, found)
	if report == "" {
		return false, nil
	}
	head := report + "\n\n" + dir + "\n\n"
	const ask = windows.MB_YESNO | windows.MB_ICONQUESTION | windows.MB_DEFBUTTON2
	if _, e := os.Lstat(filepath.Join(dir, workName)); !os.IsNotExist(e) {
		if dialog(head+"找到 GalCompat 修复记录。请先退出游戏。\n还原本工具的修改？", ask) {
			if err = restoreMinori(dir, minoriSamples); err != nil {
				return true, err
			}
			dialog("已还原。", windows.MB_ICONINFORMATION)
		}
		return true, nil
	}
	p, steps := planFor(dir, found)
	if steps == "" {
		dialog(head+"仅检测，未修改文件或注册表。", windows.MB_ICONINFORMATION)
		return true, nil
	}
	if !dialog(head+steps+"\n\n请退出游戏。再次运行可以还原，不修改注册表。\n现在修复？", ask) {
		return true, nil
	}
	var path string
	if p.loader == "" || p.needKit {
		names := []string{"4.MinoriPatch.dll", "gal_patch-master.zip", "gal_patch-master/4.MinoriPatch.dll"}
		if p.needKit {
			names = []string{"12eve_win10_fix.rar"}
		}
		for _, base := range []string{dir, filepath.Join(dir, "补丁")} {
			for _, name := range names {
				candidate := filepath.Join(base, name)
				if _, e := os.Lstat(candidate); e == nil {
					path = candidate
					break
				}
			}
			if path != "" {
				break
			}
		}
		if path == "" {
			if p.needKit {
				path = choose("请选择神风 Win10 补丁 12eve_win10_fix.rar", "神风补丁 (*.rar)", "*.rar")
			} else {
				path = choose("请选择已有的防乱码 DLL 或 gal_patch ZIP", "前奏诗补丁 (*.dll, *.zip)", "*.dll;*.zip")
			}
			if path == "" {
				return true, nil
			}
		}
	}
	files, err := p.payload(path)
	if err != nil {
		return true, err
	}
	if err = p.apply(files, minoriSamples); err != nil {
		return true, err
	}
	launch := p.loader
	if launch == "" {
		launch = found["yorino"]
	}
	dialog("文件已就位。请从下面的程序启动游戏：\n\n"+launch+"\n\n如需还原，请退出游戏后再运行 GalCompat。", windows.MB_ICONINFORMATION)
	return true, nil
}

func pickFolder() string {
	ole := windows.NewLazySystemDLL("ole32.dll")
	if hr, _, _ := ole.NewProc("OleInitialize").Call(0); int32(hr) < 0 {
		return ""
	}
	defer ole.NewProc("OleUninitialize").Call()
	shell := windows.NewLazySystemDLL("shell32.dll")
	var buf [260]uint16
	info := struct {
		owner, root     uintptr
		display, title  *uint16
		flags           uint32
		callback, param uintptr
		image           int32
	}{display: &buf[0], title: ptr("选择游戏库目录（只读，包含子目录）"), flags: 0x41}
	id, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&info)))
	if id == 0 {
		return ""
	}
	defer ole.NewProc("CoTaskMemFree").Call(id)
	ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(id, uintptr(unsafe.Pointer(&buf)))
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

func showScan(path string) error {
	var report string
	err := progress("正在只读检测游戏依赖，请稍候…", func() error {
		var e error
		report, e = scanReport(path)
		return e
	})
	if err != nil {
		return err
	}
	u := windows.NewLazySystemDLL("user32.dll")
	// Native multiline edit control, selectable but read-only.
	w, _, e := u.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(ptr("STATIC"))), uintptr(unsafe.Pointer(ptr(title+" · 只读体检"))), 0x02CF0000, 0x80000000, 0, 800, 560, 0, 0, 0, 0)
	if w == 0 {
		return e
	}
	defer u.NewProc("DestroyWindow").Call(w)
	edit, _, e := u.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(ptr("EDIT"))), 0, 0x50200844, 0, 0, 0, 0, w, 0, 0, 0)
	if edit == 0 {
		return e
	}
	font, _, _ := windows.NewLazySystemDLL("gdi32.dll").NewProc("GetStockObject").Call(17)
	u.NewProc("SendMessageW").Call(edit, 0x30, font, 1)
	ok, _, e := u.NewProc("SetWindowTextW").Call(edit, uintptr(unsafe.Pointer(ptr(strings.ReplaceAll(report, "\n", "\r\n")))))
	if ok == 0 {
		return e
	}
	u.NewProc("ShowWindow").Call(w, 5)
	u.NewProc("SetForegroundWindow").Call(w)
	u.NewProc("SetFocus").Call(edit)
	var prev windows.Rect
	var msg [8]uintptr
	for {
		if alive, _, _ := u.NewProc("IsWindow").Call(w); alive == 0 {
			return nil
		}
		var rect windows.Rect
		u.NewProc("GetClientRect").Call(w, uintptr(unsafe.Pointer(&rect)))
		if rect != prev && rect.Right > 0 && rect.Bottom > 0 {
			u.NewProc("MoveWindow").Call(edit, 0, 0, uintptr(rect.Right), uintptr(rect.Bottom), 1)
			prev = rect
		}
		n, _, _ := u.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(n) <= 0 {
			return nil
		}
		u.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&msg)))
		u.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
	}
}
