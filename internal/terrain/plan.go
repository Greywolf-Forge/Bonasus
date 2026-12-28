package terrain

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
)

type Atlas struct{ Width, Height int }
type Vertex struct{ X, Y, U, V, Light float32 }
type Batch struct {
	Texture, Grid, Detail string
	Alpha                 bool
	Order                 int

	AnchorRank int
	Vertices   []Vertex
	Indices    []int32
}
type Plan struct {
	Width, Height          int
	Batches                []Batch
	Patches, Quads         int
	MinX, MinY, MaxX, MaxY float32
}
type layer struct{ id, mask int }

func adjacent(x, n int, wrap bool) int {
	if wrap {
		return (x%n + n) % n
	}
	return max(0, min(n-1, x))
}

func (s *Surface) ordinaryAt(x, y int, wx, wy bool, w, h int, scratch []layer) []layer {
	ordinary := scratch[:0]
	for i, p := range [4][2]int{{x - 1, y}, {x, y}, {x, y - 1}, {x - 1, y - 1}} {
		a, b := adjacent(p[0], w, wx), adjacent(p[1], h, wy)
		id := s.tiles[b*w+a].Terrain
		found := slices.IndexFunc(ordinary, func(row layer) bool { return s.materials[row.id].Order == s.materials[id].Order })
		if found < 0 {
			ordinary = append(ordinary, layer{id, 1 << i})
		} else {
			ordinary[found].mask |= 1 << i
		}
	}
	return ordinary
}

func (s *Surface) compareLayerOrder(a, b layer) int {
	return cmp.Compare(s.materials[a.id].Order, s.materials[b.id].Order)
}

func (s *Surface) layers(x, y int, scratch []layer) ([]layer, error) {
	sz := s.fog.Size()
	wx, wy := s.fog.Wrapping()
	exposed := false
	ordinary := s.ordinaryAt(x, y, wx, wy, sz.X, sz.Y, scratch)
	var hills, peaks int
	for i, p := range [4][2]int{{x - 1, y}, {x, y}, {x, y - 1}, {x - 1, y - 1}} {
		a, b := adjacent(p[0], sz.X, wx), adjacent(p[1], sz.Y, wy)
		tile := s.tiles[b*sz.X+a]

		if (!wx && p[0] != a) || (!wy && p[1] != b) {
			continue
		}
		exposed = exposed || s.includesPlot(a, b)
		switch tile.Kind {
		case 0:
			peaks |= 1 << i
		case 1:
			hills |= 1 << i
		}
	}
	if !exposed {
		return nil, nil
	}
	slices.SortStableFunc(ordinary, s.compareLayerOrder)
	ordinary[0].mask = 15
	for _, v := range []layer{{s.hill, hills}, {s.peak, peaks}} {
		if v.mask != 0 {
			if v.id < 0 {
				return nil, errors.New("used graphical terrain has no native TerrainInfo")
			}
			ordinary = append(ordinary, v)
		}
	}
	return ordinary, nil
}

type diffuseUVGrid struct {
	u, v [3]float32
	swap bool
}

func sourceUVGrid(a Atlas, variant Variant) (diffuseUVGrid, error) {
	tile := a.Width / 4
	if a.Width < 4 || a.Height < 1 || variant.Slot < 1 || (variant.Slot-1)/4 >= a.Height/tile {
		return diffuseUVGrid{}, errors.New("terrain blend slot outside authored atlas")
	}
	x, y := (variant.Slot-1)%4, (variant.Slot-1)/4
	var grid diffuseUVGrid
	for i, t := range [...]float32{0, .5, 1} {

		grid.u[i] = (float32(x*tile) + .5 + t*float32(tile-1)) / float32(a.Width)
		grid.v[i] = (float32(y*tile) + .5 + t*float32(tile-1)) / float32(a.Height)
	}
	switch variant.Rotation {
	case 90:
		grid.swap = true
		grid.v[0], grid.v[2] = grid.v[2], grid.v[0]
	case 180:
		grid.u[0], grid.u[2] = grid.u[2], grid.u[0]
		grid.v[0], grid.v[2] = grid.v[2], grid.v[0]
	case 270:
		grid.swap = true
		grid.u[0], grid.u[2] = grid.u[2], grid.u[0]
	}
	return grid, nil
}

func (g *diffuseUVGrid) at(x, y int) (float32, float32) {
	if g.swap {
		x, y = y, x
	}
	return g.u[x], g.v[y]
}

func (s *Surface) PlanDiffuse(resolve func(path string) (Atlas, error)) (*Plan, error) {
	return s.planDiffuse(s.anchorBounds(), resolve, false)
}

func (s *Surface) DiffuseRegion(anchors image.Rectangle, resolve func(string) (Atlas, error)) (*Plan, error) {
	return s.planDiffuse(anchors.Intersect(s.anchorBounds()), resolve, true)
}

func (s *Surface) anchorBounds() image.Rectangle {
	size := s.fog.Size()
	return image.Rect(0, 0, size.X+1, size.Y+1)
}

