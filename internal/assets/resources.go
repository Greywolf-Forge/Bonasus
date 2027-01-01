package assets

import (
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func (l *layer) mountResource(installation *os.Root, layerDir string) error {
	parent, err := installation.OpenRoot(layerDir)
	if err != nil {
		return err
	}
	defer parent.Close()
	dir, err := resolveCase(parent, "Resource")
	if isMissing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	l.resource, err = parent.OpenRoot(dir)
	return err
}

func (c *Catalog) OpenUI(logical string) (io.ReadCloser, Source, error) {
	return c.openUI(logical, allLayers)
}

func (c *Catalog) OpenMountedImage(logical, archiveKey string) (io.ReadCloser, Source, error) {
	if archiveKey != "" {
		return c.openAsset(logical, archiveKey, mountedLayers)
	}
	return c.openUI(logical, mountedLayers)
}

func (c *Catalog) openUI(logical string, mode assetLookup) (io.ReadCloser, Source, error) {
	name, err := cleanPath(logical)
	if err != nil {
		return nil, Source{}, err
	}
	namespace, relative, ok := strings.Cut(name, "/")
	if !ok || !strings.EqualFold(namespace, "resource") {
		return c.openAsset(name, "", mode)
	}
	return c.openResource(name, relative, "", false)
}

func (c *Catalog) OpenThemeResource(namespace, relative string) (io.ReadCloser, Source, error) {
	mod := ""
	if !strings.EqualFold(namespace, "Resource") {
		if c.modName == "" || !strings.EqualFold(namespace, "Mods/"+c.modName+"/Resource") {
			return c.openAssetTheme(namespace, relative)
		}
		mod = c.modName
	}
	if strings.HasPrefix(relative, "../") {
		return c.openRelativeThemeBitmap(mod, relative)
	}
	name, err := cleanPath(relative)
	if err != nil {
		return nil, Source{}, err
	}
	return c.openResource(namespace+"/"+name, name, mod, true)
}

func (c *Catalog) openRelativeThemeBitmap(mod, operand string) (io.ReadCloser, Source, error) {
	rest := operand
	for strings.HasPrefix(rest, "../") {
		rest = rest[3:]
	}
	if _, err := cleanPath(rest); err != nil {
		return nil, Source{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return nil, Source{}, fs.ErrClosed
	}
	var owner *layer
	var name string
	for i := range c.layers {
		from := &c.layers[i]
		if from.resource == nil || strings.HasPrefix(from.retailRoot, `mods\`) != (mod != "") {
			continue
		}
		candidate := asciiFold(filepath.ToSlash(filepath.Join(from.resource.Name(), filepath.FromSlash(operand))))
		for j := range c.layers {
			to := &c.layers[j]
			if to.resource == nil {
				continue
			}
			inner, ok := strings.CutPrefix(candidate, asciiFold(filepath.ToSlash(filepath.Clean(to.resource.Name())))+"/")
			if !ok || !fs.ValidPath(inner) || inner == "." {
				continue
			}
			if owner != nil && (owner != to || name != inner) {
				return nil, Source{}, &fs.PathError{Op: "resolve relative theme bitmap", Path: operand, Err: ErrAmbiguous}
			}
			owner, name = to, inner
		}
	}
	if owner == nil {
		return nil, Source{}, &fs.PathError{Op: "resolve relative theme bitmap", Path: operand, Err: fs.ErrNotExist}
	}
	actual, err := resourceSpelling(owner.resource, name)
	if err != nil {
		return nil, Source{}, err
	}
	return openModule(owner.resource, actual, Source{Layer: owner.name, Overlay: owner.overlay(), Path: path.Join("Resource", actual)})
}

func (c *Catalog) openResource(name, relative, mod string, scoped bool) (io.ReadCloser, Source, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return nil, Source{}, fs.ErrClosed
	}
	for i := len(c.layers) - 1; i >= 0; i-- {
		l := &c.layers[i]
		isMod := strings.HasPrefix(l.retailRoot, `mods\`)
		if l.resource == nil || scoped && isMod != (mod != "") {
			continue
		}
		actual, err := resourceSpelling(l.resource, relative)
		if isMissing(err) {
			continue
		}
		if err != nil {
			return nil, Source{}, err
		}
		return openModule(l.resource, actual, Source{Layer: l.name, Overlay: l.overlay(), Path: path.Join("Resource", actual)})
	}
	return nil, Source{}, &fs.PathError{Op: "resolve UI resource", Path: name, Err: fs.ErrNotExist}
}

func resourceSpelling(dir *os.Root, name string) (string, error) {
	actual := "."
	for _, component := range strings.Split(name, "/") {
		next, err := physicalComponent(dir, actual, component, path.Join(actual, component))
		if err != nil {
			return "", err
		}
		actual = next
	}
	return actual, nil
}
