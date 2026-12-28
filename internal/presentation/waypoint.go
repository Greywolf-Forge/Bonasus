package presentation

import "bonasusx5/internal/gfc"

type Waypoint struct {
	X, Y, Turn                          int
	Start, Unnumbered, Hostile, Invalid bool
}
type InterfacePath struct {
	Beam, Marker string
	PlotSize     float32
	Nodes        []Waypoint
	FirstTurn    *Waypoint
	Atlas        *gfc.FFontAtlas         `json:"-"`
	Numbers      map[int][]gfc.FFontQuad `json:"-"`
}

func (p *InterfacePath) EndTurn(i int) int {
	if i <= 0 || i >= len(p.Nodes) || p.Nodes[i].Start || p.Nodes[i].Unnumbered {
		return 0
	}
	if i+1 < len(p.Nodes) && !p.Nodes[i+1].Start && p.Nodes[i+1].Turn == p.Nodes[i].Turn {
		return 0
	}
	return p.Nodes[i].Turn
}

func (p *InterfacePath) MarkerAt(i int) (turn int, show bool) {
	if i < 0 || i >= len(p.Nodes) {
		return 0, false
	}
	n := p.Nodes[i]

	if n.Start {
		return 0, n.Unnumbered && n.Turn == 0
	}
	turn = p.EndTurn(i)
	last := i+1 == len(p.Nodes) || p.Nodes[i+1].Start
	return turn, turn > 0 || (last && n.Unnumbered)
}
