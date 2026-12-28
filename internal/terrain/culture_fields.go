// SPDX-License-Identifier: MIT
package terrain

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/nap"
)

type CultureDotFields struct {
	fields map[uint32]string
	sheets map[[2]string]string
}

func loadCultureFields(c *assets.Catalog) (map[uint32]string, error) {
	names, err := c.Enumerate("Art/Terrain/Routes/Rivers/*_dots.dds")
	if err != nil {
		return nil, err
	}
	fields := make(map[uint32]string)
	for _, name := range names {
		name = strings.ReplaceAll(name, "\\", "/")
		if strings.Count(name, "/") != 4 {
			continue
		}
		f, src, err := c.Open(name)
		if err != nil {
			return nil, err
		}
		var head [40]byte
		eligible := src.Layer == c.ModName() && src.Archive == "" && src.Size >= int64(len(head))
		if eligible {
			_, err = io.ReadFull(f, head[:])
		}
		if err = errors.Join(err, f.Close()); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if eligible && string(head[32:36]) == "RIBD" {
			fields[binary.LittleEndian.Uint32(head[36:])] = name
		}
	}
	return fields, nil
}

func (d *CultureDotFields) Match(c *assets.Catalog, atlas, packed string) (string, error) {
	key := [2]string{atlas, packed}
	if name, ok := d.sheets[key]; ok {
		return name, nil
	}
	if d.fields == nil {
		fields, err := loadCultureFields(c)
		if err != nil {
			return "", err
		}
		d.fields = fields
		d.sheets = make(map[[2]string]string)
	}
	var name string
	if len(d.fields) > 0 {
		f, src, err := c.OpenEncoded(atlas, packed)
		if err != nil {
			return "", err
		}
		data, h, err := nap.ReadDDS2D(f, src.Size)
		if err = errors.Join(err, f.Close()); err != nil {
			return "", fmt.Errorf("%s: %w", atlas, err)
		}
		if h.Levels() > 3 && (h.FourCC == "DXT3" || h.FourCC == "DXT5") {
			name = d.fields[cultureAlphaKey(h.Blocks(data), h.Width, h.Height)]
		}
	}
	d.sheets[key] = name
	return name, nil
}

func cultureAlphaKey(blocks []byte, width, height uint32) uint32 {
	for level := 0; ; level++ {
		size := ((int(width) + 3) / 4) * ((int(height) + 3) / 4) * 16
		if level == 3 {
			hash := fnv.New32a()
			for at := 0; at < size; at += 16 {
				hash.Write(blocks[at : at+8])
			}
			return hash.Sum32()
		}
		blocks = blocks[size:]
		width, height = max(1, width/2), max(1, height/2)
	}
}
