package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixturePE(x64 bool, normal, delayed string) []byte {
	b := make([]byte, 2048)
	put := func(i, n int) { binary.LittleEndian.PutUint32(b[i:], uint32(n)) }
	copy(b, "MZ")
	put(60, 64)
	put(64, 0x4550)
	opt, base := 88, 96
	put(68, 0x1014c)
	put(opt, 0x10b)
	if x64 {
		put(68, 0x18664)
		put(opt, 0x20b)
		base = 112
	}
	put(84, base+128)
	dd := opt + base
	put(dd-4, 16)
	sec := dd + 128
	put(sec+12, 4096)
	put(sec+16, 1536)
	put(sec+20, 512)
	if normal != "" {
		put(dd+8, 4096)
		put(512+12, 4300)
		copy(b[716:], normal)
	}
	if delayed != "" {
		put(dd+104, 4200)
		put(616, 1)
		put(620, 4400)
		copy(b[816:], delayed)
	}
	put(dd+16, 4608)
	put(dd+20, 512)
	for i := 0; i < 3; i++ {
		pos := 1024 + i*24
		put(pos+12, 1<<16)
		put(pos+16, 24)
		if i < 2 {
			put(pos+20, 1<<31+(i+1)*24)
		} else {
			put(pos+20, 72)
		}
	}
	body := `<assembly><dependency><dependentAssembly><assemblyIdentity name="Microsoft.VC90.MFC" version="9.0.21022.8"/></dependentAssembly></dependency></assembly>`
	put(1096, 4708)
	put(1100, len(body))
	copy(b[1124:], body)
	return b
}
func TestDependencyPE(t *testing.T) {
	for _, wide := range []bool{true, false} {
		b := fixturePE(wide, "A.DLL", "XINPUT1_3.dll")
		p := parseImage(bytes.NewReader(b))
		if p.partial || p.arch == "" || (p.arch == "x64") != wide || len(p.imports) != 2 || p.imports[0].name != "a.dll" || !p.imports[1].delay || len(p.assemblies) != 1 || p.assemblies[0] != "Microsoft.VC90.MFC 9.0.21022.8" {
			t.Fatalf("%+v", p)
		}
		for i := 0; i < len(b); i += 7 {
			parseImage(bytes.NewReader(b[:i]))
		}
	}
}
func TestLibraryReadOnly(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "星 空・あ")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	save := func(name string, b []byte) string {
		path := filepath.Join(dir, name)
		if e := os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
		return path
	}
	original := fixturePE(false, "a.dll", "d3dx9_43.dll")
	exe := save("入口.EXE", original)
	save("a.dll", fixturePE(false, "b.dll", ""))
	save("b.dll", fixturePE(false, "a.dll", ""))
	s := &scanner{}
	level, note := s.diagnose(exe)
	if level != unknown || !strings.Contains(note, "按需加载") {
		t.Fatal(level, note)
	}
	save("b.dll", fixturePE(true, "", ""))
	save("损坏.exe", []byte("MZ"))
	report, err := scanReport(root)
	if err != nil || !strings.Contains(report, "共 2 个 EXE") || !strings.Contains(report, "架构不符 x64") || strings.Contains(report, root) || !strings.Contains(report, "星 空・あ") {
		t.Fatal(err, report)
	}
	after, e := os.ReadFile(exe)
	files, _ := os.ReadDir(dir)
	if e != nil || !bytes.Equal(after, original) || len(files) != 4 {
		t.Fatal("scan changed fixture")
	}
	save("a.dll", fixturePE(false, "mfc90.dll", ""))
	s = &scanner{}
	if level, note = s.diagnose(exe); level != attention || !strings.Contains(note, "VC++ 2008 MFC 常见位置未找到") {
		t.Fatal(level, note)
	}
}
func FuzzPE(f *testing.F) {
	f.Add(fixturePE(true, "engine.dll", "msvcp140.dll"))
	f.Add([]byte("MZ"))
	f.Fuzz(func(t *testing.T, b []byte) { parseImage(bytes.NewReader(b)) })
}
