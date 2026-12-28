//go:build bts319 && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bonasusx5/internal/atomicfile"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/save"
)

func createGameOutput(directory, name, ext string, emit func(*os.File) error) error {
	if directory == "" || name == "" || strings.ContainsAny(name, "\x00\r\n") || strings.HasSuffix(filepath.ToSlash(name), "/") {
		return errors.New("game output needs a save directory and filename")
	}
	dir, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	relative := name
	if filepath.IsAbs(name) {
		relative, err = filepath.Rel(dir, name)
		if err != nil {
			return err
		}
	}
	base := filepath.Base(relative)
	if !filepath.IsLocal(relative) || strings.ContainsAny(filepath.ToSlash(relative), ":\\") ||
		!strings.EqualFold(filepath.Ext(base), ext) || len(base) <= len(ext) {
		return fmt.Errorf("invalid %s filename in active save directory: %q", ext, name)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { root.Close() }()

	if sub := filepath.Dir(relative); sub != "." {
		for _, part := range strings.Split(sub, string(filepath.Separator)) {
			next, err := gameSubdirectory(root, part)
			if err != nil {
				return err
			}
			root.Close()
			root = next
		}
	}
	return atomicfile.Create(root, base, emit)
}

func gameSubdirectory(root *os.Root, part string) (*os.Root, error) {
	file, err := platform.OpenNoFollow(root, part)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	next, err := root.OpenRoot(part)
	if err != nil {
		return nil, err
	}
	actual, err := next.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		next.Close()
		return nil, fmt.Errorf("save subdirectory changed: %q", part)
	}
	return next, nil
}

func (s *singlePlayerSaves) saveAs(name string) error {

	return createGameOutput(s.directory, name, ".CivBeyondSwordSave", func(f *os.File) error {
		data, checksum, err := s.capture(name, &liveSaveReport{})
		if err != nil {
			return err
		}
		return save.Encode(f, data, checksum)
	})
}
