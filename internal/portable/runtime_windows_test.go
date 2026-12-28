// SPDX-License-Identifier: MIT

package portable

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"bonasusx5/internal/portable/layout"
)

func TestWindowsRuntimeLifetime(t *testing.T) {
	makeImage := func(extra string) string {
		t.Helper()
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		for name, data := range map[string]string{
			"defaults/gamecore-mods.json": "{}",
			"X5Host.exe":                  "host",
			extra:                         "entry",
		} {
			f, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(f, data); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	base := t.TempDir()
	launcher := filepath.Join(t.TempDir(), "Zażółć 世界", "BonasusX5.exe")
	assets := filepath.Join(filepath.Dir(launcher), "Assets")
	if err := os.MkdirAll(assets, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, "X5GameCore.dll"), []byte("stock"), 0600); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("host stopped")
	start := func(dir string) error {
		l, err := layout.Open(dir)
		if err != nil || l == nil || l.Launcher != launcher {
			t.Fatalf("layout %v, %v", l, err)
		}
		data, err := os.ReadFile(l.Stock())
		if err != nil || string(data) != "stock" {
			t.Fatalf("provider %q, %v", data, err)
		}
		return stop
	}
	for _, entry := range []string{"Lib/package.py", "../outside", "Lib/../bad", "file:bad", `Lib\..\bad`, "aux.txt"} {
		err := WithRuntime(makeImage(entry), launcher, base, start)
		if err == nil || errors.Is(err, stop) != (entry == "Lib/package.py") {
			t.Fatalf("%q: %v", entry, err)
		}
		if files, err := os.ReadDir(base); err != nil || len(files) != 0 {
			t.Fatalf("cleanup after %q: %v, %v", entry, files, err)
		}
	}
}
