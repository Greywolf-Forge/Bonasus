// SPDX-License-Identifier: MIT

package session

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"bonasusx5/internal/assets"
)

func bindCampaignTheme(c *assets.Catalog, cache, entry string) (string, error) {
	name := strings.ReplaceAll(entry, "\\", "/")
	relative, generated := strings.CutPrefix(name, "X3GeneratedThemes/")
	if !generated {
		return entry, nil
	}
	if !fs.ValidPath(relative) || strings.ContainsAny(relative, ":\x00") {
		return "", &fs.PathError{Op: "load generated theme", Path: entry, Err: fs.ErrInvalid}
	}
	root, err := os.OpenRoot(cache)
	if err != nil {
		return "", err
	}
	defer root.Close()
	file := "rom-generated-vfs/" + name
	info, err := root.Lstat(file)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("generated theme is not a regular file")
	}
	data, err := root.ReadFile(file)
	if err != nil {
		return "", err
	}
	return relative, c.BindAssetTheme(relative, string(data))
}
