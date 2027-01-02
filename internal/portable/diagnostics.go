// SPDX-License-Identifier: MIT

package portable

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	displayPrefix = "Bonasus display "
	unavailable   = "unavailable"
)

type DisplayRecord struct {
	At                                                      time.Time
	Version, Method, Driver, Adapter, Mod, Profile, Release string
}

func oneLine(s string) string {
	if strings.TrimSpace(s) == "" || len(s) > 256 || !utf8.ValidString(s) || strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return unavailable
	}
	return strings.TrimSpace(s)
}

func label(s string) string {
	if strings.ContainsAny(s, "/\\:") {
		return unavailable
	}
	return oneLine(s)
}

func (d DisplayRecord) renderer() string {
	switch {
	case d.Method == "gl_compatibility" && d.Driver == "opengl3":
		return "OpenGL"
	case d.Method == "forward_plus" && d.Driver == "vulkan":
		return "Vulkan"
	}
	return ""
}

func (d DisplayRecord) Write(w io.Writer) error {
	if d.renderer() == "" {
		return errors.New("unknown display method and driver")
	}
	if d.Mod == "" {
		d.Mod = "Beyond the Sword 3.19"
	}
	d.At = time.Now().UTC()
	d.Version, d.Adapter, d.Mod = label(d.Version), label(d.Adapter), label(d.Mod)
	d.Profile, d.Release = label(d.Profile), label(d.Release)
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(w, "\n"+displayPrefix+string(data))
	return err
}

func lastDisplay(dir string, logName func(fs.DirEntry) string) (DisplayRecord, bool) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return DisplayRecord{}, false
	}
	defer root.Close()
	files, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return DisplayRecord{}, false
	}
	var name string
	var latest os.FileInfo
	for _, file := range files {
		path := logName(file)
		if path == "" || file.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, err := root.Lstat(filepath.FromSlash(path))
		if err == nil && info.Mode().IsRegular() && (latest == nil || info.ModTime().After(latest.ModTime())) {
			name, latest = path, info
		}
	}
	if latest == nil {
		return DisplayRecord{}, false
	}
	file, err := root.OpenFile(filepath.FromSlash(name), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return DisplayRecord{}, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !os.SameFile(info, latest) {
		return DisplayRecord{}, false
	}
	return readDisplay(io.LimitReader(file, latest.Size()))
}

func readDisplay(r io.Reader) (DisplayRecord, bool) {
	reader := bufio.NewReader(r)
	var latest DisplayRecord
	start := true
	for {
		line, err := reader.ReadSlice('\n')
		if err != nil && err != bufio.ErrBufferFull {
			return latest, err == io.EOF && !latest.At.IsZero()
		}
		if start && err == nil && bytes.HasPrefix(line, []byte(displayPrefix)) {
			var display DisplayRecord
			if json.Unmarshal(line[len(displayPrefix):], &display) == nil && !display.At.IsZero() && display.renderer() != "" {
				latest = display
			}
		}
		start = err == nil
	}
}

type systemInfo struct {
	os, cpu, gpu string
}

func diagnostics(out io.Writer, version string, o options, system systemInfo, last DisplayRecord, found bool) error {
	var report strings.Builder
	fmt.Fprintln(&report, "Bonasus", label(version))
	fmt.Fprintf(&report, "OS = %s (%s/%s)\nCPU = %s (%d logical CPUs)\nDisplay hardware = %s\n",
		oneLine(system.os), runtime.GOOS, runtime.GOARCH, oneLine(system.cpu), runtime.NumCPU(), oneLine(system.gpu))
	if o.renderer == "" {
		fmt.Fprintln(&report, "Default renderer =", defaultRenderer)
	} else {
		fmt.Fprintln(&report, "Requested renderer =", o.renderer)
	}
	if o.mod != "" {
		fmt.Fprintln(&report, "Requested mod =", label(o.mod))
	}
	if found {
		fmt.Fprintf(&report, "\nLast display recorded in the latest log (%s)\n", last.At.UTC().Format(time.RFC3339))
		fmt.Fprintln(&report, "Bonasus =", label(last.Version))
		fmt.Fprintf(&report, "Renderer = %s (%s, %s)\nGPU = %s\nMod = %s\nGameCore profile = %s\nGameCore release = %s\n",
			last.renderer(), last.Method, last.Driver, label(last.Adapter), label(last.Mod), label(last.Profile), label(last.Release))
	} else {
		fmt.Fprintln(&report, "Recorded renderer, GPU and mod =", unavailable)
	}
	fmt.Fprintln(&report, "Mod data version = unavailable (report separately if applicable)")
	_, err := io.WriteString(out, report.String())
	return err
}

func (o options) report(out io.Writer, version string) error {
	last, found := recordedDisplay()
	return diagnostics(out, version, o, localSystem(), last, found)
}

func Diagnostics(args []string, out io.Writer, version string) error {
	o, err := parse(args, io.Discard)
	if err != nil {
		return err
	}
	if !o.diagnostics {
		return errors.New("expected --diagnostics")
	}
	return o.report(out, version)
}
