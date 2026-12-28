// SPDX-License-Identifier: MIT

package gamecore

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bonasusx5/internal/assets"
)

func TestUnknownEditionUsesOnlyBaseGameCore(t *testing.T) {
	root := t.TempDir()
	put := func(path string, data []byte) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"Assets", "Warlords/Assets", "Beyond the Sword/Mods/Content/Assets"} {
		put(path+"/example.txt", []byte("content"))
	}
	const base = "Beyond the Sword/Assets/CvGameCoreDLL.dll"
	put("Beyond the Sword/Civ4BeyondSword.exe", []byte("game"))

	dll := make([]byte, 1024)
	copy(dll, "MZ")
	binary.LittleEndian.PutUint32(dll[0x3c:], 128)
	copy(dll[128:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(dll[132:], 0x14c)
	binary.LittleEndian.PutUint16(dll[134:], 1)
	binary.LittleEndian.PutUint16(dll[148:], 224)
	binary.LittleEndian.PutUint16(dll[150:], 0x2102)
	binary.LittleEndian.PutUint16(dll[152:], 0x10b)
	put(base, dll)

	put("Beyond the Sword/Mods/BTS/Assets/CvGameCoreDLL.dll", dll)
	raw := fmt.Sprintf("%x", sha256.Sum256(dll))
	check := func(mod, want string) {
		t.Helper()
		c, err := assets.MountInstallation(root, mod)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		var warning strings.Builder
		src, rules, native, err := PlayerFiles(c, &warning)
		if err != nil || rules != want || native != "" {
			t.Fatalf("mod %q: profile %s native %s err %v, want %s", mod, rules, native, err, want)
		}
		if src.SHA256 != raw || src.Base != (mod != "BTS") {
			t.Fatalf("wrong DLL origin for %q: %+v", mod, src)
		}
		offer, offerErr := StockDownload(c)
		if want == StockRetailSHA {
			if offerErr != nil || offer != distribution(want) {
				t.Fatalf("base package for %q: %+v, %v", mod, offer, offerErr)
			}
			for _, text := range []string{"WARNING", raw, "3.19", "Assets/CvGameCoreDLL.dll"} {
				if !strings.Contains(warning.String(), text) {
					t.Errorf("missing %q in warning %q", text, warning.String())
				}
			}
		} else if offerErr == nil {
			t.Errorf("offered stock package for unsupported DLL in %q", mod)
		} else if warning.Len() > 0 {
			t.Fatalf("unexpected stock warning %q", warning.String())
		}
		_, seen, _, err := c.GameCoreFiles()
		if err != nil || seen != raw || identifyRules(raw).image != "" {
			t.Fatalf("changed original identity or globally admitted %s: %v", seen, err)
		}
	}
	check("", StockRetailSHA)
	check("Content", StockRetailSHA)
	check("BTS", raw)

	const loose = "Beyond the Sword/Assets/" + assets.NativeGameCoreName
	put(loose, []byte("older native port"))
	check("", StockRetailSHA)
	check("Content", StockRetailSHA)
	if err := os.Remove(filepath.Join(root, loose)); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]byte{dll[:156], []byte("placeholder"), nil} {
		put(base, invalid)
		raw = fmt.Sprintf("%x", sha256.Sum256(invalid))
		check("", raw)
	}
}
