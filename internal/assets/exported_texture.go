// SPDX-License-Identifier: MIT
package assets

import "strings"

func (c *Catalog) ExportedArtTexture(model, request string) (string, error) {
	leaf, ok := ExportedDriveBasenameASCII(request)
	if !ok || len(leaf) <= 4 || !strings.HasSuffix(asciiFold(leaf), ".dds") {
		return "", nil
	}
	name := strings.TrimPrefix(enumName(model), `.\`)
	if !strings.HasPrefix(name, `art\`) || !strings.HasSuffix(name, ".nif") || !modelTexturePath(name) {
		return "", nil
	}
	full := enumName(request)
	start := strings.Index(full, `\art\`)
	if start < 0 || start != strings.LastIndex(full, `\art\`) {
		return "", nil
	}
	candidate := full[start+1:]
	if !modelTexturePath(candidate) {
		return "", nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	layer, origin, ok, err := c.lookupSourceEntry(name)
	if err != nil || !ok || origin.name != name || layer.scope != "" {
		return "", err
	}
	active, texture, ok, err := c.lookupSourceEntry(candidate)
	if err != nil || !ok || active != layer || texture.name != candidate {
		return "", err
	}
	return candidate, nil
}
