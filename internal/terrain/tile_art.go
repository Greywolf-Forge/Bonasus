package terrain

import (
	"cmp"
	"slices"
)

const (
	TreeTile = iota
	HalfTile
	PlotTile
	WaveTile
)

type ArtCell struct {
	X, Y, Feature, Variety, Family int
	Water, Lake                    bool
}
type ArtPoint struct{ X, Y int }
type ArtModel struct {
	Animated, RiverArt bool
	Path               string
	Rotation           int
}
type TileInstance struct {
	ForceTreeOffsets               bool
	PlotPoint                      [3]float32
	At                             ArtPoint
	Family, Feature, Variety, Mask int
	Model                          ArtModel
	Phase                          float32
}
type ArtNeighborhood struct {
	Width, Height int
	WrapX, WrapY  bool
	Cells         map[ArtPoint]ArtCell
}

func sdkCoord(x, n int, wrap bool) int {
	if wrap && x < 0 {
		return n + x%n
	}
	if wrap && x >= n {
		return x % n
	}
	return x
}
func (n ArtNeighborhood) cell(x, y int) (ArtCell, bool) {
	c, ok := n.Cells[ArtPoint{sdkCoord(x, n.Width, n.WrapX), sdkCoord(y, n.Height, n.WrapY)}]
	return c, ok
}

type TileChange struct {
	At        ArtPoint
	Plot      bool
	Instances []TileInstance
}

func TileChanges(n ArtNeighborhood, x, y int) []TileChange {
	row := n.Height - 1 - y
	changes := make([]TileChange, 0, 9)
	for _, v := range []ArtPoint{{x, row}, {x + 1, row}, {x + 1, row + 1}, {x, row + 1}} {
		if n.WrapX && v.X == 0 {
			v.X = n.Width
		}
		if n.WrapY && v.Y == 0 {
			v.Y = n.Height
		}
		changes = append(changes, n.corner(v))
	}
	for _, v := range []ArtPoint{{x, y}, {x + 1, y}, {x - 1, y}, {x, y + 1}, {x, y - 1}} {
		c, ok := n.cell(v.X, v.Y)
		if !ok {
			continue
		}
		v = ArtPoint{c.X, c.Y}
		q := TileChange{At: v, Plot: true}
		if c.Feature >= 0 && c.Family == PlotTile {
			mask := 0
			for i, p := range []ArtPoint{{c.X, c.Y + 1}, {c.X, c.Y - 1}, {c.X + 1, c.Y}, {c.X - 1, c.Y}} {
				a, found := n.cell(p.X, p.Y)
				if !found || (a.Feature >= 0 && a.Family == PlotTile) {
					mask |= [4]int{1, 16, 4, 64}[i]
				}
			}
			q.Instances = []TileInstance{{At: v, Family: PlotTile, Feature: c.Feature, Variety: c.Variety, Mask: mask}}
		}
		changes = append(changes, q)
	}
	return changes
}

func cornerPlots(v ArtPoint, height int) [4]ArtPoint {
	y := height - v.Y
	return [4]ArtPoint{{v.X - 1, y}, {v.X, y}, {v.X, y - 1}, {v.X - 1, y - 1}}
}

func cornerBit(i int) int { return [4]int{128, 2, 8, 32}[i] }

func (n ArtNeighborhood) corner(v ArtPoint) TileChange {
	type identity struct{ feature, variety, family int }
	masks := map[identity]int{}
	absent, land := 0, 0
	suppressed := false
	for i, p := range cornerPlots(v, n.Height) {
		c, ok := n.cell(p.X, p.Y)
		if !ok {
			absent |= 1 << i
			suppressed = true
			continue
		}
		if !c.Water {
			land |= 1 << i
		}
		suppressed = suppressed || c.Lake
		if c.Feature >= 0 && (c.Family == HalfTile || c.Family == TreeTile) {
			masks[identity{c.Feature, c.Variety, c.Family}] |= cornerBit(i)
		}
	}
	q := TileChange{At: v}
	if land != 0 && land != 15 && !suppressed {
		q.Instances = append(q.Instances, TileInstance{At: v, Family: WaveTile, Feature: -1, Variety: -1, Mask: land})
	}
	var entries []TileInstance
	for k, base := range masks {
		mask := base
		if k.family == HalfTile {
			if base&0x88 != 0 {
				if absent&2 != 0 {
					mask |= 2
				}
				if absent&8 != 0 {
					mask |= 32
				}
			}
			if base&0x22 != 0 {
				if absent&1 != 0 {
					mask |= 128
				}
				if absent&4 != 0 {
					mask |= 8
				}
			}
		}
		entries = append(entries, TileInstance{At: v, Family: k.family, Feature: k.feature, Variety: k.variety, Mask: mask})
	}
	slices.SortFunc(entries, func(a, b TileInstance) int {
		if f := cmp.Compare(a.Feature, b.Feature); f != 0 {
			return f
		}
		return cmp.Compare(a.Variety, b.Variety)
	})
	q.Instances = append(q.Instances, entries...)
	return q
}

func ArtDraws(x, y int) (uint32, uint32) {
	state := uint32(x)*7297 + uint32(y)*2909
	draw := func() uint32 { state = state*214013 + 2531011; return (state >> 16) & 32767 }
	return draw(), draw()
}
func WaveShape(land int) (int, int) {
	s := coastShape[land]
	switch s.family {
	case coast1:
		return 1, s.quarterTurn
	case coast3:
		return 3, s.quarterTurn
	case coast5:
		return 5, s.quarterTurn
	case coast7:
		return 7, s.quarterTurn
	}
	return 0, 0
}
