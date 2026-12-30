// SPDX-License-Identifier: MIT

package corepackage

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestVersionsRequireTheSameContract(t *testing.T) {
	pub, secret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key := hex.EncodeToString(pub)
	p, base, _ := fixture(t)
	prev := p.Packages[0]
	update := prev
	update.Release = "gc-10"
	update.Image = checksum([]byte("next build"))
	update.Signature = hex.EncodeToString(ed25519.Sign(secret, update.approval(base)))
	repack := prev
	repack.Release = "gc-12"
	repack.SHA = checksum([]byte("new notices"))
	p.Packages = []archive{repack, update, prev}
	idx, err := parseIndex(catalog(t, p))
	if err != nil {
		t.Fatal(err)
	}
	got := idx.versions(base, key)
	if len(got) != 2 || got[0].Image != update.Image || got[1].Image != base.Image || got[1].Number() != 9 {
		t.Fatalf("versions=%+v", got)
	}
	if len(idx.Versions(base)) != 1 {
		t.Fatal("unapproved update served as a release")
	}
	if err := idx.InstallVersion(t.Context(), t.TempDir(), base, update.Image); err == nil {
		t.Fatal("unapproved installation")
	}
	for _, bad := range []Build{
		{ID: "other", DLL: base.DLL, Image: base.Image},
		{ID: base.ID, DLL: checksum(nil), Image: base.Image},
		{ID: base.ID, DLL: base.DLL, Image: checksum(nil)},
	} {
		if update.approved(bad, key) {
			t.Fatalf("borrowed approval for %+v", bad)
		}
	}
	for _, change := range []func(*archive){
		func(a *archive) { a.Release = "gc-11" }, func(a *archive) { a.SHA = checksum(nil) }, func(a *archive) { a.Size++ },
		func(a *archive) { a.Image = checksum(nil) }, func(a *archive) { a.OS = "other" }, func(a *archive) { a.Arch = "other" },
	} {
		copy := update
		change(&copy)
		if copy.approved(base, key) {
			t.Fatalf("different package accepted: %+v", copy)
		}
	}
	home := t.TempDir()
	root, err := os.OpenRoot(home)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = got[0].Build.store(t.Context(), home, []byte("zip"), []byte("next build"), update); err != nil {
		t.Fatal(err)
	}
	if v, err := base.installed(root, update.Image, key); err != nil || v != got[0] {
		t.Fatalf("offline approval: %+v %v", v, err)
	}
	if err = base.Select(home, update.Image); err == nil {
		t.Fatal("accepted a different publisher")
	}
}

func TestSelectionScopedToSDK(t *testing.T) {
	record, base, lib := fixture(t)
	home := t.TempDir()
	if err := base.store(t.Context(), home, []byte("zip"), lib, record.Packages[0]); err != nil {
		t.Fatal(err)
	}
	all, err := base.Installed(home)
	if err != nil || len(all) != 1 || all[0].Image != base.Image {
		t.Fatal(all, err)
	}
	if err = base.Select(home, base.Image); err != nil {
		t.Fatal(err)
	}
	if v, err := base.Selected(home); err != nil || v != all[0] {
		t.Fatal(v, err)
	}
	other := base
	other.Image = checksum([]byte("other SDK revision"))
	if v, err := other.Selected(home); err != nil || v.Image != "" {
		t.Fatalf("inherited selection %+v, %v", v, err)
	}
	if err = base.Select(home, checksum(nil)); err == nil {
		t.Fatal("nonexistent version selected")
	}
	if v, err := base.Selected(home); err != nil || v != all[0] {
		t.Fatalf("lost previous version %+v, %v", v, err)
	}
	if err = base.Select(home, ""); err != nil {
		t.Fatal(err)
	}
	if v, err := base.Selected(home); err != nil || v.Image != "" {
		t.Fatal(v, err)
	}
	path, _ := base.Library(home)
	if _, err := os.Stat(path); err != nil {
		t.Fatal("removed the library on deselection", err)
	}
	if err = os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = base.Select(home, base.Image); err == nil {
		t.Fatal("selected a damaged library")
	}
	if all, err := base.Installed(home); err != nil || len(all) != 0 {
		t.Fatalf("offered a damaged library: %v, %v", all, err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = base.Select(home, base.Image); err == nil {
		t.Fatal("selected a missing library")
	}
	if v, err := base.Selected(home); err != nil || v.Image != "" {
		t.Fatalf("wrote an invalid selection: %v %v", v, err)
	}
	if err = os.WriteFile(filepath.Join(home, base.selection()), []byte("../unexpected"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = base.Selected(home); err == nil {
		t.Fatal("invalid activation record")
	}
}

func TestVariantPreferenceIsSeparateFromBuildSelection(t *testing.T) {
	_, b, _ := fixture(t)
	other := b
	other.DLL = checksum([]byte("other original DLL"))
	home := filepath.Join(t.TempDir(), "GameCores")
	check := func(b Build, want string) {
		t.Helper()
		if got, err := b.Variant(home); err != nil || got != want {
			t.Fatalf("variant = %q, %v, want %q", got, err, want)
		}
	}
	check(b, b.DLL)
	source := Build{DLL: b.DLL}
	check(source, b.DLL)
	if err := b.SelectVariant(home, other.DLL); err != nil {
		t.Fatal(err)
	}
	check(b, other.DLL)
	check(source, other.DLL)
	check(other, other.DLL)
	if v, err := b.Selected(home); err != nil || v.Image != "" {
		t.Fatalf("unexpected build selection %v, %v", v, err)
	}
	if err := b.SelectVariant(home, "../other"); err == nil {
		t.Fatal("invalid variant persisted")
	}
	check(b, other.DLL)
	if err := b.SelectVariant(home, b.DLL); err != nil {
		t.Fatal(err)
	}
	check(b, b.DLL)
	if err := os.WriteFile(filepath.Join(home, b.variantPath()), []byte(other.DLL+"\n"+b.DLL), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Variant(home); err == nil {
		t.Fatal("ambiguous preference accepted")
	}
}
