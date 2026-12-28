package assets

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"
)

func IsWorldBuilder(name string) bool {
	switch strings.ToLower(path.Ext(strings.ReplaceAll(name, "\\", "/"))) {
	case ".civbeyondswordwbsave", ".civ4worldbuildersave", ".civwarlordswbsave":
		return true
	}
	return false
}

type mapRoot struct {
	root             *os.Root
	layer, directory string
	files            map[string]string
	ordered          []string
}

func (c *Catalog) mountMapRoot(root *os.Root, layer, directory string) error {
	entries, err := WindowsEntries(root)
	if err != nil {
		root.Close()
		return err
	}
	r := mapRoot{root: root, layer: layer, directory: directory, files: map[string]string{}}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.EqualFold(path.Ext(name), ".py") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			root.Close()
			return err
		}
		if uint32(info.Size()) == 0 {
			continue
		}
		key := asciiFold(name[:len(name)-3])
		if earlier, found := r.files[key]; found {
			root.Close()
			return fmt.Errorf("%w: map files %q and %q in %s/%s", ErrAmbiguous, earlier, name, layer, directory)
		}
		r.files[key] = name
		r.ordered = append(r.ordered, name)
	}
	c.mapRoots = append(c.mapRoots, r)
	return nil
}

func (c *Catalog) mountMaps(installation, active *os.Root, mod string, user UserAssets) error {
	var dirs = []struct{ layer, directory string }{{"Base", "PublicMaps"}, {"Warlords", "Warlords/PublicMaps"}, {"BTS", "Beyond the Sword/PublicMaps"}}
	mount := func(owner *os.Root, layer, directory string) error {
		name, err := resolveCase(owner, directory)
		if isMissing(err) {
			return nil
		}
		if err != nil {
			return err
		}
		r, err := owner.OpenRoot(name)
		if err != nil {
			return err
		}
		return c.mountMapRoot(r, layer, path.Base(name))
	}
	for _, d := range dirs {
		if err := mount(installation, d.layer, d.directory); err != nil {
			return err
		}
	}
	if user.PublicMaps != "" {
		r, err := os.OpenRoot(user.PublicMaps)
		if err != nil {
			return err
		}
		if err = c.mountMapRoot(r, "User", "PublicMaps"); err != nil {
			return err
		}
	} else if user.PersonalDirectory != "" {
		personal, err := os.OpenRoot(user.PersonalDirectory)
		if err != nil {
			return err
		}
		err = mount(personal, "User", "PublicMaps")
		defer personal.Close()
		if err != nil {
			return err
		}
	}
	if mod != "" {
		for _, d := range []string{"PublicMaps", "PrivateMaps"} {
			if err := mount(active, mod, d); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Catalog) mapModule(key string) (*mapRoot, string) {
	for i := len(c.mapRoots) - 1; i >= 0; i-- {
		r := &c.mapRoots[i]
		if file, ok := r.files[key]; ok {
			return r, file
		}
	}
	return nil, ""
}

type MapSource struct {
	Layer, Path string
	Name        string `json:",omitempty"`
}

func (c *Catalog) MapSources() ([]MapSource, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return nil, fs.ErrClosed
	}

	roots := slices.Clone(c.mapRoots)
	rank := func(r mapRoot) int {
		switch {
		case r.layer == c.modName && c.modName != "":
			return 0
		case r.layer == "User":
			return 1
		default:
			return 2
		}
	}
	slices.SortStableFunc(roots, func(a, b mapRoot) int { return rank(a) - rank(b) })
	var out []MapSource
	seen := map[string]bool{}
	for _, root := range roots {

		if c.hideCommonMaps && root.layer != c.modName {
			continue
		}
		for _, file := range root.ordered {
			name := file[:len(file)-len(path.Ext(file))]
			if seen[name] {
				continue
			}
			seen[name] = true
			effective, actual := c.mapModule(asciiFold(name))
			out = append(out, MapSource{Layer: effective.layer, Path: path.Join(effective.directory, actual), Name: name})
		}
	}
	return out, nil
}

func openModule(r *os.Root, name string, src Source) (io.ReadCloser, Source, error) {
	f, err := r.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, Source{}, err
	}
	stat, err := f.Stat()
	if err != nil {
		return nil, Source{}, errors.Join(err, f.Close())
	}
	if !stat.Mode().IsRegular() {
		f.Close()
		return nil, Source{}, fmt.Errorf("module is not a regular file: %s", name)
	}
	src.Size = stat.Size()
	return f, src, nil
}

func (c *Catalog) LookupMap(name string) (MapSource, bool, error) {
	if strings.EqualFold(path.Ext(name), ".py") {
		name = name[:len(name)-3]
	}
	if name == "" || strings.ContainsAny(name, "./\\:\x00") {
		return MapSource{}, false, nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return MapSource{}, false, fs.ErrClosed
	}
	r, f := c.mapModule(asciiFold(name))
	if r == nil {
		return MapSource{}, false, nil
	}
	return MapSource{Layer: r.layer, Path: path.Join(r.directory, f)}, true, nil
}
