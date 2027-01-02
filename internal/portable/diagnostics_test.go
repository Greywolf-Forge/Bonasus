// SPDX-License-Identifier: MIT

package portable

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagnosticsOptions(t *testing.T) {
	for _, v := range []string{"-v", "--version"} {
		o, err := parse([]string{v}, io.Discard)
		if err != nil || !o.version || o.diagnostics {
			t.Fatal(v, o, err)
		}
	}
	for _, args := range [][]string{
		{"--diagnostics", "--check"}, {"--diagnostics", "--load", "a"},
		{"--diagnostics", "--load="}, {"--diagnostics", "--civ4", "unused"},
		{"--diagnostics=false"}, {"-v=false"}, {"--diagnostics", "--check=false"},
		{"--diagnostics", "--notices", "a"}, {"--diagnostics", "-v"},
		{"-v", "--mod", "a"}, {"--diagnostics", "--renderer", "unknown"},
	} {
		if _, err := parse(args, io.Discard); err == nil {
			t.Fatal("ambiguous request", args)
		}
	}
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", home)
	t.Setenv("LocalAppData", home)
	var report bytes.Buffer
	if err := Diagnostics([]string{"--diagnostics"}, &report, "1.0"); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Bonasus 1.0", "Default renderer = vulkan", "Recorded renderer, GPU and mod = unavailable"} {
		if !strings.Contains(report.String(), expected) {
			t.Fatalf("missing %q: %s", expected, report.String())
		}
	}
	if files, err := os.ReadDir(home); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}

func TestRecordedDisplayAndCurrentChoice(t *testing.T) {
	o, err := parse([]string{"--diagnostics", "--mod", "New mod", "--renderer", "vulkan"}, io.Discard)
	if err != nil || !o.diagnostics {
		t.Fatal(o, err)
	}
	var log bytes.Buffer
	for _, entry := range []DisplayRecord{
		{Method: "forward_plus", Driver: "vulkan", Adapter: "Earlier"},
		{Method: "gl_compatibility", Driver: "opengl3", Version: "0.1", Adapter: "GPU A", Mod: "Żubr", Profile: "sdk", Release: "gc-17"},
	} {
		log.WriteString(strings.Repeat("x", 66000))
		if err := entry.Write(&log); err != nil {
			t.Fatal(err)
		}
	}
	log.WriteString("player name: SECRET\n" + filepath.Join(t.TempDir(), "secret", "quick.save") + "\n")
	log.WriteString(displayPrefix + "{bad JSON}\n")
	log.WriteString(displayPrefix + `{"At":"2000-01-01T00:00:00Z","Method":"forward_plus","Driver":"opengl3","Adapter":"Incorrect"}` + "\n")
	last, found := readDisplay(&log)
	if !found || last.Adapter != "GPU A" {
		t.Fatal(last, found)
	}
	var report bytes.Buffer
	if err := diagnostics(&report, "0.2", o, systemInfo{"OS", "CPU", "Display A"}, last, found); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Bonasus 0.2", "Requested renderer = vulkan", "Requested mod = New mod", "Last display",
		"Bonasus = 0.1", "Renderer = OpenGL", "GPU = GPU A", "Mod = Żubr", "GameCore profile = sdk", "GameCore release = gc-17"} {
		if !strings.Contains(report.String(), expected) {
			t.Fatalf("missing %q: %s", expected, report.String())
		}
	}
	if strings.Contains(strings.ToLower(report.String()), "secret") {
		t.Fatal(report.String())
	}
}

func TestDiagnosticsRejectsPathsAndControlText(t *testing.T) {
	for _, unsafe := range []string{"A\nSECRET", "B\rSECRET", "C:\\SECRET", "/saves/SECRET", "\x1b[0mSECRET", "\u202eSECRET", strings.Repeat("SECRET", 100)} {
		var log bytes.Buffer
		d := DisplayRecord{Method: "forward_plus", Driver: "vulkan", Mod: unsafe, Profile: unsafe, Adapter: unsafe}
		if err := d.Write(&log); err != nil || strings.Contains(log.String(), "SECRET") || bytes.ContainsRune(bytes.TrimSpace(log.Bytes()), '\n') {
			t.Fatal(log.String(), err)
		}
		var report bytes.Buffer
		if err := diagnostics(&report, "0.2", options{mod: unsafe}, systemInfo{}, d, true); err != nil || strings.Contains(report.String(), "SECRET") {
			t.Fatal(report.String(), err)
		}
	}
}

func TestDiagnosticsReadsOnlyTheCurrentLog(t *testing.T) {
	dir := t.TempDir()
	match := func(f fs.DirEntry) string { return f.Name() }
	path := filepath.Join(dir, "game.log")
	var log bytes.Buffer
	if err := (DisplayRecord{Method: "forward_plus", Driver: "vulkan", Adapter: "GPU B"}).Write(&log); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, log.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if got, ok := lastDisplay(dir, match); !ok || got.Adapter != "GPU B" {
		t.Fatal(got, ok)
	}
	if err := os.WriteFile(path, []byte("failed before display\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := lastDisplay(dir, match); ok {
		t.Fatal("invented a device for a failed start")
	}
}
