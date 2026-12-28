// SPDX-License-Identifier: MIT

// copyright (c) 2026 ZaZpany.
package terrain

import (
	"bonasusx5/internal/presentation"
	"cmp"
	"errors"
	"fmt"
	"slices"
)

type PlotMarks struct {
	Plots, Borders string
	underFeatures  bool
	view           presentation.LandscapeMarks
}

func NewPlotMarks(view presentation.LandscapeMarks, plots, borders string, underFeatures bool) *PlotMarks {
	return &PlotMarks{Plots: plots, Borders: borders, view: view, underFeatures: underFeatures}
}
func (s *Surface) WithPlotMarks(marks *PlotMarks) *Surface {
	if s.captureBase || s.marks == marks {
		return s
	}
	v := *s
	v.marks = marks
	return &v
}
func (s *Surface) MarkFiles() (string, string) {
	if s.marks == nil {
		return "", ""
	}
	return s.marks.Plots, s.marks.Borders
}

func (s *Surface) AreaUnderFeatures() bool { return s.marks != nil && s.marks.underFeatures }

type MarkQuad struct {
	Vertices [4]Vertex
	Z        [4]float32
	RGBA     [4]float32
}

func atlasCorners(col, row, cols, rows int, atlas Atlas) [4][2]float32 {
	hU, hV := float32(.5)/float32(atlas.Width), float32(.5)/float32(atlas.Height)
	u0, v0 := float32(col)/float32(cols)+hU, float32(row)/float32(rows)+hV
	u1, v1 := float32(col+1)/float32(cols)-hU, float32(row+1)/float32(rows)-hV
	return [4][2]float32{{u0, v1}, {u1, v1}, {u1, v0}, {u0, v0}}
}

var borderCells = [16][2]int{{3, 3}, {0, 2}, {1, 2}, {0, 0}, {3, 0}, {0, 3}, {3, 1}, {1, 1}, {2, 0}, {2, 1}, {1, 3}, {0, 1}, {1, 0}, {2, 2}, {3, 2}, {2, 3}}

func (s *Surface) PlanMarks(area bool, atlas Atlas) ([]MarkQuad, error) {
	if s.marks == nil {
		return nil, nil
	}
	if atlas.Width <= 0 || atlas.Height <= 0 {
		return nil, errors.New("plot mark atlas has invalid dimensions")
	}
	if s.relief == nil {
		return nil, fmt.Errorf("plot marks require the active terrain height: %s", s.heightUnavailable)
	}
	sz := s.fog.Size()
	wx, wy := s.fog.Wrapping()
	quad := func(x, y float32, uv [4][2]float32, rgba [4]float32) (MarkQuad, error) {
		result := MarkQuad{RGBA: rgba}
		for i, d := range [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
			gx, gy := x+d[0], y+d[1]
			result.Vertices[i] = Vertex{X: gx, Y: float32(sz.Y) - gy, U: uv[i][0], V: uv[i][1]}

			if area {
				if wx {
					if gx < 0 {
						gx += float32(sz.X)
					} else if gx > float32(sz.X) {
						gx -= float32(sz.X)
					}
				}
				if wy {
					if gy < 0 {
						gy += float32(sz.Y)
					} else if gy > float32(sz.Y) {
						gy -= float32(sz.Y)
					}
				}
			}
			h := s.relief
			world := [3]float32{(gx - float32(sz.X)*.5) * h.size, (gy - float32(sz.Y)*.5) * h.size, 0}
			z, e := h.HeightAt(world, true)
			if e != nil {
				return MarkQuad{}, e
			}
			if area {
				z = min(z, h.water+20)
			}
			result.Z[i] = z
		}
		return result, nil
	}
	var out []MarkQuad
	if area {
		records := slices.Clone(s.marks.view.Borders)

		slices.SortStableFunc(records, func(a, b presentation.BorderVertex) int { return cmp.Compare(a.Layer, b.Layer) })
		out = make([]MarkQuad, 0, len(records))
		for _, r := range records {
			var cell int
			for i, b := range [...]byte{0x80, 2, 8, 0x20} {
				if r.Mask&b != 0 {
					cell |= 1 << i
				}
			}
			a := borderCells[cell]
			q, e := quad(float32(r.X)-.5, float32(r.Y)-.5, atlasCorners(a[0], a[1], 4, 4, atlas), r.RGBA)
			if e != nil {
				return nil, e
			}
			out = append(out, q)
		}
		return out, nil
	}
	records := s.marks.view.Plots
	last := make(map[[3]int32]int, len(records))
	for i, r := range records {
		last[[3]int32{r.X, r.Y, r.Layer}] = i
	}
	out = make([]MarkQuad, 0, len(last))
	for i, r := range records {
		if last[[3]int32{r.X, r.Y, r.Layer}] != i {
			continue
		}
		if r.X < 0 || r.Y < 0 || int(r.X) >= sz.X || int(r.Y) >= sz.Y {
			return nil, fmt.Errorf("plot mark outside map at %d,%d", r.X, r.Y)
		}
		var uv [4][2]float32

		if r.Style != -1 {
			uv = atlasCorners(int(r.Style)%8, int(r.Style)/8, 8, 4, atlas)
		}
		q, e := quad(float32(r.X), float32(r.Y), uv, r.RGBA)
		if e != nil {
			return nil, e
		}
		out = append(out, q)
	}
	return out, nil
}
