package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var vcDLL = regexp.MustCompile(`^(msvcr|msvcp|mfc|mfcm|vcruntime|concrt|vcomp)(71|80|90|100|110|120|140)(u|_[12]|_atomic_wait|_codecvt_ids)?\.dll$`)
var dxDLL = regexp.MustCompile(`^(d3dx(9|10|11)_[0-9]{2}|xinput1_[1-3]|xaudio2_[0-7]|d3dcompiler_(3[3-9]|4[0-3]))\.dll$`)
var years = map[string]string{"71": "2003", "80": "2005", "90": "2008", "100": "2010", "110": "2012", "120": "2013", "140": "v14"}

func family(name string) (string, string) {
	if dxDLL.MatchString(name) {
		return "旧版 DirectX", ""
	}
	m := vcDLL.FindStringSubmatch(name)
	if m == nil {
		return "", ""
	}
	kind := "CRT"
	if strings.HasPrefix(m[1], "mfc") {
		kind = "MFC"
	} else if m[1] == "vcomp" {
		kind = "OpenMP"
	}
	label := "VC++ " + years[m[2]] + " " + kind
	if m[2] == "80" || m[2] == "90" {
		return label, "Microsoft.VC" + m[2] + "." + kind
	}
	return label, ""
}

type scanner struct {
	win   string
	sxs   map[string][]string
	cache map[string]peInfo
}

func newScanner() *scanner {
	win, _ := windows.GetWindowsDirectory()
	s := &scanner{win: win, sxs: map[string][]string{}, cache: map[string]peInfo{}}
	if win != "" {
		root := filepath.Join(win, "WinSxS")
		dirs, _ := os.ReadDir(root)
		for _, d := range dirs {
			key := strings.SplitN(strings.ToLower(d.Name()), "_", 3)
			if len(key) == 3 && strings.HasPrefix(key[1], "microsoft.vc") && d.IsDir() {
				s.sxs[key[0]+"_"+key[1]] = append(s.sxs[key[0]+"_"+key[1]], filepath.Join(root, d.Name()))
			}
		}
	}
	return s
}
func (s *scanner) image(path string) peInfo {
	if p, ok := s.cache[path]; ok {
		return p
	}
	p := readPE(path)
	if s.cache != nil && len(s.cache) < 512 {
		s.cache[path] = p
	}
	return p
}

func attrs(path string) (uint32, error) {
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return 0, e
	}
	return windows.GetFileAttributes(p)
}
func regular(path string) bool {
	a, e := attrs(path)
	return e == nil && a&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_OFFLINE) == 0
}
func (s *scanner) locate(dir, arch, name, assembly string) string {
	sys, cpu := "System32", "amd64"
	if arch == "x86" {
		sys, cpu = "SysWOW64", "x86"
	}
	if assembly != "" {
		local := filepath.Join(dir, assembly)
		if a, e := attrs(local); e == nil && a&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 && regular(filepath.Join(local, name)) {
			if s.image(filepath.Join(local, name)).arch == arch {
				return "本地程序集候选"
			}
		}
		for _, folder := range s.sxs[cpu+"_"+strings.ToLower(assembly)] {
			if regular(filepath.Join(folder, name)) {
				return "WinSxS 候选"
			}
		}
	}
	if s.win != "" && regular(filepath.Join(s.win, sys, name)) {
		return sys + " 有同名文件"
	}
	return ""
}

const (
	attention = iota
	unknown
	matched
	empty
)

func (s *scanner) diagnose(path string) (int, string) {
	level, detail, _ := s.analyze(path)
	return level, detail
}
func (s *scanner) analyze(path string) (int, string, []string) {
	var missing []string
	dir := filepath.Dir(path)
	root := s.image(path)
	if root.arch == "" {
		return unknown, "无法识别或读取 x86/x64 PE", nil
	}
	lines := []string{root.arch}
	if root.managed {
		lines[0] += " · .NET 元数据标记"
	}
	status := empty
	seen := map[string]bool{}
	notes := map[string]bool{}
	add := func(level int, msg string) {
		status = min(status, level)
		if !notes[msg] && len(lines) < 100 {
			notes[msg] = true
			lines = append(lines, msg)
		}
	}
	var walk func(string, peInfo, bool)
	walk = func(source string, p peInfo, optional bool) {
		if len(seen) >= 96 {
			add(unknown, "依赖数量超过上限")
			return
		}
		if done, ok := seen[source]; ok && (!done || optional) {
			return
		}
		seen[source] = optional
		if p.partial {
			add(unknown, source+" 部分信息无法解析")
		}
		for _, a := range p.assemblies {
			add(matched, source+" 声明 "+a+"（未验证绑定）")
		}
		for _, dep := range p.imports {
			name := dep.name
			if !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\:") || !strings.HasSuffix(name, ".dll") {
				continue
			}
			delayed := optional || dep.delay
			level := attention
			hint := ""
			if delayed {
				level = unknown
				hint = "（按需加载）"
			}
			label, assembly := family(name)
			context := source + " → " + name + " " + label + hint
			local := filepath.Join(dir, name)
			if regular(local) {
				child := s.image(local)
				switch {
				case child.arch == "":
					add(unknown, context+" 本地文件无法解析")
				case child.arch != p.arch:
					msg := context + " 本地架构不符 " + child.arch
					if sys := s.systemDLL(p.arch, name); name == "d3dcompiler_47.dll" && p.arch == "x64" && sys != "" && s.image(sys).arch == p.arch {
						add(matched, msg+"，系统有 64 位副本，能启动就无需处理")
					} else {
						add(level, msg)
					}
				default:
					if label != "" {
						add(matched, context+" 同目录匹配架构")
					}
					walk(name, child, delayed)
				}
			} else if label != "" {
				where := s.locate(dir, p.arch, name, assembly)
				if where == "" {
					add(level, context+" 常见位置未找到")
					if !delayed && !root.managed && !root.partial && !p.partial && s.win != "" {
						if _, e := os.Lstat(local); os.IsNotExist(e) {
							missing = append(missing, name)
						}
					}
				} else {
					add(matched, context+" "+where)
				}
			}
		}
	}
	walk(filepath.Base(path), root, false)
	return status, strings.Join(lines, "\n    "), missing
}

