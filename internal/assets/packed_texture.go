// SPDX-License-Identifier: MIT
package assets

import "strings"

func (c *Catalog) PackedTextureSibling(model, leaf string) (string, error) {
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
	if strings.Count(family, `\`) < 2 {
		return "", nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l, origin, ok, err := c.lookupSourceEntry(name)
	if err != nil || !ok || origin.name != name || origin.archive < 0 || !l.overlay() || l.scope != "" {
		return "", err
	}
	if l.textureNames == nil {
		l.textureNames = make(map[string]string)
		for _, file := range l.winners {
			if !strings.HasSuffix(file.name, ".dds") {
				continue
			}
			key := file.name[strings.LastIndexByte(file.name, '\\')+1:]
			if _, seen := l.textureNames[key]; seen {
				l.textureNames[key] = ""
			} else {
				l.textureNames[key] = file.name
			}
		}
	}
	match := l.textureNames[leaf]
	other := packedParent(match)
	if match == "" || other == dir || packedParent(other) != family {
		return "", nil
	}
	active, file, ok, err := c.lookupSourceEntry(match)
	if err != nil || !ok || active != l || file.archive != origin.archive || file.name != match {
		return "", err
	}
	return match, nil
}

func packedParent(name string) string {
	if i := strings.LastIndexByte(name, '\\'); i >= 0 {
		return name[:i]
	}
	return ""
}
