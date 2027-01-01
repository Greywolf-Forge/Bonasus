// SPDX-License-Identifier: MIT

package assets

import (
	"io/fs"
	"strings"
)

func (c *Catalog) modFile(name string) (*layer, string, error) {
	name, err := cleanPath(name)
	if err != nil {
		return nil, "", err
	}
	for i := range c.layers {
		l := &c.layers[i]
		if strings.HasPrefix(l.retailRoot, `mods\`) {
			actual, err := resolveCase(l.root, name)
			return l, actual, err
		}
	}
	return nil, "", fs.ErrNotExist
}

func (c *Catalog) HasModFile(path string) (bool, error) {
	l, name, err := c.modFile(path)
	if err == nil {
		var info fs.FileInfo
		info, err = l.root.Stat(name)
		if err == nil {
			return info.Mode().IsRegular(), nil
		}
	}
	if isMissing(err) {
		return false, nil
	}
	return false, err
}

func (c *Catalog) ModEntries(path string) ([]fs.DirEntry, error) {
	l, name, err := c.modFile(path)
	if err != nil {
		if isMissing(err) {
			return nil, nil
		}
		return nil, err
	}
	entries, err := fs.ReadDir(l.root.FS(), name)
	if err != nil {
		return nil, err
	}
	out := entries[:0]
	for _, v := range entries {
		if v.IsDir() || v.Type().IsRegular() {
			out = append(out, v)
		}
	}

	sortWindowsEntries(out)
	return out, nil
}
