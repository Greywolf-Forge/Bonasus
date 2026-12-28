//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/nap"
)

func renamedModelDDS(c *assets.Catalog, model assets.Source, leaf string) (data []byte, header nap.DDSHeader, src assets.Source, err error) {
	stream := strings.ReplaceAll(model.Path, "\\", "/")
	dir := path.Dir(stream)
	owner := path.Base(dir)
	template, _, modelPrefix := strings.Cut(path.Base(stream), "_")
	prefix, suffix, texturePrefix := strings.Cut(leaf, "_")
	if !modelPrefix || !texturePrefix || !strings.EqualFold(template, prefix) ||
		template == "" || template == "." || template == ".." || strings.ContainsAny(leaf, "/\\:\x00") ||
		dir == "." || strings.EqualFold(template, owner) ||
		!strings.EqualFold(path.Ext(stream), ".nif") || !strings.EqualFold(path.Ext(leaf), ".dds") {
		return nil, header, src, fs.ErrNotExist
	}
	local := path.Join(dir, owner+"_"+suffix)
	reader, src, err := c.Open(local)
	if err != nil {
		return nil, header, src, err
	}
	defer func() { err = errors.Join(err, reader.Close()) }()
	if src.Layer != model.Layer {
		return nil, header, src, fs.ErrNotExist
	}
	original, ref, err := c.Open(path.Join(path.Dir(dir), template, leaf))
	if err != nil {
		return nil, header, src, err
	}
	defer func() { err = errors.Join(err, original.Close()) }()
	if src.Size != ref.Size {
		return nil, header, src, fs.ErrNotExist
	}
	data, header, err = nap.ReadDDS2D(reader, src.Size)
	if err != nil {
		return nil, header, src, err
	}

	var buf [32 * 1024]byte
	for remaining := data; len(remaining) > 0; {
		block := buf[:min(len(remaining), len(buf))]
		if _, err := io.ReadFull(original, block); err != nil {
			return nil, header, src, err
		}
		if !bytes.Equal(block, remaining[:len(block)]) {
			return nil, header, src, fs.ErrNotExist
		}
		remaining = remaining[len(block):]
	}
	return data, header, src, nil
}
