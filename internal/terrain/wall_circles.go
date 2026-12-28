// SPDX-License-Identifier: MIT
package terrain

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (b *WallBatch) boundCircles() {
	if len(b.Vertices) == 0 {
		return
	}
	bound := sceneVertexBound(b.Vertices)
	b.Spatial = nap.SpatialBody{Bound: bound}
	for _, point := range b.Circles {
		b.Spatial.Circles = append(b.Spatial.Circles, lsystem.Circle{Center: point, Radius: 15, Kind: 1})
	}
}

func sceneVertexBound(vertices [][3]float32) lsystem.SceneBound {
	return lsystem.FitSceneVertexBound(vertices)
}
