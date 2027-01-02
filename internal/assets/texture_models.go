// SPDX-License-Identifier: MIT
package assets

import "strings"

type TextureModel struct {
	Texture, Model  string
	FolderQualified bool
}

func (c *Catalog) RelatedTextureModels(model, leaf string) ([]TextureModel, error) {
	if len(leaf) <= 4 || strings.ContainsAny(leaf, "/\\:\x00\r\n\t*?<>|\"") {
		return nil, nil
	}
	leaf = asciiFold(leaf)
	name := strings.TrimPrefix(enumName(model), `.\`)
	dir := packedParent(name)
	family := packedParent(dir)
	if !strings.HasPrefix(family, `art\`) || !strings.HasSuffix(name, ".nif") ||
		!strings.HasSuffix(leaf, ".dds") || !modelTexturePath(name) {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l, origin, ok, err := c.lookupSourceEntry(name)
	if err != nil || !ok || origin.name != name || l.scope != "" {
		return nil, err
	}
	if _, _, found, err := c.lookupSourceEntry(dir + `\` + leaf); err != nil || found {
		return nil, err
	}
	files := l.textureFiles(leaf)
	category, _, _ := strings.Cut(strings.TrimPrefix(family, `art\`), `\`)
	if category == "" || len(files) == 0 {
		return nil, nil
	}
	prefix := `art\` + category + `\`
	siblings := 0
	for _, file := range files {
		if packedParent(packedParent(file)) == family {
			siblings++
		}
	}
	var first catalogOwner
	var buf *[2][16384]byte
	for _, file := range files {
		active, tex, found, err := c.lookupSourceEntry(file)
		if err != nil || !found || active != l || tex.name != file || !modelTexturePath(file) ||
			(tex.archive < 0) != (origin.archive < 0) {
			return nil, err
		}
		if first.name == "" {
			first = tex
			continue
		}
		if buf == nil {
			buf = new([2][16384]byte)
		}
		if same, err := l.samePayload(first, tex, buf); err != nil || !same {
			return nil, err
		}
	}
	var matches []TextureModel
	for _, texture := range files {
		if !strings.HasPrefix(texture, prefix) {
			continue
		}
		folder := packedParent(texture)
		base := folder[strings.LastIndexByte(folder, '\\')+1:]
		named := siblings == 1 && packedParent(folder) == family && texturePrefix(leaf, base)
		for _, file := range l.folderModels[folder] {
			active, candidate, found, err := c.lookupSourceEntry(file)
			if err != nil {
				return nil, err
			}
			if !found || active != l || candidate.name != file || (candidate.archive < 0) != (origin.archive < 0) || !modelTexturePath(file) {
				continue
			}
			byFolder := named && file == folder+`\`+base+".nif"
			matches = append(matches, TextureModel{Texture: texture, Model: file, FolderQualified: byFolder})
			if byFolder {
				last := len(matches) - 1
				matches[0], matches[last] = matches[last], matches[0]
			}
		}
	}
	return matches, nil
}