func (s *Surface) PlotDiffusePatch(x, y int, resolve func(string) (Atlas, error)) (*Plan, error) {
	size := s.fog.Size()
	if x < 0 || y < 0 || x > size.X || y > size.Y {
		return nil, errors.New("terrain anchor outside map")
	}
	return s.WithCaptureFog().DiffuseRegion(image.Rect(x, y, x+1, y+1), resolve)
}

func (b *Batch) reserveQuads(count int) {
	b.Vertices = slices.Grow(b.Vertices, 4*count)
	b.Indices = slices.Grow(b.Indices, 6*count)
}

func (s *Surface) planDiffuse(anchors image.Rectangle, resolve func(string) (Atlas, error), ranked bool) (*Plan, error) {
	size := s.fog.Size()
	wx, wy := s.fog.Wrapping()
	result := &Plan{Width: size.X, Height: size.Y, MinX: float32(size.X), MinY: float32(size.Y)}
	if anchors.Empty() {
		return result, nil
	}
	var fog *image.NRGBA
	if !s.captureFog {
		var err error
		fog, err = s.readSettledFog()
		if err != nil {
			return nil, err
		}
	}
	type batchKey struct {
		path, grid, detail string
		alpha              bool
		order, rank        int
	}
	byKey := make(map[batchKey]int)
	bound := make(map[string]Atlas)

	var scratch [4 + 2]layer
	for y := anchors.Min.Y; y < anchors.Max.Y; y++ {
		for x := anchors.Min.X; x < anchors.Max.X; x++ {
			levels, err := s.layers(x, y, scratch[:])
			if err != nil {
				return nil, err
			}
			if len(levels) == 0 {
				continue
			}
			result.Patches++

			var slots [4]int
			quadrants := slots[:0]
			for q, p := range [4][2]int{{x - 1, y}, {x, y}, {x, y - 1}, {x - 1, y - 1}} {
				if p[0] >= 0 && p[1] >= 0 && p[0] < size.X && p[1] < size.Y {
					quadrants = append(quadrants, q)
				}
			}
			vx, vy := x, size.Y-y
			if wx && vx == size.X {
				vx = 0
			}
			if wy && vy == size.Y {
				vy = 0
			}
			rng := ((uint32(vx)*7297+uint32(vy)*2909)*0x343fd + 0x269ec3) >> 16 & 32767

			if ranked {
				slices.SortStableFunc(levels, s.compareLayerOrder)
			}
			for rank, l := range levels {
				if !ranked {
					rank = -1
				}
				m := s.materials[l.id]
				if m.Diffuse == "" {
					return nil, fmt.Errorf("terrain %s has no diffuse art for %s", m.Type, m.Tag)
				}
				candidates := m.Blend[l.mask-1]
				if len(candidates) == 0 {
					return nil, fmt.Errorf("terrain %s has no blend for mask %d", m.Type, l.mask)
				}
				selected := candidates[int(rng)%len(candidates)]
				a, ok := bound[m.Diffuse]
				if !ok {
					a, err = resolve(m.Diffuse)
					if err != nil {
						return nil, err
					}
					bound[m.Diffuse] = a
				}
				key := batchKey{m.Diffuse, m.Grid, m.Detail, m.Alpha, m.Order, rank}
				idx, ok := byKey[key]
				if !ok {
					idx = len(result.Batches)
					result.Batches = append(result.Batches, Batch{Texture: m.Diffuse, Grid: m.Grid, Detail: m.Detail, Alpha: m.Alpha, Order: m.Order, AnchorRank: rank})
					byKey[key] = idx
				}
				batch := &result.Batches[idx]
				batch.reserveQuads(len(quadrants))
				corners := [4][2]int{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
				var uv diffuseUVGrid
				for qi, q := range quadrants {
					if len(batch.Vertices) > math.MaxInt32-4 {
						return nil, errors.New("terrain geometry exceeds the native signed index domain")
					}
					if qi == 0 {
						uv, err = sourceUVGrid(a, selected)
						if err != nil {
							return nil, fmt.Errorf("%s: %w", m.Type, err)
						}
					}
					first := int32(len(batch.Vertices))
					origin := corners[q]
					for _, delta := range corners {
						ix, iy := origin[0]+delta[0], origin[1]+delta[1]
						sx, sy := float32(x)-.5+float32(ix)*.5, float32(size.Y-y)-.5+float32(iy)*.5
						au, av := uv.at(ix, iy)
						light := float32(1)
						if fog != nil {
							fx, fy := max(0, min(size.X*4-1, int(sx*4))), max(0, min(size.Y*4-1, int(sy*4)))
							light = float32(fog.NRGBAAt(fx, fy).R) / 255
						}
						batch.Vertices = append(batch.Vertices, Vertex{sx, sy, au, av, light})
						result.MinX = min(result.MinX, sx)
						result.MinY = min(result.MinY, sy)
						result.MaxX = max(result.MaxX, sx)
						result.MaxY = max(result.MaxY, sy)
					}
					batch.Indices = append(batch.Indices, first, first+1, first+2, first, first+2, first+3)
					result.Quads++
				}
			}
		}
	}
	slices.SortStableFunc(result.Batches, func(a, b Batch) int {
		if c := cmp.Compare(a.Order, b.Order); c != 0 {
			return c
		}
		return cmp.Compare(a.AnchorRank, b.AnchorRank)
	})
	return result, nil
}
