// SPDX-License-Identifier: MIT

package assets

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

type assetTheme struct {
	namespace, entry, wrapper string
	physical                  string
	root                      *os.Root
}

func (c *Catalog) BindAssetTheme(entry, wrapper string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return fs.ErrClosed
	}
	dir := path.Dir(entry)
	top, _, _ := strings.Cut(dir, "/")
	if !fs.ValidPath(entry) || strings.ContainsAny(entry, ":\\\x00") || dir == "." ||
		strings.EqualFold(top, "Mods") || strings.EqualFold(top, "Resource") ||
		!strings.EqualFold(path.Ext(entry), ".thm") || wrapper == "" {
		return &fs.PathError{Op: "mount asset theme", Path: entry, Err: fs.ErrInvalid}
	}
	if c.modAssetsDirectory == "" || len(c.layers) == 0 {
		return errors.New("asset theme requires a mounted mod")
	}
	if t := c.assetTheme; t != nil {
		if t.entry == entry && t.wrapper == wrapper {
			return nil
		}
		return errors.New("asset theme changed within one mounted game")
	}
	mod := c.layers[len(c.layers)-1].root
	physical, err := resourceSpelling(mod, entry)
	if err != nil {
		return err
	}
	st, err := mod.Lstat(physical)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return &fs.PathError{Op: "mount asset theme", Path: physical, Err: fs.ErrInvalid}
	}
	root, err := mod.OpenRoot(path.Dir(physical))
	if err != nil {
		return err
	}
	c.assetTheme = &assetTheme{namespace: dir, entry: entry, wrapper: wrapper, physical: path.Dir(physical), root: root}
	return nil
}

func (c *Catalog) IsAssetTheme(entry string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.assetTheme != nil && c.assetTheme.entry == entry
}

func (c *Catalog) openAssetTheme(namespace, relative string) (io.ReadCloser, Source, error) {
	c.mu.RLock()
	t := c.assetTheme
	switch {
	case c.closed:
		c.mu.RUnlock()
		return nil, Source{}, fs.ErrClosed
	case t == nil || !strings.EqualFold(t.namespace, namespace):
		c.mu.RUnlock()
		return nil, Source{}, &fs.PathError{Op: "open theme namespace", Path: namespace, Err: fs.ErrNotExist}
	case strings.HasPrefix(relative, "../"):

		c.mu.RUnlock()
		return c.openRelativeThemeBitmap("", relative)
	}
	defer c.mu.RUnlock()
	if !fs.ValidPath(relative) || strings.ContainsAny(relative, ":\\\x00") {
		return nil, Source{}, &fs.PathError{Op: "open theme resource", Path: relative, Err: fs.ErrInvalid}
	}
	if strings.EqualFold(relative, path.Base(t.entry)) {
		return io.NopCloser(strings.NewReader(t.wrapper)), Source{Layer: c.modName, Path: t.entry, Size: int64(len(t.wrapper))}, nil
	}
	actual, err := resourceSpelling(t.root, relative)
	if err != nil {
		return nil, Source{}, err
	}
	return openModule(t.root, actual, Source{Layer: c.modName, Path: path.Join(t.physical, actual)})
}
