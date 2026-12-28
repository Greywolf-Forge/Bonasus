// SPDX-License-Identifier: MIT

package terrain

import (
	"errors"
	"image"
	"math"
	"slices"

	"bonasusx5/internal/fxcontract"
)

type WaterMaterial struct {
	Base, Coast        string
	Scale, U, V, Alpha float32
	Technique          fxcontract.WaterDeclaration
	Quality            fxcontract.WaterQuality

	Plan       fxcontract.WaterPlan
	Appearance WaterAppearance
}

func (s *Surface) WaterTechnique(device fxcontract.WaterCapabilities) (fxcontract.WaterPlan, error) {
	m, ok := s.WaterSource()
	if !ok {
		return fxcontract.WaterPlan{}, errors.New("no water surface for material selection")
	}
	ctx := fxcontract.WaterContext{Quality: m.Quality}
	if m.Technique.Capability == fxcontract.WaterColonization {
		if s.fog == nil {
			return fxcontract.WaterPlan{}, errors.New("water technique needs the active map topology")
		}
		ctx.WrapX, ctx.WrapY = s.fog.Wrapping()
	}
	return fxcontract.PlanWater(m.Technique, ctx, device)
}

func (s *Surface) WithWater(material WaterMaterial) (*Surface, error) {
	if material.Base == "" || material.Coast == "" || !finite(material.Scale) || material.Scale <= 0 || !finite(material.U) || !finite(material.V) || !finite(material.Alpha) || material.Alpha < 0 || material.Alpha > 1 {
		return nil, errors.New("invalid SDK water parameters")
	}
	v := *s
	v.water = &material
	return &v, nil
}
func (s *Surface) WaterSource() (WaterMaterial, bool) {
	if s.water == nil || s.relief == nil {
		return WaterMaterial{}, false
	}
	return *s.water, true
}

type WaterGeometry struct {
	Vertices                     []Vertex
	Indices                      []int32
	Quads, SuppressedWavePatches int
}

type SpatialWaterGeometry struct {
	Points                       [][3]float32
	UV                           [][2]float32
	Mouth                        [][2]float32
	Indices                      []int32
	Quads, SuppressedWavePatches int
}

type WaterDepth struct {
	Width, Height, Step         int
	PlotSize, ZScale, Elevation float32
	Pixels                      []byte
}

func (h *Relief) WaterElevation() float32 { return h.water }

func (h *Relief) WaterDepth() WaterDepth {
	return WaterDepth{h.stride, h.rows, h.step, h.size, h.zScale, h.water, slices.Clone(h.pixels)}
}

func (s *Surface) WaterFog() (*image.NRGBA, error) {
	return s.FogTexture()
}

type waterPoint struct{ x, y, u, v float32 }

func waterUV(cell, rot int, w, h int) [4]waterPoint {
	hu, hv := float32(.5/float64(w)), float32(.5/float64(h))
	x, y := float32(cell%4)*.25, float32(cell/4)*.125
	w0, w1, h0, h1 := x+hu, x+.25-hu, y+hv, y+.125-hv
	src := [4][2]float32{{w0, h0}, {w1, h0}, {w0, h1}, {w1, h1}}
	order := [4][4]int{{0, 1, 2, 3}, {2, 0, 3, 1}, {3, 2, 1, 0}, {1, 3, 0, 2}}
	var out [4]waterPoint
	for i, j := range order[rot] {
		out[i].u, out[i].v = src[j][0], src[j][1]
	}
	return out
}
func (s *Surface) waterCorner(x, y int) (water, lake bool) {
	n := s.fog.Size()
	wx, wy := s.fog.Wrapping()
	if (!wx && (x < 0 || x >= n.X)) || (!wy && (y < 0 || y >= n.Y)) {
		return true, true
	}
	tile := s.tiles[adjacent(y, n.Y, wy)*n.X+adjacent(x, n.X, wx)]
	return tile.Water, tile.Lake
}
func (s *Surface) PlanWater(atlas Atlas) (WaterGeometry, error) {
	return s.WaterRegion(s.anchorBounds(), atlas)
}

func (s *Surface) WaterRegion(anchors image.Rectangle, atlas Atlas) (WaterGeometry, error) {
	return s.waterRegion(anchors, atlas, nil)
}

func (s *Surface) SpatialWaterRegion(anchors image.Rectangle, atlas Atlas) (SpatialWaterGeometry, error) {
	var mesh SpatialWaterGeometry
	g, err := s.waterRegion(anchors, atlas, &mesh)
	mesh.Indices = g.Indices
	mesh.Quads, mesh.SuppressedWavePatches = g.Quads, g.SuppressedWavePatches
	return mesh, err
}

func (s *Surface) waterRegion(anchors image.Rectangle, atlas Atlas, mesh *SpatialWaterGeometry) (WaterGeometry, error) {
	area := anchors.Intersect(s.anchorBounds())
	if area.Empty() {
		return WaterGeometry{}, nil
	}
	h := s.fog.Size().Y
	return s.waterArea(atlas, image.Rect(area.Min.X, h+1-area.Max.Y, area.Max.X, h+1-area.Min.Y), mesh)
}

