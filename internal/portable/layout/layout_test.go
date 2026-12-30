// SPDX-License-Identifier: MIT

package layout

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bonasusx5/internal/assets"
)

func TestGameCoreLayout(t *testing.T) {
	first, second := strings.Repeat("a", 64), strings.Repeat("2b", 32)
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	runtimeDir, game := t.TempDir(), t.TempDir()
	const lib = assets.PackagedGameCoreName
	bts := filepath.Join(game, "Assets", lib)
	mods := map[string]string{first: "Mod 4.4", second: "Żubr - Dawn"}
	variant := strings.Repeat("3b", 32)
	mods[variant] = mods[second] + "/.GameCores/" + variant
	index, err := json.Marshal(mods)
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(runtimeDir, "defaults", "gamecore-mods.json"), index)
	for dll, name := range mods {
		write(filepath.Join(game, "Mods", name, "Assets", lib), []byte(dll))
	}
	launcher := filepath.Join(game, "BonasusX5")

	write(filepath.Join(runtimeDir, "gamecores", "Assets", lib), []byte("old"))
	bootstrap, err := Bind(runtimeDir, launcher)
	if err != nil || bootstrap.Stock() != bts {
		t.Fatalf("first run binding: %+v, %v", bootstrap, err)
	}
	if _, err := os.Stat(bootstrap.Stock()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected BTS provider: %v", err)
	}
	write(bts, []byte("base"))
	bound, err := Open(runtimeDir)
	if err != nil || bound == nil || bound.Launcher != launcher {
		t.Fatalf("reopened layout %+v, %v", bound, err)
	}
	if got := bound.Stock(); got != bts {
		t.Fatalf("BTS %q, want %q (%v)", got, bts, err)
	}
	for dll := range mods {
		got, err := os.ReadFile(bound.Mod(dll))
		if err != nil || string(got) != dll {
			t.Fatalf("wrong provider %q for %s (%v)", got, dll, err)
		}
	}
	if _, err := os.Stat(filepath.Join(game, "mod-gamecores")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("digest index escaped the temporary runtime: %v", err)
	}
}

func TestRejectInvalidGameCoreIndex(t *testing.T) {
	cores := t.TempDir()
	if err := os.Mkdir(filepath.Join(cores, "Assets"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cores, "Assets", assets.PackagedGameCoreName), nil, 0600); err != nil {
		t.Fatal(err)
	}
	dll := strings.Repeat("c", 64)
	for _, pair := range [][2]string{{"../bad", "Test"}, {dll, ""}, {dll, ".."}, {dll, "."}, {dll, "bad."}, {dll, "bad "}, {dll, "C:x"}, {dll, "/tmp"}, {dll, "a/b"}, {dll, `a\b`},
		{dll, "../.GameCores/" + dll}, {dll, "Mod/.GameCores/" + strings.Repeat("d", 64)}} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "defaults"), 0700); err != nil {
			t.Fatal(err)
		}
		index, err := json.Marshal(map[string]string{pair[0]: pair[1]})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "defaults", "gamecore-mods.json"), index, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Bind(dir, filepath.Join(cores, "BonasusX5")); err == nil {
			t.Fatalf("accepted invalid mapping %q", pair)
		}
	}
}
