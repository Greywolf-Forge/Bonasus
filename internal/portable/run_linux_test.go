//go:build linux && amd64

// SPDX-License-Identifier: MIT

package portable

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPortableOffline(t *testing.T) {
	for _, args := range [][]string{{"--offline"}, {"--check", "--offline", "--mod", "Example"}} {
		o, err := parse(args, io.Discard)
		if err != nil || !o.offline {
			t.Fatal(args, err)
		}
	}
}

func TestPortableGameRenderer(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{nil, "vulkan"},
		{[]string{"--renderer", "vulkan"}, "vulkan"},
		{[]string{"--renderer=opengl"}, "opengl"},
		{[]string{"--mod", "Example", "--load", "test.save", "--renderer", "opengl"}, "opengl"},
	} {
		opts, err := parse(tt.args, io.Discard)
		if err != nil {
			t.Fatalf("parse %q: %v", tt.args, err)
		}
		p := player{data: t.TempDir()}
		args := p.arguments(opts, "run")
		i := slices.Index(args, "--renderer")
		if i < 0 || i+1 >= len(args) || args[i+1] != tt.want || slices.Contains(args[i+2:], "--renderer") {
			t.Errorf("renderer for %q: got %q, want %s", tt.args, args, tt.want)
		}
	}
}

func TestPortableWaterSource(t *testing.T) {
	t.Setenv("X5_UNRELATED_SETTING", "host")
	t.Setenv("X5_PACKAGE_VERSION", "stale")
	var p player
	for _, root := range []string{"", "relative/path", "/another library/Civilization IV Colonization"} {
		t.Setenv("X5_COLONIZATION_ROOT", root)
		env := p.environment("/runtime", "/game/Assets/core.so", "/game", "test-package")
		if slices.Contains(env, "X5_COLONIZATION_ROOT="+root) != filepath.IsAbs(root) ||
			!slices.Contains(env, "X5_PACKAGE_VERSION=test-package") || slices.Contains(env, "X5_PACKAGE_VERSION=stale") ||
			slices.Contains(env, "X5_UNRELATED_SETTING=host") {
			t.Fatalf("unexpected environment propagation for %q", root)
		}
	}
}

func TestPlayerFirstStart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	for _, name := range []string{"XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, "")
	}
	p, err := playerPaths()
	if err != nil {
		t.Fatal(err)
	}
	if a := p.arguments(options{check: true}, ""); slices.Contains(a, "--personal-dir") || a[0] != "check-installation" {
		t.Fatal(a)
	}
	for i, value := range []string{"one", "two"} {
		if _, err = p.session(); err != nil {
			t.Fatal(err)
		}
		if err = PreparePlayer(func() ([]byte, error) {
			if i != 0 {
				t.Fatal("read the SDK when a player profile already exists")
			}
			return []byte(value), nil
		}); err != nil {
			t.Fatal(err)
		}
		ini := filepath.Join(p.personal(), "CivilizationIV.ini")
		if i == 0 {
			if found, err := os.ReadFile(ini); err != nil || !bytes.Contains(found, []byte("\r\nFullScreen = 1\r\n")) {
				t.Fatalf("initial fullscreen mode %q, %v", found, err)
			}
			if err = os.WriteFile(ini, []byte("my ini"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		for name, want := range map[string]string{
			filepath.Join(p.data, "local", "Profiles", "Default Profile.pfl"): "one",
			ini: "my ini",
		} {
			if b, err := os.ReadFile(name); err != nil || string(b) != want {
				t.Fatalf("%s: %q, %v", name, b, err)
			}
		}
	}
	a := p.arguments(options{check: true, mod: "Example"}, "")
	if !slices.Contains(a, "--personal-dir") || !slices.Contains(a, "Example") {
		t.Fatal(a)
	}
}

func TestRuntimeEntries(t *testing.T) {
	for _, tc := range []struct {
		name string
		bad  bool
	}{
		{"lib/example.so", false}, {"notices/doc.txt", false}, {"../escape", true},
		{"/absolute", true}, {"lib/../escape", true}, {"bin/bwrap", true},
	} {
		var buf bytes.Buffer
		writer := zip.NewWriter(&buf)
		entry, err := writer.Create(tc.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(entry, "regular file"); err != nil {
			t.Fatal(err)
		}
		if err = writer.Close(); err != nil {
			t.Fatal(err)
		}
		z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		err = unfold(z, out, false)
		if (err != nil) != tc.bad {
			t.Fatalf("entry %q: %v", tc.name, err)
		}
		if tc.bad {
			continue
		}
		if strings.HasPrefix(tc.name, "notices/") {
			if _, err = os.Stat(filepath.Join(out, tc.name)); !os.IsNotExist(err) {
				t.Fatal("documentation extracted on ordinary start")
			}
			if err = unfold(z, out, true); err != nil {
				t.Fatal(err)
			}
		} else if err = unfold(z, out, false); err == nil {
			t.Fatal("replaced existing runtime file")
		}
		if b, err := os.ReadFile(filepath.Join(out, tc.name)); err != nil || string(b) != "regular file" {
			t.Fatal(string(b), err)
		}
	}
}

func TestRefuseDamagedRuntime(t *testing.T) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	f, err := writer.CreateHeader(&zip.FileHeader{Name: "lib/module.so", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("private library bytes")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	image := bytes.Replace(buf.Bytes(), []byte("private"), []byte("altered"), 1)
	z, err := zip.NewReader(bytes.NewReader(image), int64(len(image)))
	if err != nil {
		t.Fatal(err)
	}
	if err := unfold(z, t.TempDir(), false); !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("bad checksum: %v", err)
	}
}

func TestPortableRoot(t *testing.T) {
	t.Setenv("X5_CIV4_ROOT", "")
	root := t.TempDir()
	bts := filepath.Join(root, "Beyond the Sword")
	if err := os.Mkdir(bts, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bts, "Civ4BeyondSword.exe"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parse([]string{"--load", "example.save"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err = o.resolve(filepath.Join(bts, "BonasusX5")); err != nil || o.root != root || !filepath.IsAbs(o.load) {
		t.Fatal(o, err)
	}
	t.Setenv("X5_CIV4_ROOT", "/Steam installations/Civ4")
	for _, root := range []string{"", "/other/Żubr"} {
		var args []string
		if root != "" {
			args = []string{"--civ4", root}
		} else {
			root = os.Getenv("X5_CIV4_ROOT")
		}
		opt, err := parse(args, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		if err := opt.resolve(filepath.Join(bts, "BonasusX5")); err != nil || opt.root != root {
			t.Fatalf("explicit installation: got %q, want %q (%v)", opt.root, root, err)
		}
	}
	for _, args := range [][]string{
		{"--check", "--load", "example.save"},
		{"--check", "--renderer", "vulkan"},
		{"--renderer", "auto"},
		{"--renderer="},
		{"--check", "--notices", "docs"},
		{"--version", "--check"},
		{"--mod", "example", "--version"},
		{"--load", "example.save", "--notices", "docs"},
	} {
		if _, err = parse(args, io.Discard); err == nil {
			t.Fatalf("ambiguous request: %q", args)
		}
	}
}

func TestExecutablePayload(t *testing.T) {
	if mode, prepare := entryMode("bonasus"); mode != 0500 || prepare == nil {
		t.Fatal("missing host permissions or interpreter")
	}
	if mode, prepare := entryMode("bonasusx5"); mode != 0400 || prepare != nil {
		t.Fatal("obsolete payload should be inert")
	}
}
