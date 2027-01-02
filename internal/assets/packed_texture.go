// SPDX-License-Identifier: MIT
package assets

import (
	"slices"
	"strings"
)

func (c *Catalog) PackedTextureSibling(model, leaf string) (string, error) {
	return c.textureSibling(model, leaf, false)
}

func (c *Catalog) NamedTextureSibling(model, leaf string) (string, error) {
	return c.textureSibling(model, leaf, true)
}

func (c *Catalog) textureSibling(model, leaf string, named bool) (string, error) {
	if len(leaf) <= 4 || strings.ContainsAny(leaf, "/\\:\x00*?<>|\"") {
		return "", nil
	}
	leaf = asciiFold(leaf)
	name := strings.TrimPrefix(enumName(model), `.\`)
	if !strings.HasSuffix(leaf, ".dds") || !strings.HasSuffix(name, ".nif") {
		return "", nil
	}

	dir := packedParent(name)
	family := packedParent(dir)
	if depth := strings.Count(family, `\`); depth < 1 || !named && depth < 2 {
		return "", nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l, origin, ok, err := c.lookupSourceEntry(name)
	if err != nil || !ok || origin.name != name || l.scope != "" || !named && (origin.archive < 0 || !l.overlay()) {
		return "", err
	}
	files := l.textureFiles(leaf)
	if len(files) != 1 {
		return "", nil
	}
	match := files[0]
	other := packedParent(match)
	if match == "" || other == dir || packedParent(other) != family {
		return "", nil
	}
	if named {
		folder := other[len(family)+1:]
		if !texturePrefix(leaf, folder) {
			return "", nil
		}
	}
	active, file, ok, err := c.lookupSourceEntry(match)
	if err != nil || !ok || active != l || file.archive != origin.archive || file.name != match {
		return "", err
	}
	return match, nil
}

func texturePrefix(leaf, stem string) bool {
	suffix, found := strings.CutPrefix(leaf, stem)
	return found && stem != "" && len(suffix) != 0 && strings.IndexByte("_.- ", suffix[0]) >= 0
}

func (l *layer) textureFiles(leaf string) []string {
	if l.textureNames == nil {
		l.textureNames = make(map[string][]string)
		l.folderModels = make(map[string][]string)
		for _, file := range l.winners {
			if strings.HasSuffix(file.name, ".dds") {
				key := file.name[strings.LastIndexByte(file.name, '\\')+1:]
				l.textureNames[key] = append(l.textureNames[key], file.name)
			} else if strings.HasSuffix(file.name, ".nif") {
				folder := packedParent(file.name)
				l.folderModels[folder] = append(l.folderModels[folder], file.name)
			}
		}
		for _, names := range l.textureNames {
			slices.Sort(names)
		}
		for _, models := range l.folderModels {
			slices.Sort(models)
		}
	}
	return l.textureNames[leaf]
}

func packedParent(name string) string {
	if i := strings.LastIndexByte(name, '\\'); i >= 0 {
		return name[:i]
	}
	return ""
}
