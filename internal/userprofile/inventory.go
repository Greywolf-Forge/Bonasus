package userprofile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

type Selection struct {
	path         string
	file, parent os.FileInfo
}

func (s *Selection) MatchesPath(name string) bool {
	if s == nil {
		return false
	}
	absolute, e := filepath.Abs(name)
	return e == nil && absolute == s.path
}

func SelectedFile(f *os.File) (*Selection, error) {
	path, err := filepath.Abs(f.Name())
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, errors.New("a profile selection requires a regular file")
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}

	defer dir.Close()
	parent, err := dir.Stat()
	if err != nil {
		return nil, err
	}
	return &Selection{path, fi, parent}, nil
}

func (s *Selection) Names() ([]string, error) {
	if s == nil {
		return nil, errors.New("profile list has no selected file")
	}
	parent := filepath.Dir(s.path)
	dir, e := os.Open(parent)
	if e != nil {
		return nil, e
	}
	defer dir.Close()
	before, e := dir.Stat()
	if e != nil {
		return nil, e
	}
	if !os.SameFile(s.parent, before) {
		return nil, errors.New("selected profile directory changed")
	}
	selected := filepath.Base(s.path)
	entries, e := dir.ReadDir(-1)
	if e != nil {
		return nil, e
	}
	names, err := profileNames(entries)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(names, `PROFILES\`+selected) {
		return nil, errors.New("selected profile is absent from the directory")
	}
	info, e := os.Lstat(s.path)
	if e != nil {
		return nil, e
	}
	if !os.SameFile(s.file, info) {
		return nil, errors.New("selected profile file was replaced")
	}
	after, e := os.Stat(parent)
	if e != nil {
		return nil, e
	}
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		return nil, errors.New("profile files changed during the scan")
	}
	return names, nil
}

func profileNames(entries []os.DirEntry) ([]string, error) {
	keys := make(map[string]bool)
	var names []string
	for _, entry := range entries {
		n := entry.Name()
		if !strings.EqualFold(filepath.Ext(n), ".pfl") {
			continue
		}
		if !entry.Type().IsRegular() || !utf8.ValidString(n) || strings.ContainsAny(n, "\\/") || strings.TrimSuffix(n, filepath.Ext(n)) == "" {
			return nil, fmt.Errorf("invalid profile filename %q", n)
		}
		key := strings.ToLower(n)
		if keys[key] {
			return nil, fmt.Errorf("ambiguous Windows profile name %q", n)
		}
		keys[key] = true
		names = append(names, `PROFILES\`+n)
	}
	slices.Sort(names)
	return names, nil
}
