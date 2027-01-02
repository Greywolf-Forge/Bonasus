// SPDX-License-Identifier: MIT
package assets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

func (c *Catalog) SameModelTexture(model, leaf string) (string, error) {
	if len(leaf) <= 4 || strings.ContainsAny(leaf, "/\\:\x00\r\n\t*?<>|\"") {
		return "", nil
	}
	leaf = asciiFold(leaf)
	switch path.Ext(leaf) {
	case ".dds", ".tga", ".targa", ".bmp":
	default:
		return "", nil
	}
	name := strings.TrimPrefix(enumName(model), `.\`)
	dir := packedParent(name)
	if dir == "" || !strings.HasSuffix(name, ".nif") || !modelTexturePath(name) {
		return "", nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l, origin, ok, err := c.lookupSourceEntry(name)
	if err != nil || !ok || origin.name != name || l.scope != "" {
		return "", err
	}
	if _, _, found, err := c.lookupSourceEntry(dir + `\` + leaf); err != nil || found {
		return "", err
	}
	if l.modelsBySize == nil {
		l.modelsBySize = make(map[int64][]string)
		for _, file := range l.winners {
			if strings.HasSuffix(file.name, ".nif") {
				size := l.sourceEntry(file).Size
				l.modelsBySize[size] = append(l.modelsBySize[size], file.name)
			}
		}
		for _, names := range l.modelsBySize {
			slices.Sort(names)
		}
	}
	names := l.modelsBySize[l.sourceEntry(origin).Size]
	base := name[len(dir)+1:]

	for _, sameName := range [...]bool{true, false} {
		match, ambiguous, err := c.copiedModelTexture(l, origin, names, dir, base, leaf, sameName)
		if err != nil || ambiguous || match != "" {
			return match, err
		}
	}
	return "", nil
}

func (c *Catalog) copiedModelTexture(l *layer, origin catalogOwner, names []string, dir, base, leaf string, sameName bool) (string, bool, error) {
	var match catalogOwner
	var buf *[2][16384]byte
	for _, other := range names {
		folder := packedParent(other)
		if folder == "" || folder == dir || (other[len(folder)+1:] == base) != sameName || !modelTexturePath(other) {
			continue
		}
		full := folder + `\` + leaf
		active, tex, found, err := c.lookupSourceEntry(full)
		if err != nil {
			return "", false, err
		}
		if !found || active != l || tex.name != full {
			continue
		}
		active, candidate, found, err := c.lookupSourceEntry(other)
		if err != nil {
			return "", false, err
		}
		if !found || active != l || candidate.name != other {
			continue
		}
		if buf == nil {
			buf = new([2][16384]byte)
		}
		same, err := l.samePayload(origin, candidate, buf)
		if err != nil {
			return "", false, err
		}
		if !same {
			continue
		}
		if match.name == "" {
			match = tex
			continue
		}
		if same, err := l.samePayload(match, tex, buf); err != nil || !same {
			return "", true, err
		}
	}
	return match.name, false, nil
}

func modelTexturePath(name string) bool {
	clean, err := cleanPath(name)
	return err == nil && enumName(clean) == name
}

func (l *layer) samePayload(a, b catalogOwner, buf *[2][16384]byte) (same bool, err error) {
	size := l.sourceEntry(a).Size
	if size <= 0 || size != l.sourceEntry(b).Size {
		return false, nil
	}
	left, ls, err := l.openOwner(a)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, left.Close()) }()
	right, rs, err := l.openOwner(b)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, right.Close()) }()
	if ls.Size != size || rs.Size != size {
		return false, fmt.Errorf("indexed asset size changed while comparing %q with %q", ls.Path, rs.Path)
	}
	for size > 0 {
		n := min(size, int64(len(buf[0])))
		if _, err := io.ReadFull(left, buf[0][:n]); err != nil {
			return false, err
		}
		if _, err := io.ReadFull(right, buf[1][:n]); err != nil {
			return false, err
		}
		if !bytes.Equal(buf[0][:n], buf[1][:n]) {
			return false, nil
		}
		size -= n
	}
	return true, nil
}