func (s *Surface) PlotWaterPatch(x, y int, atlas Atlas) (WaterGeometry, error) {
	n := s.fog.Size()
	if x < 0 || x > n.X || y < 0 || y > n.Y {
		return WaterGeometry{}, errors.New("water anchor outside map")
	}
	return s.WithCaptureFog().WaterRegion(image.Rect(x, y, x+1, y+1), atlas)
}

func (s *Surface) waterArea(atlas Atlas, area image.Rectangle, mesh *SpatialWaterGeometry) (WaterGeometry, error) {
	var out WaterGeometry
	var plane float32
	if _, ok := s.WaterSource(); !ok {
		return out, nil
	}
	if atlas.Width < 1 || atlas.Height < 1 {
		return out, errors.New("coast texture has zero extent")
	}
	n := s.fog.Size()
	wx, wy := s.fog.Wrapping()
	for north := area.Min.Y; north < area.Max.Y; north++ {
		south := n.Y - north
		for x := area.Min.X; x < area.Max.X; x++ {
			mask, suppress := 0, 0
			seen := false
			for i, cp := range [4][2]int{{x - 1, south}, {x, south}, {x, south - 1}, {x - 1, south - 1}} {
				wet, lake := s.waterCorner(cp[0], cp[1])
				if wet {
					mask |= 1 << i
				}
				if lake {
					suppress |= 1 << i
				}
				fx, fy := cp[0], cp[1]
				if wx {
					fx = adjacent(fx, n.X, true)
				}
				if wy {
					fy = adjacent(fy, n.Y, true)
				}
				seen = seen || s.includesPlot(fx, fy)
			}
			if mask == 0 || !seen {
				continue
			}
			topology := coastShape[15^mask]
			cell := 31
			if topology.family >= coast1 && topology.family <= coast7 {
				family := topology.family - coast1
				count := s.relief.coastCounts[family]
				if count < 1 {
					return out, errors.New("water requires its elevation coast variants")
				}
				col, row := x, north
				if wx && col == n.X {
					col = 0
				}
				if wy && row == n.Y {
					row = 0
				}

				cell = family*8 + artVariant(col, row, count)
			}
			quad := waterUV(cell, topology.quarterTurn, atlas.Width, atlas.Height)
			for i := range quad {
				quad[i].x = float32(x) - .5 + float32(i&1)
				quad[i].y = float32(north) - .5 + float32(i>>1)
			}
			clipWater(&quad, float32(n.X), float32(n.Y))

			if out.Quads > (math.MaxInt32-4)/4 {
				return out, errors.New("water exceeds signed canvas index domain")
			}
			start := int32(out.Quads * 4)
			if mesh == nil {
				for _, v := range quad {
					out.Vertices = append(out.Vertices, Vertex{v.x, v.y, v.u, v.v, 1})
				}
			} else {
				if out.Quads == 0 {
					plane = s.relief.WaterElevation() / s.relief.PlotSize()
					if !finite(plane) {
						return out, errors.New("nonfinite spatial water plane")
					}

					if area.Dx() <= math.MaxInt32/6/area.Dy() {
						n := area.Dx() * area.Dy()
						mesh.Points = make([][3]float32, 0, 4*n)
						mesh.UV = make([][2]float32, 0, 4*n)
						out.Indices = make([]int32, 0, 6*n)
					}
				}

				mouth := false
				if mask != 15 && len(s.riverDeltas) > 0 {
					col, row := x-1, south
					if wx && col < 0 {
						col += n.X
					}
					if wy && row == n.Y {
						row = 0
					}
					mouth = s.riverDeltas[ArtPoint{X: col, Y: row}]
					if mouth && mesh.Mouth == nil {
						mesh.Mouth = make([][2]float32, len(mesh.Points), cap(mesh.Points))
					}
				}
				for _, v := range quad {
					if mesh.Mouth != nil {
						var local [2]float32
						if mouth {
							local = [2]float32{v.x - float32(x) + .5, v.y - float32(north) + .5}
						}
						mesh.Mouth = append(mesh.Mouth, local)
					}
					mesh.Points = append(mesh.Points, [3]float32{v.x, plane, v.y})
					mesh.UV = append(mesh.UV, [2]float32{v.u, v.v})
				}
			}
			out.Indices = append(out.Indices, start, start+2, start+1, start+1, start+2, start+3)
			out.Quads++
			if suppress != 0 {
				out.SuppressedWavePatches++
			}
		}
	}
	return out, nil
}

func clipWater(q *[4]waterPoint, width, height float32) {
	for _, pair := range [8][2]int{{1, 0}, {0, 1}, {3, 1}, {1, 3}, {2, 3}, {3, 2}, {0, 2}, {2, 0}} {
		a, b := &q[pair[0]], &q[pair[1]]
		if a.x > width && b.x < width {
			a.u = b.u + (a.u-b.u)*((width-b.x)/(a.x-b.x))
			a.x = width
		}
		if a.x < 0 && b.x > 0 {
			a.u += (b.u - a.u) * (-a.x / (b.x - a.x))
			a.x = 0
		}
		if a.y < 0 && b.y > 0 {
			a.v = b.v + (a.v-b.v)*(a.y/(a.y-b.y))
			a.y = 0
		}
		if a.y > height && b.y < height {
			a.v += (b.v - a.v) * ((height - a.y) / (b.y - a.y))
			a.y = height
		}
	}
}
