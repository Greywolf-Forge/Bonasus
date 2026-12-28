//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/hostenv"
)

func (w *Window) systemFontProfile() (*fontProfile, error) {
	if w.fontProfile != nil {
		return w.fontProfile, nil
	}
	prefix := os.Getenv("WINEPREFIX")
	if prefix == "" {
		if data := os.Getenv("STEAM_COMPAT_DATA_PATH"); data != "" {
			prefix = filepath.Join(data, "pfx")
		}
	}
	p, err := loadFontProfile(prefix)
	if err != nil {
		return nil, err
	}
	w.fontProfile = &p
	return &p, nil
}

func loadFontProfile(prefix string) (fontProfile, error) {
	var p fontProfile
	if !filepath.IsAbs(prefix) {
		return p, nil
	}
	drive, err := os.Stat(filepath.Join(prefix, "drive_c"))
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	alias, err := os.Stat(filepath.Join(prefix, "dosdevices", "c:"))
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if !drive.IsDir() || !os.SameFile(drive, alias) {
		return p, nil
	}
	root, err := os.OpenRoot(prefix)
	if err != nil {
		return p, err
	}
	defer root.Close()
	const dir = "drive_c/windows/Fonts"
	entries, err := os.ReadDir(filepath.Join(prefix, dir))
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}

	allowed := make(map[string]bool)
	args := []string{"-f", "%{family[0]}\t%{style[0]}\t%{index}\t%{file}\n", "--"}
	for _, entry := range entries {
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".ttf", ".otf", ".ttc":
		default:
			continue
		}
		if !entry.Type().IsRegular() {
			continue
		}
		file := filepath.Join(prefix, dir, entry.Name())
		args = append(args, file)
		allowed[file] = true
	}
	if len(allowed) == 0 {
		return p, nil
	}
	cmd := exec.Command("fc-scan", args...)
	cmd.Env = hostenv.Child()
	raw, err := cmd.Output()
	if err != nil {
		return p, fmt.Errorf("query prefix fonts: %w", err)
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(string(raw), "\n"), "\n") {
		f := strings.SplitN(line, "\t", 4)
		if len(f) != 4 || f[0] == "" || !allowed[f[3]] {
			return p, errors.New("invalid prefix font match")
		}
		index, err := strconv.ParseInt(f[2], 10, 32)
		if err != nil || index < 0 {
			return p, errors.New("invalid prefix font index")
		}
		p.faces = append(p.faces, SystemFontSource{Family: f[0], Style: f[1], Index: int(index), File: f[3]})
	}
	reg, err := root.Open("user.reg")
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	defer reg.Close()
	p.replacements, err = fontReplacements(reg)
	return p, err
}

func fontReplacements(r io.Reader) (map[string]string, error) {
	const section = "[Software\\\\Wine\\\\Fonts\\\\Replacements]"
	result := map[string]string{}
	reader := bufio.NewReader(r)
	inside := false
	for {
		row, more, err := reader.ReadLine()
		if err == io.EOF {
			return result, nil
		}
		if err != nil {
			return nil, err
		}
		if more {
			for more && err == nil {
				_, more, err = reader.ReadLine()
			}
			if err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
			continue
		}
		if len(row) == 0 {
			continue
		}
		if row[0] == '[' {
			header, _, _ := strings.Cut(string(row), "]")
			inside = strings.EqualFold(header+"]", section)
			continue
		}
		if !inside || row[0] != '"' {
			continue
		}
		k, v, ok := strings.Cut(string(row), "=")
		if !ok || !strings.HasPrefix(v, "\"") {
			continue
		}
		name, e1 := strconv.Unquote(k)
		replacement, e2 := strconv.Unquote(v)
		if e1 != nil || e2 != nil || name == "" || replacement == "" {
			return nil, errors.New("invalid prefix font replacement")
		}
		result[strings.ToLower(name)] = replacement
	}
}

func findSystemFont(face theme.FontFace) (SystemFontSource, error) {
	var match SystemFontSource
	escape := strings.NewReplacer("\\", "\\\\", "-", "\\-", ":", "\\:", ",", "\\,", "=", "\\=")
	pattern := escape.Replace(face.Family) + ":style=" + escape.Replace(face.Style)
	cmd := exec.Command("fc-match", "-f", "%{family[0]}\\n%{style[0]}\\n%{file}\\n%{index}\\n", "--", pattern)
	cmd.Env = hostenv.Child()
	data, err := cmd.Output()
	if err != nil {
		return match, fmt.Errorf("match system font %q / %q: %w", face.Family, face.Style, err)
	}
	fields := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(fields) != 4 || fields[0] == "" || fields[2] == "" {
		return match, fmt.Errorf("invalid fontconfig match for %q", face.Family)
	}
	index, err := strconv.ParseInt(fields[3], 10, 32)
	if err != nil || index < 0 {
		return match, fmt.Errorf("invalid fontconfig face index %q", fields[3])
	}
	return SystemFontSource{Family: fields[0], Style: fields[1], File: fields[2], Index: int(index)}, nil
}
