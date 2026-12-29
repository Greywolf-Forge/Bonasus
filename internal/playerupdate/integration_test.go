// SPDX-License-Identifier: MIT

package playerupdate

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReplaceRunningLauncher(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if child := os.Getenv("X5_TEST_REPLACE_PLAYER"); child != "" {
		if filepath.Base(path) != "test-launcher.exe" || !filepath.IsAbs(child) || filepath.Clean(path) != filepath.Clean(child) {
			t.Fatal("requires launcher copy")
		}
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = install(t.Context(), path, "0.1.1-alpha", info, fixture(t, runtime.GOOS, "")); err != nil {
			t.Fatal(err)
		}
		return
	}
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "test-launcher.exe")
	if err = os.WriteFile(exe, file, 0755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestReplaceRunningLauncher$")
	cmd.Env = append(os.Environ(), "X5_TEST_REPLACE_PLAYER="+exe)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if old, err := os.ReadFile(exe + ".0.1.1-alpha.bak"); err != nil || !bytes.Equal(file, old) {
		t.Fatal("missing original launcher", err)
	}
	if now, err := os.ReadFile(exe); err != nil || !bytes.HasSuffix(now, []byte("new")) {
		t.Fatal("missing replacement", err)
	}
}

func TestPackagedUpgrade(t *testing.T) {
	dir := os.Getenv("X5_TEST_BONASUS_RELEASES")
	if dir == "" {
		t.Skip("requires v0.1.1-alpha and v0.1.2-alpha packages")
	}
	read := func(name string) []byte {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	current, next := "0.1.1-alpha", "0.1.2-alpha"
	assetName := func(v string) string {
		return fmt.Sprintf("Bonasus-%s-%s-x64.%s", v, runtime.GOOS, map[string]string{"windows": "zip", "linux": "tar.gz"}[runtime.GOOS])
	}
	blob := read(assetName(current))
	exe := filepath.Join(t.TempDir(), "Bonasus.exe")
	f, err := os.OpenFile(exe, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0755)
	if err != nil {
		t.Fatal(err)
	}
	if err = errors.Join(unpack(blob, runtime.GOOS, f), f.Close()); err != nil {
		t.Fatal(err)
	}
	check := func(name, v string) {
		out, err := exec.CommandContext(t.Context(), name, "--version").CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte("Bonasus "+v)) {
			t.Fatalf("%v %s", err, out)
		}
		t.Log(v, "executable OK")
	}
	check(exe, current)
	if os.Getenv("X5_TEST_BONASUS_ONLINE") != "1" {
		serve(t, map[string][]byte{
			catalog + "?per_page=100&page=1":               read("published.json"),
			downloads + "v" + next + "/SHA256SUMS":         read("SHA256SUMS"),
			downloads + "v" + next + "/" + assetName(next): read(assetName(next)),
		})
	}
	session := t.TempDir()
	err = Run(t.Context(), session, exe, current, func() error {
		r, err := Latest(t.Context(), current)
		if err != nil || r == nil || r.Version != next {
			return fmt.Errorf("lookup %v %v", r, err)
		}
		t.Log("verified source", r.archive.URL)
		var progress Progress
		if err = r.Download(t.Context(), session, &progress); err != nil {
			return err
		}
		if progress.Percent(*r) != 100 {
			return errors.New("incomplete progress")
		}
		return r.Request(session)
	})
	if err != nil {
		t.Fatal(err)
	}
	check(exe, next)
	if runtime.GOOS == "linux" {
		check(exe+"."+current+".bak", current)
	}
	if r, err := Latest(t.Context(), next); err != nil || r != nil {
		t.Fatal("unexpected next release", r, err)
	}
	for _, system := range []string{"linux", "windows"} {
		suffix := "tar.gz"
		if system == "windows" {
			suffix = "zip"
		}
		filename := strings.Join([]string{"Bonasus", next, system, "x64"}, "-") + "." + suffix
		if err := unpack(read(filename), system, io.Discard); err != nil {
			t.Fatal(system, err)
		}
	}
}
