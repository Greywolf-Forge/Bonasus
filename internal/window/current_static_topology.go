// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func currentRigidPrimitives(shape *nap.RestShape) (int, bool) {
	if len(shape.Positions) == 0 {
		return 0, false
	}
	topology := shape.Data
	if data := shape.CurrentGeometryData(); data != nil {
		topology = data.Value()
	}
	if topology.SourceStrips != nil {
		return int(topology.TriangleCount), true
	}
	return len(shape.Data.TriangleIndices) / 3, len(shape.Data.TriangleIndices) != 0
}

func currentStaticUploadIndices(d nap.NIFTriShapeDataRaw) ([]int32, error) {
	return currentTriangleIndices(d, currentStripStatic)
}

func currentFlatUploadIndices(d nap.NIFTriShapeDataRaw, last bool) ([]int32, error) {
	indices, err := currentTriangleIndices(d, currentStripD3D9)
	if err != nil {
		return nil, err
	}
	if last {
		for i := 0; i < len(indices); i += 3 {
			indices[i], indices[i+1], indices[i+2] = indices[i+1], indices[i+2], indices[i]
		}
	}
	return indices, nil
}

func currentTriangleIndices(d nap.NIFTriShapeDataRaw, order currentStripIndexOrder) ([]int32, error) {
	n := len(d.Vertices)
	if n == 0 || n != int(d.VertexCount) {
		return nil, &nap.UnsupportedCurrent{Operation: "cold renderer requires actual static vertex/triangle streams"}
	}
	if d.SourceStrips == nil {
		if len(d.TriangleIndices) == 0 || len(d.TriangleIndices)%3 != 0 {
			return nil, &nap.UnsupportedCurrent{Operation: "cold renderer requires actual static vertex/triangle streams"}
		}
		indices := make([]int32, len(d.TriangleIndices))
		for i, point := range d.TriangleIndices {
			if int(point) >= n {
				return nil, errors.New("cold renderer source index outside vertex stream")
			}
			indices[i] = int32(point)
		}
		return indices, nil
	}
	strips := d.SourceStrips
	if !d.HasTriangles || len(strips.Lengths) == 0 || strips.Strips == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "cold renderer requires actual static strip-point streams"}
	}
	if len(strips.Lengths) != len(strips.Strips) || strips.TriangleCount != d.TriangleCount {
		return nil, errors.New("cold renderer source strip topology header mismatch")
	}
	primitives := 0
	for i, strip := range strips.Strips {
		if len(strip) != int(strips.Lengths[i]) {
			return nil, fmt.Errorf("cold renderer source strip %d extent mismatch", i)
		}
		for _, point := range strip {
			if int(point) >= n {
				return nil, errors.New("cold renderer source strip index outside vertex stream")
			}
		}
		if len(strip) < 2 {
			return nil, &nap.UnsupportedCurrent{Operation: "cold renderer strip length underflows its primitive window"}
		}
		primitives += len(strip) - 2
	}
	if primitives != int(strips.TriangleCount) {
		return nil, errors.New("cold renderer source strip primitive count mismatch")
	}
	if primitives == 0 {
		return nil, &nap.UnsupportedCurrent{Operation: "cold renderer requires nonempty static strip primitives"}
	}
	indices := make([]int32, 0, primitives*3)
	for _, strip := range strips.Strips {
		indices = appendCurrentStripIndices(indices, strip, order)
	}
	return indices, nil
}

type currentStripIndexOrder uint8

const (
	currentStripStatic currentStripIndexOrder = iota
	currentStripD3D9
)

func appendCurrentStripIndices(dst []int32, strip []uint16, order currentStripIndexOrder) []int32 {
	for i := 2; i < len(strip); i++ {
		a, b, c := strip[i-2], strip[i-1], strip[i]
		if i&1 != 0 {
			if order == currentStripD3D9 {
				b, c = c, b
			} else {
				a, b = b, a
			}
		}
		dst = append(dst, int32(a), int32(b), int32(c))
	}
	return dst
}

func currentSkinPartitionTopology(first, reached uint16) error {
	return nap.CurrentSkinPartitionTopology(first, reached)
}

func currentSkinPartitionUploadIndices(block nap.NIFSkinPartitionBlockRaw) ([]int32, error) {
	return nap.CurrentSkinPartitionDrawIndices(block)
}
