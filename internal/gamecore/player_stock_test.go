// SPDX-License-Identifier: MIT

package gamecore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"bonasusx5/internal/assets"
)

func TestScenarioDownloads(t *testing.T) {
	player, home := t.TempDir(), t.TempDir()
	var scenarios []rulesPair
	for _, p := range ports {
		if p.btsScenario != "" {
			scenarios = append(scenarios, p)
		}
	}
	if len(scenarios) == 0 {
		t.Skip("player without BTS scenario modules")
	}
	rows := []assets.ModRules{
		{DLL: assets.RulesFile{Base: true, SHA256: StockRetailSHA}},
		{Name: scenarios[0].btsScenario, DLL: assets.RulesFile{SHA256: andRetailSHA}},
		{DLL: assets.RulesFile{SHA256: "unknown"}},
	}
	scan := func() ([]assets.ModRules, error) { return rows, nil }
	check := func(want ...rulesPair) {
		t.Helper()
		got, err := scenarioDownloads(player, home, scan)
		if err != nil || len(got) != len(want) {
			t.Fatalf("got %+v (%v), want %d", got, err, len(want))
		}
		for i, w := range want {
			if got[i].Name != w.btsScenario || got[i].Build != distribution(w.retail) || got[i].Image == "" {
				t.Fatalf("unexpected package %+v for %s", got[i], w.adapter)
			}
		}
	}
	check(scenarios...)
	for j, p := range scenarios {
		dll := assets.RulesFile{SHA256: p.retail}
		rows = append(rows, assets.ModRules{DLL: dll, Err: errors.New("bad mod")})
		check(scenarios[j:]...)
		installed := assets.ModRules{Name: "renamed", DLL: dll, Directory: t.TempDir()}
		rows = append(rows, installed, installed)
		check(scenarios[j:]...)
		native := filepath.Join(installed.Directory, assets.PackagedGameCoreName)
		if err := os.WriteFile(native, []byte("user-installed"), 0600); err != nil {
			t.Fatal(err)
		}
		check(scenarios[j+1:]...)
		if err := os.Remove(native); err != nil {
			t.Fatal(err)
		}
		check(scenarios[j:]...)
		path, err := distribution(p.retail).Library(home)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("cached"), 0600); err != nil {
			t.Fatal(err)
		}
		check(scenarios[j+1:]...)
	}
	scan = func() ([]assets.ModRules, error) { t.Fatal("unnecessary scan"); return nil, nil }
	check()
}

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
