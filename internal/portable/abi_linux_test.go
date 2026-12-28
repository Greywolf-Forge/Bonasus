//go:build linux && amd64

// SPDX-License-Identifier: MIT

package portable

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingSystemRuntimePreservesArchive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, loader)
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("bundled"), 0500); err != nil {
		t.Fatal(err)
	}
	if err := bindSystemABI(dir, filepath.Join(dir, "absent", filepath.Base(loader))); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "bundled" {
		t.Fatalf("bundled loader changed: %q, %v", b, err)
	}
}

func TestSystemRuntimeAsAUnit(t *testing.T) {

	system := os.Getenv("X5_TEST_GLIBC")
	if system == "" {
		path, err := filepath.EvalSymlinks("/lib64/" + filepath.Base(loader))
		if err != nil || filepath.Base(path) != filepath.Base(loader) {
			t.Skip("no system glibc")
		}
		system = filepath.Dir(path)
	}
	names := []string{filepath.Base(loader), "libc.so.6", "libm.so.6", "libmvec.so.1",
		"libpthread.so.0", "libdl.so.2", "libresolv.so.2", "librt.so.1"}
	for _, missing := range []string{"libm.so.6", ""} {
		dir := t.TempDir()
		temp := filepath.Join(dir, "lib")
		host := t.TempDir()
		if err := os.Mkdir(temp, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			lib := filepath.Join(system, name)
			if err := os.Symlink(lib, filepath.Join(temp, name)); err != nil {
				t.Fatal(err)
			}
			if name != missing {
				data, err := os.ReadFile(lib)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(host, name), data, 0500); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := bindSystemABI(dir, filepath.Join(host, filepath.Base(loader))); err != nil {
			t.Fatal(err)
		}
		want := host
		if missing != "" {
			want = system
		}
		for _, name := range names {
			if got, err := os.Readlink(filepath.Join(temp, name)); err != nil || got != filepath.Join(want, name) {
				t.Errorf("missing %q, %s: got %q (%v), want directory %s", missing, name, got, err, want)
			}
		}
	}
}
