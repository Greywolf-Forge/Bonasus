package terrain

import (
	"bonasusx5/internal/nap"
	"errors"
	"math"
	"slices"
)

type RiverPose struct {
	Root      [3]float32
	Positions [][]nap.NIFVec3
}
type RiverInstance struct {
	Choice       RiverChoice
	Serial       uint64
	At           ArtPoint
	Root         [3]float32
	Bias         float32
	FloodCell    int
	FloodTexture string
}

func RiverFloodCell(mask, quarter int) int {
	var rotated int
	for j := 0; j < 4; j++ {
		rotated |= ((mask >> j) & 1) << ((j + quarter) & 3)
	}
	return [16]int{13, 1, 0, 4, 2, 14, 6, 11, 3, 7, 15, 10, 5, 9, 8, 12}[rotated]
}

func (h *Relief) PlaceRiver(body *nap.RiverBody, quarter int, xy [2]float32, bias float32) (*RiverPose, error) {
	if body == nil || quarter < 0 || quarter > 3 || !finite(bias) || h.recipe == nil {
		return nil, errors.New("invalid live river geometry")
	}
	root := [3]float32{xy[0], xy[1], 0}
	z, e := h.HeightAt(root, true)
	if e != nil {
		return nil, e
	}
	root[2] = z
	pose := &RiverPose{Root: root, Positions: make([][]nap.NIFVec3, len(body.Parts))}
	angle := float64(float32(float64(quarter) * math.Pi / 2))
	rawSin, rawCos := math.Sincos(angle)
	sn, cs := float64(float32(rawSin)), float64(float32(rawCos))
	nx, ny := float32(h.width)*h.size/2, float32(h.height)*h.size/2
	clamp := func(v, half float32, wrap bool) (float32, float32) {
		if v >= -half && v <= half {
			return v, v
		}
		if wrap {
			w := float64(half) * 2
			whole, fraction := math.Modf(float64(v) / w)
			if fraction > .5 {
				whole++
			}
			if fraction < -.5 {
				whole--
			}
			return v, float32(float64(v) - whole*w)
		}
		v = min(half, max(-half, v))
		return v, v
	}
	for k, part := range body.Parts {
		vertices := make([]nap.NIFVec3, len(part.Positions))
		for i, v := range part.Positions {
			x, y, offset := float64(v.X)-float64(body.Root.X), float64(v.Y)-float64(body.Root.Y), v.Z-body.Root.Z
			q := [3]float32{float32(float64(root[0]) + cs*x + sn*y), float32(float64(root[1]) - sn*x + cs*y), root[2] + offset}
			red := false
			if colors := part.Data.VertexColors; len(colors) > 0 {
				c := colors[i]
				red = c.X == 1 && c.Y == 0 && c.Z == 0
			}
			if (part.Contour || part.UseSourceZ) && !red {
				var ax, ay float32
				q[0], ax = clamp(q[0], nx, h.recipe.wrapX)
				q[1], ay = clamp(q[1], ny, h.recipe.wrapY)
				surface, err := h.HeightAt([3]float32{ax, ay, q[2]}, true)
				if err != nil {
					return nil, err
				}
				q[2] = float32(float64(surface) + float64(bias) + float64(offset))
			}
			vertices[i] = nap.NIFVec3{X: q[0], Y: q[1], Z: q[2]}
		}
		pose.Positions[k] = vertices
	}
	return pose, nil
}

func (h *Relief) PlotSize() float32 { return h.size }

type RiverArt struct{ Base, Normal, Flood, Mask string }

func (s *Surface) WithRivers(rows []RiverInstance, art RiverArt) *Surface {
	v := *s
	v.riverArt = art
	v.rivers = nil
	v.riverDeltas = nil
	for _, r := range rows {
		if s.RiverExposed(r.At) {
			v.rivers = append(v.rivers, r)

			if r.Choice.RequestedKey>>6 != 0 {
				if v.riverDeltas == nil {
					v.riverDeltas = make(map[ArtPoint]bool)
				}
				v.riverDeltas[r.At] = true
			}
		}
	}
	return &v
}
func (s *Surface) Rivers() ([]RiverInstance, RiverArt) { return slices.Clone(s.rivers), s.riverArt }

func (s *Surface) RiverExposed(at ArtPoint) bool {
	size := s.fog.Size()
	wx, wy := s.fog.Wrapping()
	for _, ofs := range [4]ArtPoint{{0, 0}, {1, 0}, {1, -1}, {0, -1}} {
		x, y := at.X+ofs.X, at.Y+ofs.Y
		if wx {
			x = (x + size.X) % size.X
		}
		if wy {
			y = (y + size.Y) % size.Y
		}
		if s.includesPlot(x, y) {
			return true
		}
	}
	return false
}
