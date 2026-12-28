// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

func (g *ffontGenerated) maxCoordinate() (float32, error) {
	if g == nil {
		return 0, errors.New("FFont extent has no actual generated owner")
	}
	largest := float32(0)
	shape := g.shape.Borrow()
	if shape == (nap.CurrentAVReference{}) {
		return largest, nil
	}
	data, err := shape.PhysicalGeometryData()
	if err != nil {
		return 0, err
	}
	if data == nil {
		return 0, errors.New("FFont extent reached NULL geometry B4")
	}

	raw := data.Value()
	count := int(raw.VertexCount)
	if count == 0 {
		return largest, nil
	}
	if raw.Vertices == nil || count > len(raw.Vertices) {
		return 0, errors.New("FFont extent reached unavailable physical P words")
	}
	for _, vertex := range raw.Vertices[:count] {
		for _, word := range [3]float32{vertex.X, vertex.Y, vertex.Z} {
			absolute := math.Float32frombits(math.Float32bits(word) & 0x7fffffff)
			if absolute > largest {
				largest = absolute
			}
		}
	}
	return largest, nil
}
