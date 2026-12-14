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
			report, err := minoriReport(d, samples, func(dir string) string { called = true; return "测试路径" })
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
