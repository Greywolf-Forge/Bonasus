// SPDX-License-Identifier: MIT
package assets

import "strings"

func (c *Catalog) ModelSpelling(request string) (string, error) {
	name := strings.TrimPrefix(enumName(request), `.\`)
	if strings.ContainsAny(name, ":\x00*?<>|\"") {
		return "", nil
	}
	dir := packedParent(name)
	if dir == "" {
		return "", nil
	}
	leaf := name[len(dir)+1:]
	var trimmed []string
	hasArtRoot := false
	for part := range strings.SplitSeq(dir, `\`) {
		part = strings.TrimRight(part, " ")
		if part == "" || part == "." || part == ".." {
			return "", nil
		}
		hasArtRoot = hasArtRoot || part == "art"
		trimmed = append(trimmed, part)
	}
	directory := strings.Join(trimmed, `\`)
	var literal, key string
	switch {
	case directory != dir && len(leaf) > 4 && strings.HasSuffix(leaf, ".nif"):
		literal = directory + `\` + leaf
	case directory == dir && len(leaf) > 5 && leaf[len(leaf)-1] == leaf[len(leaf)-2] && strings.HasSuffix(leaf[:len(leaf)-1], ".nif"):
		literal = name[:len(name)-1]
	default:
		key = modelDirectoryKey(name)

		if !hasArtRoot && directory == dir && len(leaf) > 4 && strings.HasSuffix(leaf, ".nif") {
			literal = `art\` + name
		}
	}
	if literal == "" && key == "" {
		return "", nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, _, found, err := c.lookupSourceEntry(name); err != nil || found {
		return "", err
	}
	if literal != "" {
		_, entry, ok, err := c.lookupSourceEntry(literal)
		if err != nil {
			return "", err
		}
		if !ok || entry.name != literal {
			literal = ""
		}
	}
	if key == "" {
		return literal, nil
	}
	if c.modelSpellings == nil {
		index := make(map[string]string)
		for j := range c.layers {
			l := &c.layers[j]
			for _, file := range l.winners {
				k := modelDirectoryKey(file.name)
				if k == "" {
					continue
				}
				active, entry, ok, err := c.lookupSourceEntry(file.name)
				if err != nil {
					return "", err
				}
				if !ok || active != l || entry.name != file.name {
					continue
				}
				if _, exists := index[k]; exists {
					index[k] = ""
				} else {
					index[k] = file.name
				}
			}
		}
		c.modelSpellings = index
	}
	if match, found := c.modelSpellings[key]; found {
		if literal != "" {
			return "", nil
		}
		return match, nil
	}
	return literal, nil
}

func modelDirectoryKey(name string) string {
	if !strings.HasSuffix(name, ".nif") || strings.ContainsAny(name, ":\x00*?<>|\"") {
		return ""
	}
	i := strings.LastIndexByte(name, '\\')
	if i <= 0 || !strings.ContainsAny(name[:i], " _") || len(name[i+1:]) <= 4 {
		return ""
	}
	for component := range strings.SplitSeq(name[:i], `\`) {
		if component == "" || component == "." || component == ".." {
			return ""
		}
	}
	return strings.ReplaceAll(name[:i], "_", " ") + name[i:]
}
