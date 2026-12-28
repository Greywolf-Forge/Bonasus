// SPDX-License-Identifier: MIT

package gamecore

import (
	"os"
	"path/filepath"
	"testing"

	"bonasusx5/internal/assets"
)

func TestPlayerStock(t *testing.T) {
	home := t.TempDir()
	installed := filepath.Join(t.TempDir(), assets.PackagedGameCoreName)
	b := distribution(StockRetailSHA)
	if b != distribution(StockSteamSHA) || b.Image == "" {
		t.Fatal("BTS editions must share one approved package")
	}
	cached, err := b.Library(home)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string, invalid bool) {
		t.Helper()
		path, e := PlayerStock(installed, home)
		if path != want || (e != nil) != invalid {
			t.Fatalf("got %q, %v, want %q, invalid=%t", path, e, want, invalid)
		}
	}
	check("", false)
	if err = os.MkdirAll(cached, 0700); err != nil {
		t.Fatal(err)
	}
	check("", true)
	if err = os.Remove(cached); err != nil {
		t.Fatal(err)
	}

	put := func(path string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("unapproved"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(cached)
	check(cached, false)
	if err = os.Mkdir(installed, 0700); err != nil {
		t.Fatal(err)
	}
	check("", true)
	if err = os.Remove(installed); err != nil {
		t.Fatal(err)
	}
	put(installed)
	check(installed, false)
	if _, err := PlayerStock("", home); err == nil {
		t.Error("accepted an unbound launcher")
	}
}
