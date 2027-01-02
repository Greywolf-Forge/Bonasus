// SPDX-License-Identifier: MIT
package gfc

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

type FileColumn uint8

const (
	FileName FileColumn = iota
	FileSize
	FileModified
)

type FileList struct {
	Directory  string
	AtComputer bool
	Folders    []string
	Files      []FileRow
	Column     FileColumn
	Ascending  bool
}

type FileRow struct {
	Name        string
	Size        int64
	Modified    time.Time
	shortcut    string
	nameKey     []uint16
	localMillis int64
}

type FileShortcut struct {
	Label, Path string
	Info        os.FileInfo
}

func fileRow(name string, info os.FileInfo) FileRow {
	when := info.ModTime().Local()

	civil := time.Date(when.Year(), when.Month(), when.Day(), when.Hour(), when.Minute(), when.Second(), when.Nanosecond(), time.UTC)
	folded := []rune(name)
	for i, ch := range folded {
		if ch >= 'A' && ch <= 'Z' {
			folded[i] = ch + ('a' - 'A')
		}
	}
	return FileRow{Name: name, Size: info.Size(), Modified: when, nameKey: utf16.Encode(folded), localMillis: civil.UnixMilli()}
}

func (f *FileList) AddShortcuts(rows []FileShortcut) {
	if len(rows) == 0 || f.Directory == "" {
		return
	}
	used := make(map[string]bool, len(f.Files)+len(rows))
	for _, row := range f.Files {
		used[strings.ToLower(row.Name)] = true
	}
	for _, name := range f.Folders {
		used[strings.ToLower(name)] = true
	}
	for _, row := range rows {
		label := row.Label
		for i := 2; used[strings.ToLower(label)]; i++ {
			label = fmt.Sprintf("(%d) %s", i, row.Label)
		}
		used[strings.ToLower(label)] = true
		file := fileRow(label, row.Info)
		file.shortcut = row.Path
		f.Files = append(f.Files, file)
	}
	f.sort()
}

func (r FileRow) SizeText() string {
	n := uint64(r.Size)
	unit := ""
	if n >= 10000 {
		n = (n + 1023) / 1024
		unit = " KB"
	}
	digits := strconv.FormatUint(uint64(uint32(n)), 10)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits + unit
}

func (r FileRow) ModifiedText() string {
	if r.Modified.Year() < 1900 || r.Modified.Year() > 2900 {
		return ""
	}
	return r.Modified.Format("01/02/2006 03:04 PM")
}

func (f *FileList) Read(directory, extension string) error {
	path, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	entries, readErr := d.ReadDir(-1)
	if err := errors.Join(readErr, d.Close()); err != nil {
		return err
	}
	next := FileList{Directory: path, Column: FileModified}
	if f.Directory == path {
		next.Column, next.Ascending = f.Column, f.Ascending
	}
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && info.Mode()&fs.ModeSymlink != 0 {
			info, err = os.Stat(filepath.Join(path, e.Name()))
		}
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.IsDir() {
			next.Folders = append(next.Folders, e.Name())
			continue
		}
		if !info.Mode().IsRegular() || extension != "" && !strings.EqualFold(filepath.Ext(e.Name()), extension) {
			continue
		}
		next.Files = append(next.Files, fileRow(e.Name(), info))
	}
	SortFolders(next.Folders)
	next.sort()
	*f = next
	return nil
}

func (f *FileList) SelectColumn(c FileColumn) error {
	if c > FileModified {
		return fmt.Errorf("invalid file table column %d", c)
	}
	f.Ascending = f.Column != c || !f.Ascending
	f.Column = c
	f.sort()
	return nil
}

func (f *FileList) sort() {
	slices.SortFunc(f.Files, func(a, b FileRow) int {
		var n int
		switch f.Column {
		case FileSize:
			n = cmp.Compare(a.Size, b.Size)
		case FileModified:
			n = cmp.Compare(a.localMillis, b.localMillis)
		}
		if n == 0 {
			n = slices.Compare(a.nameKey, b.nameKey)
		}
		if n == 0 {
			n = cmp.Compare(a.Name, b.Name)
		}
		if !f.Ascending {
			return -n
		}
		return n
	})
}

func (f *FileList) Resolve(name string) (string, error) {
	if name == "" || strings.IndexByte(name, 0) >= 0 {
		return "", errors.New("empty or invalid selected file")
	}
	if filepath.IsAbs(name) {
		return name, nil
	}
	if f.AtComputer {
		return "", fmt.Errorf("no folder selected for %q: %w", name, fs.ErrNotExist)
	}
	if f.Directory == "" {
		return "", errors.New("selected file has no active directory")
	}
	for _, row := range f.Files {
		if row.shortcut != "" && row.Name == name {
			return row.shortcut, nil
		}
	}

	return strings.TrimSuffix(f.Directory, string(os.PathSeparator)) + string(os.PathSeparator) + name, nil
}
