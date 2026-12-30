// SPDX-License-Identifier: MIT

package corepackage

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"bonasusx5/internal/assets"
)

func stampedHeader(system, contract string) []byte {
	b := make([]byte, 1024)
	le := binary.LittleEndian
	if system == "windows" {
		copy(b, "MZ")
		le.PutUint32(b[60:], 128)
		copy(b[128:], "PE")
		le.PutUint16(b[132:], 0x8664)
		le.PutUint16(b[134:], 1)
		le.PutUint16(b[148:], 240)
		le.PutUint16(b[150:], 0x2000)
		le.PutUint16(b[152:], 0x20b)
		s := b[128+24+240:]
		copy(s, ".x5sdk")
		le.PutUint32(s[16:], 512)
		le.PutUint32(s[20:], 512)
	} else {
		copy(b, "\x7fELF\x02\x01\x01")
		le.PutUint16(b[16:], 3)
		le.PutUint16(b[18:], 62)
		le.PutUint64(b[40:], 64)
		le.PutUint16(b[58:], 64)
		le.PutUint16(b[60:], 3)
		le.PutUint16(b[62:], 1)
		le.PutUint32(b[128+4:], 3)
		le.PutUint64(b[128+24:], 256)
		le.PutUint64(b[128+32:], 10)
		copy(b[257:], ".x5sdk")
		le.PutUint32(b[192:], 1)
		le.PutUint32(b[192+4:], 1)
		le.PutUint64(b[192+24:], 512)
		le.PutUint64(b[192+32:], 128)
	}
	copy(b[512:], localABI+"/"+contract)
	return b
}

func TestLocalHeader(t *testing.T) {
	contract := checksum([]byte("SDK"))
	for _, sys := range []string{"windows", "linux"} {
		image := stampedHeader(sys, contract)
		if err := checkStamp(bytes.NewReader(image), int64(len(image)), sys, contract); err != nil {
			t.Fatal(sys, err)
		}
		for _, test := range []struct {
			n int64
			c string
		}{{0, contract}, {59, contract}, {500, contract}, {1024, checksum([]byte("other"))}} {
			if checkStamp(bytes.NewReader(image), test.n, sys, test.c) == nil {
				t.Fatal("admitted incorrect stamp", sys, test)
			}
		}
	}
}

func TestLocalPackageChoice(t *testing.T) {
	home, mod := t.TempDir(), t.TempDir()
	src := LocalSource{mod, checksum([]byte("original"))}
	adapter := checksum([]byte("adapter"))
	contract := checksum([]byte("contract"))
	put := func(name, version string) string {
		t.Helper()
		body := stampedHeader(runtime.GOOS, contract)
		copy(body[450:], version)
		d := localDescriptor{Schema: 1, ID: "local", Version: version, Variant: "v18", Saves: "compatible", Rules: src.Rules,
			ABI: localABI, Adapter: "classic", Contract: contract, Requires: []string{"classic-campaign-v1"}, OS: runtime.GOOS,
			Arch: runtime.GOARCH, Image: checksum(body), Size: int64(len(body))}
		dir := filepath.Join(mod, "Bonasus", name, localTarget)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, localManifest), data, 0600); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, assets.PackagedGameCoreName)
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	file := put("one", "1")
	put("two", "2")
	put("broken", "../unsafe")
	options, warning := src.Packages(home)
	if warning == nil || len(options) != 2 || options[0].SaveKey() != options[1].SaveKey() || options[0].Key() == options[1].Key() {
		t.Fatalf("choices %+v, warning %v", options, warning)
	}
	if p, err := src.Active(home); err != nil || p.Image != "" {
		t.Fatal("scan changed selection", p, err)
	}
	a, b := options[0], options[1]
	if a.Approved(adapter) {
		t.Fatal("unexpected trust")
	}
	if err := a.Activate(t.Context(), home, adapter); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	first, err := src.Active(home)
	if err != nil || first.Key() != a.Key() || !first.Approved(adapter) || first.Approved(contract) || first.Path() == file {
		t.Fatal("bad approval or install", first, err)
	}
	changed := first
	changed.Saves = "incompatible"
	if first.SaveKey() == changed.SaveKey() {
		t.Fatal("save families mixed")
	}
	changed = first
	changed.Variant = "v48"
	if first.SaveKey() == changed.SaveKey() {
		t.Fatal("variants mixed")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := b.Activate(ctx, home, adapter); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if p, err := src.Active(home); err != nil || p.Key() != a.Key() {
		t.Fatal("cancel changed active choice", p, err)
	}
	if err := b.Activate(t.Context(), home, adapter); err != nil {
		t.Fatal(err)
	}
	if p, err := src.Active(home); err != nil || p.Key() != b.Key() {
		t.Fatal("update", p, err)
	}
	if err := first.Activate(t.Context(), home, adapter); err != nil {
		t.Fatal(err)
	}
	if p, err := src.Active(home); err != nil || p.Key() != a.Key() {
		t.Fatal("rollback", p, err)
	}
	if err := os.Remove(first.Path()); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Active(home); err == nil {
		t.Fatal("missing active build must not imply fallback")
	}
	if _, err := src.Packages(home); err == nil || !strings.Contains(err.Error(), first.receipt()) {
		t.Fatalf("missing approval diagnostic: %v", err)
	}
	if err := src.Clear(home); err != nil {
		t.Fatal(err)
	}
	if p, err := src.Active(home); err != nil || p.Image != "" {
		t.Fatal("reset", p, err)
	}
}

func TestLocalManifestFields(t *testing.T) {
	for _, bad := range []string{`{ "id":"a","id":"b" }`, `{"id":"a","ID":"b"}`, `null`} {
		if uniqueLocalFields([]byte(bad)) == nil {
			t.Fatal("ambiguous manifest", bad)
		}
	}
}
