package terrain

import "slices"

type BridgeArt uint8

const (
	BridgeRoad BridgeArt = iota
	BridgeRail
	BridgeDock
)

func (a BridgeArt) Tag() string {
	return [...]string{"ROUTE_BRIDGE", "RAILROAD_BRIDGE", "ROUTE_DOCK"}[a]
}

type BridgeKey struct {
	At        ArtPoint
	Direction int
	Art       BridgeArt

	ArtKey string `json:",omitempty"`
}
type BridgeInstance struct {
	BridgeKey
	Serial          uint64
	Model           string
	Scale, PlotSize float32
	Point           [3]float32
}
type BridgeEndpoint struct {
	At       ArtPoint
	Mask     int
	Railroad bool
}

func BridgeEdge(south, display bool, own, other BridgeEndpoint) (BridgeKey, bool) {
	dir, a, b := 2, 4, 8
	if south {
		dir, a, b = 4, 2, 1
	}
	first, second := own.Mask&a != 0, other.Mask&b != 0
	if display && first && second {
		kind := BridgeRoad
		if own.Railroad || other.Railroad {
			kind = BridgeRail
		}
		return BridgeKey{At: own.At, Direction: dir, Art: kind}, true
	}
	if second && (!first || !south) {
		return BridgeKey{At: other.At, Direction: (dir + 4) % 8, Art: BridgeDock}, true
	}
	if first {
		return BridgeKey{At: own.At, Direction: dir, Art: BridgeDock}, true
	}
	return BridgeKey{}, false
}

type BridgeScene struct {
	Instances                     []BridgeInstance
	Rebuilds, EngineInvalidations uint64
}

func (s *Surface) WithBridges(v BridgeScene) *Surface {
	next := *s
	next.bridges = BridgeScene{Rebuilds: v.Rebuilds, EngineInvalidations: v.EngineInvalidations}
	for _, b := range v.Instances {

		if _, ok := s.fog.AtPlot(b.At.X, b.At.Y); ok {
			next.bridges.Instances = append(next.bridges.Instances, b)
		}
	}
	return &next
}
func (s *Surface) Bridges() BridgeScene {
	v := s.bridges
	v.Instances = slices.Clone(v.Instances)
	return v
}