func scanReport(root string) (string, error) {
	root, e := filepath.Abs(root)
	if e != nil {
		return "", e
	}
	a, e := attrs(root)
	if e != nil {
		return "", e
	}
	if a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return "", fmt.Errorf("请直接选择实际文件或文件夹")
	}
	single := a&windows.FILE_ATTRIBUTE_DIRECTORY == 0
	if single && !strings.EqualFold(filepath.Ext(root), ".exe") {
		return "", fmt.Errorf("请选择 EXE 或游戏文件夹")
	}
	s := newScanner()
	self, _ := os.Executable()
	var groups [4][]string
	var special []string
	skipped, total := 0, 0
	truncated := false
	e = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			skipped++
			return nil
		}
		if d.IsDir() && d.Name() == workName {
			return filepath.SkipDir
		}
		if !d.IsDir() && (!strings.EqualFold(filepath.Ext(path), ".exe") || strings.EqualFold(self, path)) {
			return nil
		}
		flags, err := attrs(path)
		if err != nil || flags&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_OFFLINE) != 0 || d.Type()&os.ModeSymlink != 0 {
			skipped++
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if total >= 3000 {
			truncated = true
			return filepath.SkipAll
		}
		name, _ := filepath.Rel(root, path)
		if single {
			name = filepath.Base(path)
		}
		if note := specialEntry(path); note != "" {
			special = append(special, name+"    "+note)
		}
		level, detail := s.diagnose(path)
		groups[level] = append(groups[level], name+"    "+detail)
		total++
		return nil
	})
	if e != nil {
		return "", e
	}
	var b strings.Builder
	fmt.Fprintf(&b, "共 %d 个 EXE    建议核对 %d    待确认 %d    跳过路径 %d\n", total, len(groups[0]), len(groups[1]), skipped)
	if truncated {
		b.WriteString("达到 3000 个程序上限，请分目录检测。\n")
	}
	b.WriteString("只读体检 · 含启动器和工具。只看实际使用的入口，能正常玩的无需处理。\n仅查常见 VC++、旧 DirectX 与同目录依赖。无法判断动态加载和实际程序集绑定。\n")
	if total == 0 {
		b.WriteString("未找到可扫描的 EXE，请选择解压后的游戏目录。\n")
	}
	if len(special) > 0 {
		fmt.Fprintf(&b, "\n【支持专项检测 · 单独拖入 EXE 查看详情】\n%s\n", strings.Join(special, "\n"))
	}
	for i, label := range []string{"建议核对", "待确认或按需加载", "找到组件候选或程序集声明", "未发现已知运行库线索"} {
		if len(groups[i]) > 0 {
			fmt.Fprintf(&b, "\n【%s · %d】\n%s\n", label, len(groups[i]), strings.Join(groups[i], "\n\n"))
		}
	}
	return b.String(), nil
}

// Keep the bulk path separate from repair dialogs and registry queries.
func specialEntry(path string) string {
	if strings.EqualFold(filepath.Base(path), launcher) && checkGame(filepath.Dir(path)) == nil {
		return "繁星 · 繁中 v1.10"
	}
	switch identify(path, minoriSamples) {
	case "yorino":
		return "前奏诗 · 神风 V1.01"
	case "kamikaze":
		return "12月的夏娃 · 神风 V1.0"
	case "fengdi":
		return "12月的夏娃 · 枫笛 V1.51（只读）"
	}
	return ""
}

func (s *scanner) systemDLL(arch, name string) string {
	if s.win == "" {
		return ""
	}
	sys := "System32"
	if arch == "x86" {
		sys = "SysWOW64"
	}
	path := filepath.Join(s.win, sys, name)
	if regular(path) {
		return path
	}
	return ""
}
