package terrain

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"slices"
)

type heightRecipe struct {
	sources      *HeightSources
	rivers       *riverTable
	hill, peak   float32
	wrapX, wrapY bool
}

func (r *heightRecipe) riverChoice(x, y int, corners [4]*HeightPlot) (*RiverChoice, error) {
	key := riverKey(corners[0], corners[1], corners[3], corners[2])
	if key == 0 {
		return nil, nil
	}
	bucket := r.rivers.buckets[key]
	var selected RiverChoice
	switch {
	case len(bucket) != 0:
		selected = bucket[artVariant(x, y, len(bucket))]
	case len(r.rivers.buckets[31]) != 0:

		selected = r.rivers.buckets[31][0]
	case r.rivers.first != nil:

		selected = *r.rivers.first
	default:
		return nil, fmt.Errorf("no expanded RiverModel entry for four-edge key %d", key)
	}
	selected.RequestedKey = key
	return &selected, nil
}
func (r *Relief) validateAnchor(x, y int, corners [4]*HeightPlot) error {
	if r.recipe == nil || x < 0 || x >= r.width || y < 0 || y >= r.height || corners[0] == nil {
		return errors.New("river patch outside its source landscape")
	}
	return nil
}
func (r *Relief) ChooseRiver(x, y int, corners [4]*HeightPlot) (*RiverChoice, error) {
	if err := r.validateAnchor(x, y, corners); err != nil {
		return nil, err
	}
	return r.recipe.riverChoice(x, y, corners)
}
func (r *Relief) writeRawPatch(x, y int, values *heightPatch) {
	for v := range 16 {
		copy(r.pixels[(y*16+v)*r.stride+x*16:][:16], values[v*16:][:16])
	}
}

func (r *Relief) RebuildRiverPatch(x, y int, corners [4]*HeightPlot, symbol *RiverChoice) (*Relief, error) {
	if err := r.validateAnchor(x, y, corners); err != nil {
		return nil, err
	}
	col, row := x+1, r.height-y
	return r.RebuildRegion(image.Rect(col, row, col+1, row+1), func(int, int) ([4]*HeightPlot, *RiverChoice, error) { return corners, symbol, nil })
}

func (r *Relief) PlotRegion(x, y int, all bool) (image.Rectangle, error) {
	full := image.Rect(0, 0, r.width+1, r.height+1)
	if all {
		return full, nil
	}
	if x < 0 || x >= r.width || y < 0 || y >= r.height {
		return image.Rectangle{}, errors.New("plot rebuild outside map")
	}
	row := r.height - y - 1
	return image.Rect(x, row, x+2, row+2).Intersect(full), nil
}
func (r *Relief) RebuildRegion(area image.Rectangle, read func(x, y int) ([4]*HeightPlot, *RiverChoice, error)) (*Relief, error) {
	if area.Empty() || !area.In(image.Rect(0, 0, r.width+1, r.height+1)) || read == nil {
		return nil, errors.New("invalid height update extent")
	}
	out := r
	for row := area.Min.Y; row < area.Max.Y; row++ {
		for col := area.Min.X; col < area.Max.X; col++ {
			corners, symbol, e := read(col, row)
			if e != nil {
				return nil, e
			}
			sx, sy := col, row
			if r.recipe.wrapX && sx == r.width {
				sx = 0
			}
			if r.recipe.wrapY && sy == r.height {
				sy = 0
			}
			var patch heightPatch
			if e = r.recipe.compose(&patch, corners, symbol, sx, sy); e != nil {
				return nil, e
			}
			for v := range 16 {
				at := (row*16+v)*r.stride + col*16
				if !bytes.Equal(r.pixels[at:at+16], patch[v*16:][:16]) {
					if out == r {
						next := *r
						next.pixels = slices.Clone(r.pixels)
						out = &next
					}
					out.writeRawPatch(col, row, &patch)
					break
				}
			}
		}
	}
	if out != r {
		out.digest = sha256.Sum256(out.pixels)
	}
	return out, nil
}

func (r *Relief) PlotDimensions() (int, int) { return r.width, r.height }
