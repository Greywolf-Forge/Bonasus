//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"image"
	"math"

	"bonasusx5/internal/terrain"
)

type cloudEdge struct {
	origin image.Point
	shift  vec3
}

func (h *cloudHistory) edges(areas []groundImageArea, now float32) []cloudEdge {
	if !h.hidden && len(h.until) == 0 {
		return nil
	}
	v := h.visibility
	size := v.Size()
	wx, wy := v.Wrapping()
	var edges []cloudEdge
	for _, area := range areas {
		anchors := image.Rectangle{Min: area.keys.Min.Mul(groundRegionSide), Max: area.keys.Max.Mul(groundRegionSide)}
		anchors = anchors.Intersect(image.Rectangle{Max: size.Add(image.Pt(1, 1))})
		for ay := anchors.Min.Y; ay < anchors.Max.Y; ay++ {
			y := size.Y - ay
			for x := anchors.Min.X; x < anchors.Max.X; x++ {
				var disclosed [4]cloudEdge
				n := 0
				covered := false
				for dy := -1; dy <= 0; dy++ {
					for dx := -1; dx <= 0; dx++ {
						px, py := x+dx, y+dy
						inside := image.Pt(px, py).In(image.Rectangle{Max: size})
						if !inside {
							if wx {
								px = (px + size.X) % size.X
							}
							if wy {
								py = (py + size.Y) % size.Y
							}
						}
						state, ok := v.AtPlot(px, size.Y-1-py)
						if !ok {
							continue
						}
						if state == 0 || h.until[py*size.X+px] > now {
							covered = true
						}
						if inside && state != 0 {
							disclosed[n] = cloudEdge{image.Pt(2*x+dx, 2*y+dy), area.shift}
							n++
						}
					}
				}
				if covered {
					edges = append(edges, disclosed[:n]...)
				}
			}
		}
	}
	return edges
}

func (l *Land) cloudGeometry(edges []cloudEdge) (plotGeometry, error) {
	g := cloudQuads()
	if len(edges) == 0 {
		return g, nil
	}
	if l.report.HeightSource == nil || len(edges) > (math.MaxInt32-len(g.indices))/(8*8*6) {
		return plotGeometry{}, errors.New("invalid cloud terrain geometry")
	}
	step := l.report.HeightSource.SampleStep
	b := terrain.Batch{Vertices: make([]terrain.Vertex, 0, 4*len(edges))}
	for _, edge := range edges {
		x, y := float32(edge.origin.X)*.5, float32(edge.origin.Y)*.5
		b.Vertices = append(b.Vertices, terrain.Vertex{X: x, Y: y, U: -1}, terrain.Vertex{X: x + .5, Y: y, U: -1},
			terrain.Vertex{X: x + .5, Y: y + .5, U: -1}, terrain.Vertex{X: x, Y: y + .5, U: -1})
	}
	surface, err := l.plotGeometry(b, step)
	if err != nil {
		return plotGeometry{}, err
	}
	side := 8/step + 1
	for i, edge := range edges {
		start := i * side * side
		for j := start; j < start+side*side; j++ {
			surface.point[j][0] += edge.shift.X
			surface.point[j][2] += edge.shift.Z
		}
	}
	offset := int32(len(g.point))
	g.point = append(g.point, surface.point...)
	g.uv = append(g.uv, surface.uv...)
	for i := range surface.indices {
		surface.indices[i] += offset
	}
	g.indices = append(g.indices, surface.indices...)
	return g, nil
}
