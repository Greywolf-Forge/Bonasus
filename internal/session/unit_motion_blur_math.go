// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func motionBlurLength(x, y, z float64) float64 {
	return pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(x, x), pc24.Mul(y, y)), pc24.Mul(z, z)))
}

func motionBlurDistance(a, b [3]float32) float64 {
	return motionBlurLength(
		pc24.Sub(float64(a[0]), float64(b[0])),
		pc24.Sub(float64(a[1]), float64(b[1])),
		pc24.Sub(float64(a[2]), float64(b[2])))
}

func motionBlurWidth(radius, plotSize float32) (float32, error) {
	for _, value := range []float32{radius, plotSize} {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return 0, errors.New("Unit motion-blur width has a nonfinite physical input")
		}
	}
	upper := float32(pc24.Mul(float64(plotSize), .5))
	lower := float32(1)
	if upper < lower {
		lower, upper = upper, lower
	}
	if radius < lower {
		return lower, nil
	}
	if radius > upper {
		return upper, nil
	}
	return radius, nil
}

func buildUnitMotionBlurGeometry(points [][3]float32, width float32) (nap.NIFTriShapeDataRaw, error) {
	n := len(points)
	if n < 2 || n > math.MaxInt/72 || uint64(n) > math.MaxUint32 {
		return nap.NIFTriShapeDataRaw{}, errors.New("Unit motion-blur point/allocation extent cannot be represented")
	}
	if math.IsNaN(float64(width)) || math.IsInf(float64(width), 0) {
		return nap.NIFTriShapeDataRaw{}, errors.New("Unit motion-blur geometry has a nonfinite width")
	}
	for _, point := range points {
		for _, value := range point {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return nap.NIFTriShapeDataRaw{}, errors.New("Unit motion-blur geometry has a nonfinite point")
			}
		}
	}
	a := float32(pc24.Mul(float64(width), 1.25))
	c := float32(pc24.Mul(float64(width), float64(math.Float32frombits(0x3f4ccccd))))
	lateral := [6]float32{
		float32(pc24.Mul(float64(a), -.5)),
		float32(pc24.Mul(float64(a), -.25)), 0, 0,
		float32(pc24.Mul(float64(a), .25)),
		float32(pc24.Mul(float64(a), .5)),
	}
	height := [6]float32{0, c, width, width, c, 0}
	vertices := make([]nap.NIFVec3, 6*n)
	normals := make([]nap.NIFVec3, 6*n)
	uv := make([]nap.NIFVec2, 6*n)
	indices := make([]uint16, 24*n)
	topology := [24]int{0, 6, 1, 6, 7, 1, 1, 7, 2, 7, 8, 2, 3, 9, 4, 9, 10, 4, 4, 10, 5, 10, 11, 5}
	for i, point := range points {
		first, second := point, points[0]
		if i == 0 {
			first, second = points[1], point
		} else {
			second = points[i-1]
		}
		var delta [3]float32
		for k := range delta {
			delta[k] = float32(pc24.Sub(float64(first[k]), float64(second[k])))
		}
		length := motionBlurLength(float64(delta[0]), float64(delta[1]), float64(delta[2]))
		var inverse float32
		if length > float64(math.Float32frombits(0x358637bd)) {
			inverse = float32(pc24.Div(1, length))
		} else {
			delta[0], delta[1] = 0, 0
		}
		section := pc24.MotionBlurSection(point[0], point[1], delta[0], delta[1], inverse, &lateral)
		u := float32(pc24.Div(pc24.Mul(float64(i), 1), float64(n-1)))
		v := [6]float32{0, .5, 1, 1, .5, 0}
		for j := range 6 {
			vertices[i*6+j] = nap.NIFVec3{
				X: section[j][0], Y: section[j][1],
				Z: float32(pc24.Add(float64(point[2]), float64(height[j]))),
			}
			uv[i*6+j] = nap.NIFVec2{X: u, Y: v[j]}
		}
		for j, offset := range topology {
			indices[i*24+j] = uint16(i*6 + offset)
		}
	}

	triangles := uint16(8 * (n - 1))
	return nap.NIFTriShapeDataRaw{
		NIFGeometryDataRaw: nap.NIFGeometryDataRaw{
			VertexCount: uint16(len(vertices)), HasVertices: true, Vertices: vertices,
			DataFlags: 1, HasNormals: true, Normals: normals, UVSets: [][]nap.NIFVec2{uv},
		},
		TriangleCount: triangles, TrianglePointCount: uint32(triangles) * 3,
		HasTriangles: true, TriangleIndices: indices,
	}, nil
}

func motionBlurRoundIndex(value float64) int32 {
	whole, fraction := math.Modf(value)
	if fraction > .5 {
		whole = pc24.Add(whole, 1)
	} else if fraction < -.5 {
		whole = pc24.Sub(whole, 1)
	}
	if math.IsNaN(whole) || whole >= 0x1p63 || whole < -0x1p63 {
		return 0
	}
	return int32(int64(whole))
}

func writeUnitMotionBlurColors(duration, remaining float32, colors []nap.NIFVec4) error {
	if duration <= 0 || math.IsNaN(float64(duration)) || math.IsInf(float64(duration), 0) ||
		math.IsNaN(float64(remaining)) || math.IsInf(float64(remaining), 0) ||
		len(colors) > math.MaxUint16 {
		return errors.New("Unit motion-blur TIME lacks its physical duration/color extent")
	}
	d, r := float64(duration), float64(remaining)
	inverse := pc24.Div(1, d)
	progress := pc24.Sub(1, pc24.Mul(inverse, r))
	tailProgress := float32(pc24.Sub(1, pc24.Mul(
		pc24.Mul(pc24.Add(pc24.Mul(pc24.Mul(d, .25), progress), r), inverse), 1.5)))
	count := float64(float32(len(colors)))
	head := motionBlurRoundIndex(pc24.Mul(count, progress)) - 6
	tail := motionBlurRoundIndex(pc24.Mul(count, float64(tailProgress)))
	last := int32(len(colors) - 1)
	head = min(max(head, 0), last)
	tail = min(max(tail, 6), last)
	for index := range colors {
		color := nap.NIFVec4{X: 1, Y: 1, Z: 1}
		i := int32(index)
		if tail < i && i < head {
			t := pc24.Mul(float64(i-tail), float64(math.Float32frombits(0x3dcccccd)))
			h := float32(pc24.Mul(float64(head-i), 2.5))
			t = min(max(t, 0), 1)
			h = min(max(h, 0), 1)
			color.W = float32(pc24.Mul(pc24.Mul(float64(h), t), float64(math.Float32frombits(0x3e99999a))))
		}
		colors[index] = color
	}
	return nil
}

func unitMotionBlurAlive(duration, remaining float32) bool {
	return float64(remaining) > pc24.Mul(float64(duration), -.25)
}
