//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func (l *Land) projectStrategyLines(src *presentation.PlotIndicators, v presentation.MapProjection) error {
	a := &l.units.strategy
	if src == nil || len(src.Lines) == 0 {
		return a.release(l.window)
	}
	if v.Landscape == nil {
		return errors.New("strategy lines require the applied landscape")
	}
	t, err := l.window.readTexture("Art/Shared/SolidLine_Vertical.dds", true)
	if err != nil {
		return err
	}
	if a.node == nil {
		s := scene{w: l.window}
		a.node = s.add(l.units.container, "Node2D")
		s.set(a.node, "set_texture_filter", 2)
		if s.err != nil {
			return s.err
		}
	}
	if err = a.releaseDraws(); err != nil {
		return err
	}
	var vertices []terrain.Vertex
	var colors [][4]float32
	var indices []int32
	for _, line := range src.Lines {
		color := line.Color
		color[3] = 1
		for span := range line.Ribbon(v) {
			i := int32(len(vertices))
			for _, p := range span {
				vertices = append(vertices, terrain.Vertex{X: p.X, Y: p.Y, U: p.U, V: p.V, Light: 1})
				colors = append(colors, color)
			}
			indices = append(indices, i, i+1, i+2, i+2, i+1, i+3)
		}
	}
	if len(indices) == 0 {
		return nil
	}
	return l.window.canvasBatch(a, t, vertices, colors, indices, -1, false)
}
