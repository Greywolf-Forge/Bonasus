// SPDX-License-Identifier: MIT
package assets

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
)

func ambientRelativePath(candidate string) (name string, mapped bool, err error) {
	name = strings.ReplaceAll(candidate, "\\", "/")
	if name == "" || len(name) > 259 || name[0] == '/' || strings.ContainsAny(name, "*?<>|\":") {
		return "", false, nil
	}
	directory := strings.HasSuffix(name, "/")
	name = path.Clean(name)
	if name == ".." || strings.HasPrefix(name, "../") {
		return "", false, nil
	}
	if directory || name == "." {
		return "", false, fmt.Errorf("ambient source presence has no qualified directory name: %q", candidate)
	}
	for _, component := range strings.Split(name, "/") {
		if err := admitAmbientSourceBasename(component); err != nil {
			return "", false, err
		}
	}
	return name, true, nil
}

func ProbeAmbientFilePresenceASCII(candidate string) (present bool, err error) {
	name, mapped, err := ambientRelativePath(candidate)
	if err != nil || !mapped {
		return false, err
	}
	root, err := os.OpenRoot(".")
	if err != nil {
		return false, err
	}
	defer func() {
		err = errors.Join(err, root.Close())
		if err != nil {
			present = false
		}
	}()
	actual, present, err := qualifyAmbientSourceReadPath(root, name)
	if err != nil {
		return false, err
	}
	if !present {
		return false, nil
	}
	info, err := root.Lstat(actual)
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() && !info.IsDir() {
		return false, fmt.Errorf("ambient source presence has no qualified file-type mapping for %q", candidate)
	}

	return true, nil
}

func admitAmbientSourceBasename(candidate string) error {
	if candidate == "" || len(candidate) > 259 || strings.ContainsAny(candidate, "/\\:\x00*?<>|\"") ||
		strings.HasSuffix(candidate, ".") || strings.HasSuffix(candidate, " ") {
		return fmt.Errorf("ambient source presence requires a qualified basename: %q", candidate)
	}
	for _, b := range []byte(candidate) {
		if b < 32 || b == 127 {
			return fmt.Errorf("ambient source presence requires a qualified basename: %q", candidate)
		}
	}
	base := asciiFold(strings.SplitN(candidate, ".", 2)[0])
	device := base == "con" || base == "prn" || base == "aux" || base == "nul" ||
		base == "conin$" || base == "conout$"
	if len(base) == 4 && (base[:3] == "com" || base[:3] == "lpt") && base[3] >= '1' && base[3] <= '9' {
		device = true
	}
	if device {
		return fmt.Errorf("ambient source presence has no qualified Windows device mapping: %q", candidate)
	}
	return nil
}

func ExportedDriveBasenameASCII(name string) (string, bool) {
	if len(name) < 4 || len(name) > 259 || name[1] != ':' || (name[2] != '/' && name[2] != '\\') ||
		!('A' <= name[0] && name[0] <= 'Z' || 'a' <= name[0] && name[0] <= 'z') {
		return "", false
	}
	parts := strings.Split(strings.ReplaceAll(name[3:], "\\", "/"), "/")
	for _, part := range parts {
		if admitAmbientSourceBasename(part) != nil {
			return "", false
		}
	}
	return parts[len(parts)-1], true
}
