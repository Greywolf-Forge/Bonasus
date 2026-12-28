package presentation

import (
	"errors"
	"image"
	"math"
	"slices"
	"sort"
)

type ColoredPlot struct {
	X, Y, Layer, Style int32
	RGBA               [4]float32
}
type BorderVertex struct {
	X, Y, Layer int32
	Mask        uint8
	RGBA        [4]float32
}
type LandscapeMarks struct {
	Revision uint64
	Plots    []ColoredPlot
	Borders  []BorderVertex
}

type PlotLayers struct {
	size         image.Point
	wrapX, wrapY bool
	marks        LandscapeMarks
	index        map[[3]int32]int
}

func NewPlotLayers(size image.Point, wrapX, wrapY bool) *PlotLayers {
	return &PlotLayers{size: size, wrapX: wrapX, wrapY: wrapY, index: make(map[[3]int32]int)}
}
func (l *PlotLayers) Snapshot() LandscapeMarks {
	return LandscapeMarks{l.marks.Revision, slices.Clone(l.marks.Plots), slices.Clone(l.marks.Borders)}
}

func (l *PlotLayers) SnapshotSince(revision uint64) (LandscapeMarks, bool) {
	if l.marks.Revision == revision {
		return LandscapeMarks{}, false
	}
	return l.Snapshot(), true
}

func (l *PlotLayers) Add(p ColoredPlot) {
	i := sort.Search(len(l.marks.Plots), func(i int) bool { return l.marks.Plots[i].Layer > p.Layer })
	l.marks.Plots = slices.Insert(l.marks.Plots, i, p)
	l.marks.Revision++
}
func (l *PlotLayers) ClearPlots(layer int32) bool {
	prior := len(l.marks.Plots)
	l.marks.Plots = slices.DeleteFunc(l.marks.Plots, func(p ColoredPlot) bool { return layer == -1 || p.Layer == layer })
	if len(l.marks.Plots) != prior {
		l.marks.Revision++
		return true
	}
	return false
}
func (l *PlotLayers) ClearBorders(layer int32) bool {
	prior := len(l.marks.Borders)
	l.marks.Revision++
	l.marks.Borders = slices.DeleteFunc(l.marks.Borders, func(p BorderVertex) bool { return p.Layer == layer })
	if len(l.marks.Borders) == prior {
		return false
	}
	clear(l.index)
	for i, v := range l.marks.Borders {
		l.index[[3]int32{v.X, v.Y, v.Layer}] = i
	}
	return true
}
func (l *PlotLayers) Fill(x, y, layer int32, rgba [4]float32) error {
	if x == math.MaxInt32 || y == math.MaxInt32 || l.size.X <= 0 || l.size.Y <= 0 {
		return errors.New("invalid area-border vertex geometry")
	}
	wrap := func(v, n int32) int32 {
		if v < 0 {
			return v + n
		}
		return v % n
	}

	for _, d := range [...]struct {
		dx, dy int32
		mask   uint8
	}{{0, 1, 8}, {1, 1, 32}, {1, 0, 128}, {0, 0, 2}} {
		vx, vy := x+d.dx, y+d.dy
		if l.wrapX {
			vx = wrap(vx, int32(l.size.X))
		}
		if l.wrapY {
			vy = wrap(vy, int32(l.size.Y))
		}
		key := [3]int32{vx, vy, layer}
		if i, ok := l.index[key]; ok {
			l.marks.Borders[i].Mask |= d.mask
			continue
		}
		l.index[key] = len(l.marks.Borders)
		l.marks.Borders = append(l.marks.Borders, BorderVertex{vx, vy, layer, d.mask, rgba})
	}
	l.marks.Revision++
	return nil
}
