//go:build (linux && amd64) || windows

// SPDX-License-Identifier: MIT

package portable

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func ExportNotices(image, dir string) error {
	archive, err := zip.NewReader(strings.NewReader(image), int64(len(image)))
	if err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	return unfold(archive, dir, true)
}

func copyEntry(f *zip.File, root *os.Root) (err error) {
	name, err := filepath.Localize(f.Name)
	if err != nil || name == "." || strings.ContainsAny(f.Name, ":\\") || !f.Mode().IsRegular() {
		return fmt.Errorf("invalid bundle entry %q", f.Name)
	}
	if err = root.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return err
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	mode, finalize := entryMode(f.Name)
	w, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, mode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, w.Close()) }()

	if _, err = io.Copy(w, r); err != nil {
		return err
	}
	if finalize != nil {
		return finalize(w, root.Name())
	}
	return nil
}

func unfold(archive *zip.Reader, dir string, notices bool) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	for _, f := range archive.File {
		if strings.HasPrefix(f.Name, "notices/") != notices {
			continue
		}
		if err := copyEntry(f, root); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
}
