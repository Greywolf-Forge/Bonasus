package nap

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"bonasusx5/internal/assets"
)

type CityIcon struct {
	Sources [3]AssetRef
	Levels  []*image.NRGBA
	SHA256  string
}

type CityIconCache struct {
	catalog *assets.Catalog
	paths   [3]string
	images  [3]*RasterAsset
}

func (c *CityIconCache) Compose(cat *assets.Catalog, descriptor, bevel, mask string) (*CityIcon, error) {
	if c.catalog != cat {
		*c = CityIconCache{catalog: cat}
	}
	return composeCityIcon(cat, descriptor, bevel, mask, c)
}

func ButtonSource(descriptor string) (path string, col, row int, err error) {
	if descriptor == "" {
		return "", 0, 0, errors.New("empty city production icon")
	}
	if descriptor[0] != ',' {
		return descriptor, 0, 0, nil
	}
	fields := strings.Split(descriptor[1:], ",")
	if len(fields) != 4 || fields[0] == "" || fields[1] == "" {
		return "", 0, 0, errors.New("invalid city production atlas descriptor")
	}
	x, e := strconv.ParseInt(fields[2], 10, 32)
	if e != nil {
		return "", 0, 0, e
	}
	y, e := strconv.ParseInt(fields[3], 10, 32)
	if e != nil {
		return "", 0, 0, e
	}
	if x < 0 || y < 0 {
		return fields[0], 0, 0, nil
	}
	if x == 0 || y == 0 {
		return fields[1], 0, 0, nil
	}
	return fields[1], int(x), int(y), nil
}

func ComposeCityIcon(c *assets.Catalog, descriptor, bevel, mask string) (*CityIcon, error) {
	return composeCityIcon(c, descriptor, bevel, mask, nil)
}

func composeCityIcon(c *assets.Catalog, descriptor, bevel, mask string, cache *CityIconCache) (*CityIcon, error) {
	file, col, row, e := ButtonSource(descriptor)
	if e != nil {
		return nil, e
	}
	var source [3]*RasterAsset
	paths := [3]string{file, bevel, mask}
	for i, path := range paths {
		if cache != nil && cache.images[i] != nil && cache.paths[i] == path {
			source[i] = cache.images[i]
			continue
		}
		source[i], e = LoadRaster(c, path)
		if e != nil {
			return nil, fmt.Errorf("city icon %s: %w", path, e)
		}
	}
	raw, edge := source[0].Levels[0], source[1].Levels[0]
	out := &CityIcon{Sources: [3]AssetRef{source[0].AssetRef, source[1].AssetRef, source[2].AssetRef}, Levels: source[2].Levels}
	pixels := out.Levels[0]
	if edge.Rect.Size() != (image.Point{64, 64}) || pixels.Rect.Size() != edge.Rect.Size() {
		return nil, errors.New("city production bevel/mask require a 64×64 surface")
	}
	rect := raw.Bounds()
	if col != 0 {
		w, h := rect.Dx(), rect.Dy()
		cell := w >> 3
		if cell == 0 || col > w/cell || row > h/cell {
			return nil, errors.New("city icon outside atlas")
		}

		inverseX, inverseY := 1/float32(w), 1/float32(h)
		u0, u1 := float32((col-1)*cell)*inverseX, float32(col*cell)*inverseX
		v0, v1 := float32((row-1)*cell)*inverseY, float32(row*cell)*inverseY
		quant := func(value float32) int { return int(math.Ceil(float64(value) - .5)) }
		x, y := quant(float32(w)*u0), quant(float32(h)*v0)
		width, height := quant(float32(float64(w)*(float64(u1)-float64(u0)))), quant(float32(float64(h)*(float64(v1)-float64(v0))))
		rect = image.Rect(x, y, x+width, y+height)
	}
	if rect.Size() != pixels.Rect.Size() || !rect.In(raw.Bounds()) {
		return nil, fmt.Errorf("city icon crop %v differs from mask %v", rect, pixels.Rect)
	}
	if cache != nil {
		for i, r := range source {
			if i == 0 && col == 0 {
				continue
			}

			var bytes int64
			for _, level := range r.Levels {
				bytes += int64(len(level.Pix))
			}
			if bytes <= 8<<20 {
				cache.paths[i], cache.images[i] = paths[i], r
			}
		}

		out.Levels = make([]*image.NRGBA, len(source[2].Levels))
		for i, level := range source[2].Levels {
			cloned := *level
			cloned.Pix = slices.Clone(level.Pix)
			out.Levels[i] = &cloned
		}
		pixels = out.Levels[0]
	}
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			at := pixels.PixOffset(x, y)
			e := edge.PixOffset(x, y)
			s := raw.PixOffset(rect.Min.X+x, rect.Min.Y+y)
			alpha := int(edge.Pix[e+3])
			inverse := 255 - alpha
			for n := range 3 {
				pixels.Pix[at+n] = byte(int(raw.Pix[s+n])*inverse/255 + int(edge.Pix[e+n])*alpha/255)
			}
			pixels.Pix[at+3] = byte(int(pixels.Pix[at+3])*inverse/255 + alpha*alpha/255)
		}
	}
	h := sha256.New()
	for _, level := range out.Levels {
		h.Write(level.Pix)
	}
	out.SHA256 = fmt.Sprintf("%x", h.Sum(nil))
	return out, nil
}
