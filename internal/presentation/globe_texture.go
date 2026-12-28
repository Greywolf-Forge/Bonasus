package presentation

import (
	"image"
	"slices"
)

type GlobeTextureChanges struct {
	Changes uint64
	Full    bool
	Plots   []image.Point `json:",omitempty"`
}

func (g *GlobeTextureChanges) Mark(plot image.Point) {
	g.Changes++
	if g.Full {
		return
	}

	if g.Changes >= 10 {
		g.Full = true
		g.Plots = nil
		return
	}
	g.Plots = append(g.Plots, plot)
}

func (g GlobeTextureChanges) Snapshot() GlobeTextureChanges {
	g.Plots = slices.Clone(g.Plots)
	return g
}
