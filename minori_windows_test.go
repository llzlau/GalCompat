package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMinori(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  []string
		reg   bool
	}{
		{"renamed", map[string]string{"前奏 诗.exe": "yorino", "MinoriPatch.dll": "fixed"}, []string{"神风 V1.01", "前奏 诗.exe", "防乱码补丁"}, false},
		{"original", map[string]string{"China.exe": "yorino", "MinoriPatch.dll": "original"}, []string{"原版汉化"}, false},
		{"missing", map[string]string{"China.exe": "yorino"}, []string{"缺少 MinoriPatch.dll"}, false},
		{"both", map[string]string{"枫.exe": "fengdi", "神.exe": "kamikaze", "启动.exe": "loader", "MinoriPatch.dll": "eveDLL", "minori_win10_fix.dll": "font"}, []string{"枫笛 V1.51", "神风 V1.0", "字体补丁已识别", "找不到 12eve_chs.exe", "测试路径"}, true},
		{"wrong target", map[string]string{"12eve_CHS.exe": "fengdi", "神.exe": "kamikaze", "启动.exe": "loader"}, []string{"是枫笛版", "缺少 minori_win10_fix.dll"}, true},
		{"correct target", map[string]string{"12eve_chs.exe": "kamikaze", "启动.exe": "loader"}, []string{"目标匹配神风版"}, false},
		{"unknown", map[string]string{"China.exe": "unknown", "MinoriPatch.dll": "fixed"}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := t.TempDir()
			var samples []sample
			for name, role := range tc.files {
				data := []byte(role)
				must(t, os.WriteFile(filepath.Join(d, name), data, 0600))
				if role != "unknown" {
					samples = append(samples, sample{int64(len(data)), fmt.Sprintf("%x", sha256.Sum256(data)), role})
				}
			}
			called := false
			found, err := minoriFiles(d, samples)
			report := describe(d, samples, func(dir string) string { called = true; return "测试路径" }, found)
			must(t, err)
			if called != tc.reg || (tc.want == nil && report != "") {
				t.Fatal(report)
			}
			for _, s := range tc.want {
				if !strings.Contains(report, s) {
					t.Errorf("missing %q in %s", s, report)
				}
			}
			list, err := os.ReadDir(d)
			must(t, err)
			if len(list) != len(tc.files) {
				t.Fatal("directory changed")
			}
			for name, role := range tc.files {
				b, e := os.ReadFile(filepath.Join(d, name))
				must(t, e)
				if string(b) != role {
					t.Fatal("file changed")
				}
			}
		})
	}
}

func TestLocalRepair(t *testing.T) {
	var samples []sample
	for _, role := range []string{"original", "fixed", "kamikaze", "font", "loader", "eveDLL", "fengdi"} {
		samples = append(samples, sample{int64(len(role)), fmt.Sprintf("%x", sha256.Sum256([]byte(role))), role})
	}
	t.Run("backup and undo", func(t *testing.T) {
		d := t.TempDir()
		p := minoriPlan{dir: d, replace: true}
		orig := filepath.Join(d, patchDLL)
		must(t, os.WriteFile(orig, []byte("original"), 0600))
		must(t, p.apply(map[string][]byte{patchDLL: []byte("fixed")}, samples))
		if identify(orig, samples) != "fixed" {
			t.Fatal("not installed")
		}
		must(t, restoreMinori(d, samples))
		if identify(orig, samples) != "original" {
			t.Fatal("lost original")
		}
	})
	t.Run("missing backup", func(t *testing.T) {
		d := t.TempDir()
		p := minoriPlan{dir: d, replace: true}
		orig := filepath.Join(d, patchDLL)
		must(t, os.WriteFile(orig, []byte("original"), 0600))
		must(t, p.apply(map[string][]byte{patchDLL: []byte("fixed")}, samples))
		must(t, os.Remove(filepath.Join(d, workName, backupName)))
		if restoreMinori(d, samples) == nil || identify(orig, samples) != "fixed" {
			t.Fatal("removed patch without backup")
		}
	})
	t.Run("wrong version", func(t *testing.T) {
		d := t.TempDir()
		p := minoriPlan{dir: d}
		if p.apply(map[string][]byte{patchDLL: []byte("bad")}, samples) == nil {
			t.Fatal("accepted unknown patch")
		}
		if files, _ := os.ReadDir(d); len(files) != 0 {
			t.Fatal(files)
		}
	})
	kit := map[string][]byte{eveTarget: []byte("kamikaze"), fontDLL: []byte("font"), loaderEXE: []byte("loader")}
	t.Run("keep fengdi", func(t *testing.T) {
		d := t.TempDir()
		p := minoriPlan{dir: d}
		target := filepath.Join(d, eveTarget)
		must(t, os.WriteFile(target, []byte("fengdi"), 0600))
		if p.apply(kit, samples) == nil || identify(target, samples) != "fengdi" {
			t.Fatal("overwrote target")
		}
	})
	t.Run("rollback", func(t *testing.T) {
		d := t.TempDir()
		p := minoriPlan{dir: d}
		must(t, os.WriteFile(filepath.Join(d, loaderEXE), []byte("other"), 0600))
		if p.apply(kit, samples) == nil {
			t.Fatal("expected conflict")
		}
		if files, _ := os.ReadDir(d); len(files) != 1 || files[0].Name() != loaderEXE {
			t.Fatal(files)
		}
	})
	t.Run("user replaced file", func(t *testing.T) {
		d := t.TempDir()
		p := minoriPlan{dir: d}
		must(t, p.apply(kit, samples))
		name := filepath.Join(d, fontDLL)
		must(t, os.Remove(name))
		must(t, os.WriteFile(name, kit[fontDLL], 0600))
		if restoreMinori(d, samples) == nil {
			t.Fatal("removed a replacement")
		}
		if files, _ := os.ReadDir(d); len(files) != 4 {
			t.Fatal(files)
		}
	})
}
