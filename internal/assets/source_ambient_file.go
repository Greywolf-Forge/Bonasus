// SPDX-License-Identifier: MIT
package assets

import (
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func OpenAmbientSourceFileASCII(candidate string) (reader io.ReadCloser, source Source, found bool, err error) {
	name, mapped, err := ambientRelativePath(candidate)
	if err != nil || !mapped {
		return nil, Source{}, false, err
	}
	root, err := os.OpenRoot(".")
	if err != nil {
		return nil, Source{}, false, err
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil {
			if reader != nil {
				closeErr = errors.Join(closeErr, reader.Close())
				reader = nil
			}
			err, found = errors.Join(err, closeErr), false
		}
	}()
	f, openErr := platform.OpenNoFollow(root, name)
	if openErr != nil && !isMissing(openErr) {
		return nil, Source{}, false, openErr
	}
	actual, present, resolveErr := qualifyAmbientSourceReadPath(root, name)
	if resolveErr != nil {
		if f != nil {
			resolveErr = errors.Join(resolveErr, f.Close())
		}
		return nil, Source{}, false, resolveErr
	}
	if !present {
		if f != nil {
			return nil, Source{}, false, errors.Join(fmt.Errorf("ambient SOURCE FILE name changed after Open: %q", candidate), f.Close())
		}
		return nil, Source{}, false, nil
	}
	if f == nil {
		f, openErr = platform.OpenNoFollow(root, actual)
		if openErr != nil {
			return nil, Source{}, false, openErr
		}
	}
	info, err := f.Stat()
	if err != nil {
		return nil, Source{}, false, errors.Join(err, f.Close())
	}
	if !info.Mode().IsRegular() {
		return nil, Source{}, false, errors.Join(fmt.Errorf("ambient SOURCE FILE has no regular-file mapping: %q", candidate), f.Close())
	}
	return f, Source{Layer: "ProcessCWD", Path: actual, Size: info.Size()}, true, nil
}

func qualifyAmbientSourceReadPath(root *os.Root, name string) (string, bool, error) {
	actual := ""
	parts := strings.Split(name, "/")
	for i, component := range parts {
		next := component
		if actual != "" {
			next = actual + "/" + component
		}
		resolved, err := physicalComponent(root, actual, component, next)
		if err == os.ErrNotExist {
			return "", false, admitNarrowNameMiss(root, actual, component)
		}
		if err != nil {
			return "", false, err
		}
		entry, err := root.Lstat(resolved)
		if err != nil {
			return "", false, err
		}
		if entry.Mode()&os.ModeSymlink != 0 || i+1 < len(parts) && !entry.IsDir() {
			return "", false, fmt.Errorf("ambient SOURCE FILE requires an unqualified path mapping: %q", next)
		}
		actual = resolved
	}
	return actual, true, nil
}

func admitNarrowNameMiss(root *os.Root, directory, component string) error {
	if isASCII(component) {
		return nil
	}
	if directory == "" {
		directory = "."
	}
	d, err := root.Open(directory)
	if err != nil {
		return err
	}
	names, err := d.Readdirnames(-1)
	if err := errors.Join(err, d.Close()); err != nil {
		return err
	}
	for _, name := range names {
		if !isASCII(name) {
			return fmt.Errorf("ambient SOURCE FILE requires an unqualified narrow-character mapping: %q", component)
		}
	}
	return nil
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= 128 {
			return false
		}
	}
	return true
}
