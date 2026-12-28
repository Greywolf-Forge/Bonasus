package terrain

import (
	"iter"
	"math"
	"slices"

	"bonasusx5/internal/lsystem"
)

func (s *Surface) knownTilePlot(x, y int) bool {
	wx, wy := s.fog.Wrapping()
	size := s.fog.Size()
	if wx && (x < 0 || x >= size.X) {
		x = (x%size.X + size.X) % size.X
	}
	if wy && (y < 0 || y >= size.Y) {
		y = (y%size.Y + size.Y) % size.Y
	}
	return s.includesPlot(x, y)
}

func (s *Surface) TreeRootKnown(at ArtPoint, dx, dy float32) bool {
	size := float64(s.relief.size)
	x := at.X + int(math.Floor(float64(dx)/size))
	y := s.fog.Size().Y - at.Y + int(math.Floor(float64(dy)/size))
	return s.knownTilePlot(x, y)
}

func (s *Surface) WithTileArt(all []TileInstance) *Surface {
	next := *s
	next.tileArt = nil
	size := s.fog.Size()
	for _, a := range all {
		if s.captureBase && a.Family == WaveTile {
			continue
		}
		if a.Family == PlotTile {
			if s.knownTilePlot(a.At.X, a.At.Y) {
				next.tileArt = append(next.tileArt, a)
			}
			continue
		}

		for i, p := range cornerPlots(a.At, size.Y) {
			if a.Family == TreeTile && a.Mask != 0 && a.Mask&cornerBit(i) == 0 {
				continue
			}
			if s.knownTilePlot(p.X, p.Y) {
				next.tileArt = append(next.tileArt, a)
				break
			}
		}
	}
	return &next
}

func (s *Surface) TileEntries() iter.Seq[TileInstance] { return slices.Values(s.tileArt) }
func (s *Surface) TileCount() int                      { return len(s.tileArt) }

func (s *Surface) TileArt() []TileInstance { return slices.Clone(s.tileArt) }
func (h *Relief) VertexOrigin(v ArtPoint) ([3]float32, float32) {
	return [3]float32{(float32(v.X) - float32(h.width)/2) * h.size, (float32(h.height)/2 - float32(v.Y)) * h.size, h.water}, h.size
}

func (h *Relief) TreeHeight(origin [3]float32, offset [2]float32, slot int, region *lsystem.Region) (height float32, cut bool, err error) {
	p := origin
	p[0] += offset[0]
	p[1] += offset[1]
	z, err := h.HeightAt(p, false)
	if err != nil {
		return 0, false, err
	}
	if z <= h.water {
		return h.water - 200, false, nil
	}
	height = float32(float64(z) - float64(origin[2]) + float64(slot)*float64(float32(.02)) + 2)
	if !region.Allows([2]float32{p[0], p[1]}) {
		return h.water - 200, true, nil
	}
	return height, false, nil
}
