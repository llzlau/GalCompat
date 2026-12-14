package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMicrosoft(t *testing.T) {
	if os.Getenv("GALCOMPAT_NETWORK") != "1" {
		t.Skip("set GALCOMPAT_NETWORK=1 to verify Microsoft downloads")
	}
	d := t.TempDir()
	if err := prepare(d); err != nil {
		t.Fatal(err)
	}
	for n, h := range hashes {
		p := filepath.Join(d, mfc, n)
		if n == sxs {
			p = filepath.Join(d, n)
		}
		if err := verify(p, h); err != nil {
			t.Fatal(err)
		}
	}
}
