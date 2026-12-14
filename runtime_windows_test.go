package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimePlans(t *testing.T) {
	dir := t.TempDir()
	sys := t.TempDir()
	s := &scanner{win: sys}
	exe := filepath.Join(dir, "入口.exe")
	save := func(path string, data []byte) {
		t.Helper()
		if e := os.WriteFile(path, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	for _, tc := range []struct {
		wide                       bool
		arch, folder, dll, version string
	}{
		{false, "x86", "SysWOW64", "msvcr100.dll", "2010"},
		{true, "x64", "System32", "msvcp140.dll", "v14"},
	} {
		save(exe, fixturePE(tc.wide, "engine.dll", "vcomp100.dll"))
		save(filepath.Join(dir, "engine.dll"), fixturePE(tc.wide, tc.dll, ""))
		plans := s.plans(exe)
		if len(plans) != 1 || plans[0].arch != tc.arch || plans[0].version != tc.version || len(plans[0].needs) != 1 || plans[0].needs[0] != tc.dll {
			t.Fatal(plans)
		}
		folder := filepath.Join(sys, tc.folder)
		if err := os.Mkdir(folder, 0700); err != nil {
			t.Fatal(err)
		}
		save(filepath.Join(folder, tc.dll), fixturePE(tc.wide, "", ""))
		if p := s.plans(exe); len(p) != 0 {
			t.Fatal(p)
		}
		save(filepath.Join(dir, tc.dll), fixturePE(!tc.wide, "", ""))
		if level, _ := s.diagnose(exe); level != attention {
			t.Fatal("unverified conflict suppressed")
		}
	}
	save(exe, fixturePE(true, "d3dcompiler_47.dll", ""))
	save(filepath.Join(dir, "d3dcompiler_47.dll"), fixturePE(false, "", ""))
	if level, _ := s.diagnose(exe); level != attention {
		t.Fatal("missing fallback ignored")
	}
	save(filepath.Join(sys, "System32", "d3dcompiler_47.dll"), fixturePE(true, "", ""))
	if level, _ := s.diagnose(exe); level == attention {
		t.Fatal("system fallback ignored")
	}
	for _, dll := range []string{"..\\msvcr100.dll", "unknown.dll", "vcruntime140d.dll", "mfc90.dll", "xinput1_3.dll"} {
		save(exe, fixturePE(false, dll, "msvcp140.dll"))
		if p := s.plans(exe); len(p) != 0 {
			t.Fatal(p)
		}
	}
}
func TestFailedDownload(t *testing.T) {
	var path string
	sentinel := errors.New("interrupted")
	err := packageFor("2010", "x86").install(func(_, file, _ string) error {
		path = file
		if e := os.WriteFile(file, []byte("partial"), 0600); e != nil {
			t.Fatal(e)
		}
		return sentinel
	}, func(string) error { t.Fatal("launched on failed download"); return nil })
	if err != sentinel {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
func TestRuntimeDownloads(t *testing.T) {
	if os.Getenv("GALCOMPAT_NETWORK") != "1" {
		t.Skip("opt-in network test")
	}
	for _, v := range []string{"2010", "v14"} {
		for _, a := range []string{"x86", "x64"} {
			t.Run(v+a, func(t *testing.T) {
				t.Parallel()
				k := packageFor(v, a)
				if err := k.install(fetch, func(file string) error { return verify(file, k.hash) }); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
