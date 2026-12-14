package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	old := hashes
	hashes = map[string]string{}
	for name := range old {
		hashes[name] = fmt.Sprintf("%x", sha256.Sum256([]byte(name)))
	}
	t.Cleanup(func() { hashes = old })
	d := filepath.Join(t.TempDir(), "繁星 测试")
	if err := os.Mkdir(d, 0700); err != nil {
		t.Fatal(err)
	}
	return d
}
func fake(stage string) error {
	if err := os.Mkdir(target(stage, mfc), 0700); err != nil {
		return err
	}
	for n := range hashes {
		if err := os.WriteFile(target(stage, n), []byte(n), 0600); err != nil {
			return err
		}
	}
	return nil
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func want(t *testing.T, d string, s state) {
	t.Helper()
	got, err := inspect(d)
	must(t, err)
	if got != s {
		t.Fatalf("state %d, expected %d", got, s)
	}
}
func TestLifecycle(t *testing.T) {
	d := fixture(t)
	want(t, d, clean)
	must(t, install(d, fake))
	want(t, d, installed)
	if install(d, fake) == nil {
		t.Fatal("reinstalled")
	}
	must(t, os.Remove(target(d, sxs)))
	want(t, d, incomplete)
	must(t, restore(d))
	want(t, d, clean)
	must(t, install(d, fake))
	must(t, restore(d))
	files, e := os.ReadDir(d)
	must(t, e)
	if len(files) != 0 {
		t.Fatal(files)
	}
}
func TestKeepManual(t *testing.T) {
	d := fixture(t)
	must(t, fake(d))
	want(t, d, manual)
	if restore(d) == nil || install(d, fake) == nil {
		t.Fatal("modified unmanaged files")
	}
	want(t, d, manual)
}
func TestConflict(t *testing.T) {
	d := fixture(t)
	p := target(d, sxs)
	err := install(d, func(stage string) error { must(t, fake(stage)); return os.WriteFile(p, []byte("mine"), 0600) })
	if err == nil {
		t.Fatal("overwrote file")
	}
	b, e := os.ReadFile(p)
	must(t, e)
	if string(b) != "mine" {
		t.Fatal("changed")
	}
	if _, e = os.Stat(target(d, mfc)); !os.IsNotExist(e) {
		t.Fatal("rollback failed")
	}
}
func TestModified(t *testing.T) {
	d := fixture(t)
	must(t, install(d, fake))
	must(t, os.WriteFile(target(d, manifest), []byte("edited"), 0600))
	if restore(d) == nil {
		t.Fatal("removed edited files")
	}
	must(t, verify(target(d, sxs), hashes[sxs]))
}
func TestFailure(t *testing.T) {
	d := fixture(t)
	for _, fn := range []func(string) error{
		func(string) error { return errors.New("offline") },
		func(stage string) error {
			must(t, fake(stage))
			return os.WriteFile(target(stage, sxs), []byte("corrupt"), 0600)
		},
	} {
		if install(d, fn) == nil {
			t.Fatal("unexpected success")
		}
		entries, err := os.ReadDir(d)
		must(t, err)
		if len(entries) != 0 {
			t.Fatal(entries)
		}
	}
}
func TestUnknown(t *testing.T) {
	d := fixture(t)
	must(t, os.WriteFile(filepath.Join(d, launcher), []byte("unknown"), 0600))
	if checkGame(d) == nil {
		t.Fatal("unknown launcher accepted")
	}
}
