// SPDX-License-Identifier: MIT

package portable

import (
	"archive/zip"
	"errors"
	"os"
	"strings"

	"bonasusx5/internal/portable/layout"
)

func entryMode(string) (os.FileMode, func(*os.File, string) error) {
	return 0600, nil
}

func WithRuntime(image, launcher, base string, start func(string) error) (err error) {
	archive, err := zip.NewReader(strings.NewReader(image), int64(len(image)))
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(base, "run-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	if err = unfold(archive, dir, false); err != nil {
		return err
	}
	if _, err = layout.Bind(dir, launcher); err != nil {
		return err
	}
	return start(dir)
}
