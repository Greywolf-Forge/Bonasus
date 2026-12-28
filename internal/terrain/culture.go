package terrain

import (
	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/pc24"
	"errors"
	"math"
	"slices"
)

type CultureCell struct {
	Color [4]float32
	Water bool
	River *RiverChoice
}
type CultureLayer struct {
	Color [4]float32
	Cell  int
}
type CulturePiece struct {
	X, Y, Quarter      int
	Atlas, AtlasPacked string
	Layers             [4]CultureLayer
}

type CultureBorders struct {
	Pieces []CulturePiece
}

func (s *Surface) Culture() *CultureBorders { return s.culture }
func (s *Surface) WithCulture(c *CultureBorders) *Surface {
	if s.captureBase || s.culture == c {
		return s
	}
	v := *s
	v.culture = c
	return &v
}

func BuildCulture(w, h int, wx, wy bool, cells []CultureCell, stream *graphicscrt.Stream) (*CultureBorders, error) {
	if w < 1 || h < 1 || w > math.MaxInt-2 || h > math.MaxInt-2 || w+2 > math.MaxInt/(h+2) || (w+2)*(h+2) != len(cells) || stream == nil {
		return nil, errors.New("invalid culture border grid")
	}
	at := func(x, y int) *CultureCell { return &cells[(y+1)*(w+2)+x+1] }
	sum := func(c [4]float32) float64 {
		return pc24.Add(pc24.Add(pc24.Add(float64(c[3]), float64(c[2])), float64(c[1])), float64(c[0]))
	}
	reconcile := func(a, b *CultureCell) {
		if sum(a.Color) > sum(b.Color) {
			b.Color = a.Color
		} else {
			a.Color = b.Color
		}
	}
	for _, c := range cells {
		for _, v := range c.Color {
			if !finite(v) {
				return nil, errors.New("nonfinite viewer color")
			}
		}
	}
	if wx {
		for y := -1; y <= h; y++ {
			reconcile(at(-1, y), at(w-1, y))
			reconcile(at(0, y), at(w, y))
		}
	}
	if wy {
		for x := -1; x <= w; x++ {
			reconcile(at(x, -1), at(x, h-1))
			reconcile(at(x, 0), at(x, h))
		}
	}
	out := &CultureBorders{}
	for y := 0; y <= h; y++ {
		for x := 0; x <= w; x++ {
			ne, nw, sw, se := at(x, y), at(x-1, y), at(x-1, y-1), at(x, y-1)
			colors := [4][4]float32{ne.Color, nw.Color, sw.Color, se.Color}
			if colors[0] == colors[1] && colors[1] == colors[2] && colors[2] == colors[3] {
				continue
			}
			q := int(stream.First(5*uint32(x)+13*uint32(y)) % 4)
			atlas := "Art/Terrain/Routes/Rivers/NoRiverBorder.dds"
			var packed string
			if r := nw.River; r != nil {
				if r.Rotation < 0 || r.Rotation >= 4 || r.Border == "" {
					return nil, errors.New("invalid active river border material")
				}
				q, atlas, packed = r.Rotation, r.Border, r.BorderPacked
			} else if ne.Water && nw.Water && sw.Water && se.Water {
				atlas = "Art/Terrain/Routes/Rivers/NoRiverCurvedBorder.dds"
			}
			out.Pieces = append(out.Pieces, CulturePiece{X: x, Y: y, Quarter: q, Atlas: atlas, AtlasPacked: packed, Layers: cultureLayers(colors, q)})
		}
	}
	return out, nil
}

func cultureLayers(colors [4][4]float32, quarter int) [4]CultureLayer {
	masks := [...]int{3, 12, 4, 8, 7, 11, 6, 9, 2, 1, 14, 13}
	var rotated [4][4]float32
	var layers [4]CultureLayer
	for i, c := range colors {
		rotated[(i+quarter)%4] = c
		layers[i].Cell = -1
	}
	seen, n := 0, 0
	for i, c := range rotated {
		if seen&(1<<i) != 0 {
			continue
		}
		mask := 1 << i
		for _, step := range [...]int{1, 3} {
			for d := 1; d <= 2; d++ {
				j := (i + step*d) % 4
				if rotated[j] != c {
					break
				}
				mask |= 1 << j
			}
		}
		layers[n] = CultureLayer{Color: c, Cell: slices.Index(masks[:], mask)}
		seen |= mask
		n++
	}
	return layers
}
