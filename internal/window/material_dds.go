//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/bits"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

func (w *Window) materialDDS(c *assets.Catalog, path string, cube bool) (cachedTexture, error) {
	if err := w.check(); err != nil {
		return cachedTexture{}, err
	}
	if c == nil || w.textures.byPath == nil {
		return cachedTexture{}, errors.New("material DDS requires an active profile and input catalog")
	}
	start := w.assetStart()
	file, src, err := c.Open(path)
	if err != nil {
		return cachedTexture{}, err
	}
	hash := sha256.New()
	reader := io.TeeReader(file, hash)
	var image nap.DDSCube
	var data []byte
	var header nap.DDSHeader
	if cube {
		image, err = nap.ReadDDSCube(reader, src.Size)
	} else {
		data, header, err = nap.ReadDDS2D(reader, src.Size)
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return cachedTexture{}, fmt.Errorf("material DDS %s: %w", src.Path, err)
	}
	w.assetWork.Read.record(start, int(src.Size))
	digest := fmt.Sprintf("%x", hash.Sum(nil))
	key := fmt.Sprintf("\x00material/%t/%s/%q/%q/%q", cube, digest, src.Layer, src.Archive, src.Path)
	if tex, ok := w.textures.byPath[key]; ok {
		if w.measureAssets {
			w.assetWork.CacheHits++
		}
		return tex, nil
	}
	if !cube {
		if n := header.Levels(); n > 1 && int(n) != bits.Len32(max(header.Width, header.Height)) {
			return cachedTexture{}, errors.New("material DDS needs an authored level clamp for a partial chain")
		}
		return w.cacheDDS2D(key, src, data, header, false, digest)
	}
	tex, err := w.uploadDecodedDDSCube(image)
	if err != nil {
		return cachedTexture{}, err
	}
	tex.info.Path, tex.info.Layer, tex.info.Archive, tex.info.SourceSHA256 = src.Path, src.Layer, src.Archive, digest
	w.textures.byPath[key] = tex
	return tex, nil
}

type waterTextures struct {
	owner                            *Window
	normal, coast, grid, environment cachedTexture
	generation                       uint64
}

func (w *Window) prepareWaterTextures(c *assets.Catalog, source terrain.WaterAppearance) (waterTextures, error) {
	var out waterTextures
	for _, input := range []struct {
		path string
		cube bool
		dst  *cachedTexture
	}{
		{source.Normal, false, &out.normal}, {source.Coast, false, &out.coast},
		{source.Grid, false, &out.grid}, {source.Environment, true, &out.environment},
	} {
		tex, err := w.materialDDS(c, input.path, input.cube)
		if err != nil {
			return waterTextures{}, err
		}
		*input.dst = tex
	}
	out.owner, out.generation = w, w.textures.generation
	return out, nil
}
