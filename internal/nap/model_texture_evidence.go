// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"fmt"
	"strings"

	"bonasusx5/internal/assets"
)

func verifiedModelTexture(c *assets.Catalog, model, leaf string, report func(string)) (string, error) {
	matches, err := c.RelatedTextureModels(model, leaf)
	if err != nil || len(matches) == 0 {
		return "", err
	}
	load := func(name string) ([]textureUse, error) {
		if len(name) > 259 || admitCurrentSourceFileName(name) != nil {
			return nil, nil
		}
		f, src, ok, err := c.OpenSourceEntry(name)
		if err != nil || !ok {
			return nil, err
		}
		data, _, err := sourceBytesFromReader(f, src)
		if err != nil {
			return nil, err
		}
		geometry, err := DecodeGeometry(data)
		if err != nil {
			report(fmt.Sprintf("Bonasus extension could not verify texture %q in %q: %v", leaf, name, err))
			return nil, nil
		}
		return modelTextureUses(geometry, leaf), nil
	}
	wanted, err := load(model)
	if err != nil || len(wanted) == 0 {
		return "", err
	}
	for _, match := range matches {
		found, err := load(match.Model)
		if err != nil {
			return "", err
		}
		if coversTextureUses(found, wanted, match.FolderQualified) {
			return match.Texture, nil
		}
	}
	return "", nil
}

type textureUse struct {
	slot, shape, kind string
	data              []byte
}

func modelTextureUses(m *Geometry, leaf string) []textureUse {
	records := m.Walk.Records
	var uses []textureUse
	for _, g := range m.Shapes {
		for _, link := range records[g.Object].References {
			if link.Value < 0 || int(link.Value) >= len(records) || records[link.Value].Type != "NiTexturingProperty" {
				continue
			}
			for _, slot := range records[link.Value].References {
				if slot.Value < 0 || int(slot.Value) >= len(records) || records[slot.Value].Type != "NiSourceTexture" ||
					!strings.EqualFold(records[slot.Value].ExternalTexture, leaf) {
					continue
				}
				if !strings.HasPrefix(slot.Role, "texture[") || !strings.HasSuffix(slot.Role, "].source") ||
					g.Data.VertexCount == 0 || len(g.Data.UVSets) == 0 || len(g.Data.TriangleIndices) == 0 {
					return nil
				}
				data := &records[g.Data.RecordIndex]
				uses = append(uses, textureUse{slot.Role, g.Name, data.Type, data.Raw})
			}
		}
	}
	return uses
}

func coversTextureUses(found, wanted []textureUse, folderQualified bool) bool {
nextUse:
	for _, want := range wanted {
		for _, use := range found {
			if use.slot != want.slot {
				continue
			}
			if folderQualified || (want.shape != "" && use.shape == want.shape && use.kind == want.kind &&
				len(want.data) != 0 && bytes.Equal(use.data, want.data)) {
				continue nextUse
			}
		}
		return false
	}
	return len(wanted) != 0
}
