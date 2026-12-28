package assets

import (
	"io/fs"
	"path"
	"strings"
)

func (c *Catalog) FontResources() ([]string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return nil, fs.ErrClosed
	}
	seen := make(map[string]bool)
	var files []string
	for i := len(c.layers) - 1; i >= 0; i-- {
		res := c.layers[i].resource
		if res == nil {
			continue
		}
		dir, e := resolveCase(res, "Fonts")
		if isMissing(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		entries, e := fs.ReadDir(res.FS(), dir)
		if e != nil {
			return nil, e
		}
		for _, entry := range entries {
			name := entry.Name()
			switch strings.ToLower(path.Ext(name)) {
			case ".ttf", ".otf", ".ttc":
			default:
				continue
			}
			folded := strings.ToLower(name)
			if seen[folded] || entry.IsDir() {
				continue
			}
			seen[folded] = true
			files = append(files, "Resource/Fonts/"+name)
		}
	}
	return files, nil
}
