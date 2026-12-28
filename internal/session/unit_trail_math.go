// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type unitTrailPoint struct {
	position  [3]float32
	timestamp float32
}
type unitTrailHistory struct {
	width, length, taper, time float32
	points                     []unitTrailPoint
}

func trailFinite(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func (h *unitTrailHistory) initialize(resolution float32, position func() ([3]float32, error), uv func() (nap.NIFVec2, error), raw *nap.NIFTriShapeDataRaw) error {
	if h == nil || raw == nil || position == nil || uv == nil {
		return errors.New("Unit trail Build lacks its actual value/array inputs")
	}
	if !trailFinite(float64(h.width), float64(h.length), float64(h.taper), float64(resolution)) || h.length <= 0 || resolution <= 0 {
		return errors.New("Unit trail Build needs finite parameters and positive length/resolution")
	}
	q := pc24.Div(float64(h.length), float64(resolution))
	integer, fraction := math.Modf(q)
	if fraction > .5 {
		integer = pc24.Add(integer, 1)
	}

	if !trailFinite(integer) || integer < 1 || integer > math.MaxUint16/4+1 {
		return errors.New("Unit trail sample count cannot represent the source WORD topology")
	}
	n := int(integer)
	*raw = nap.NIFTriShapeDataRaw{
		RecordIndex: math.MaxUint32,
		NIFGeometryDataRaw: nap.NIFGeometryDataRaw{
			VertexCount: uint16(3 * n), HasVertices: true, Vertices: make([]nap.NIFVec3, 3*n),
			DataFlags: 1, HasVertexColors: true, VertexColors: make([]nap.NIFVec4, 3*n),
			UVSets: [][]nap.NIFVec2{make([]nap.NIFVec2, 3*n)}, AdditionalGeometryData: -1,
		},
		TriangleCount: uint16(4 * (n - 1)), TrianglePointCount: uint32(12 * (n - 1)),
		HasTriangles: true, TriangleIndices: make([]uint16, 12*(n-1)),
	}
	point, err := position()
	if err != nil {
		return err
	}
	if !trailFinite(float64(point[0]), float64(point[1]), float64(point[2])) {
		return errors.New("Unit trail Build has a nonfinite current position")
	}
	h.points = make([]unitTrailPoint, 0, n+1)
	for row := 0; row < n; row++ {
		for i := 3 * row; i < 3*row+3; i++ {
			raw.Vertices[i] = nap.NIFVec3{X: point[0], Y: point[1], Z: point[2]}
		}
		texture, err := uv()
		if err != nil {
			return err
		}
		for i := 3 * row; i < 3*row+3; i++ {
			raw.UVSets[0][i] = texture
		}
		for i := 3 * row; i < 3*row+3; i++ {
			raw.VertexColors[i] = nap.NIFVec4{X: 1, Y: 1, Z: 1}
		}
		h.points = append(h.points, unitTrailPoint{position: point, timestamp: -100})
		if row+1 < n {
			for i, index := range [12]uint16{0, 1, 4, 0, 4, 3, 1, 2, 4, 2, 5, 4} {
				raw.TriangleIndices[12*row+i] = uint16(3*row) + index
			}
		}
	}
	h.points = append(h.points, unitTrailPoint{})
	copy(h.points[1:], h.points[:n])
	h.points[0] = unitTrailPoint{position: point, timestamp: 0}
	return nil
}

type unitTrailTickInputs struct {
	resolution                func() (float32, error)
	position                  func() ([3]float32, error)
	fadeStart, scale, falloff func() (float32, error)
}
type unitTrailStreams func(func([]nap.NIFVec3, []nap.NIFVec2, []nap.NIFVec4) error) error

func (h *unitTrailHistory) advance(delta float32, in unitTrailTickInputs, streams unitTrailStreams) (bool, error) {
	if h == nil || in.resolution == nil || in.position == nil || streams == nil {
		return false, errors.New("Unit trail TIME lacks its built history/current inputs")
	}
	h.time = float32(pc24.Add(float64(delta), float64(h.time)))
	if !trailFinite(float64(delta), float64(h.time)) {
		return false, errors.New("Unit trail time leaves the finite source profile")
	}
	resolution, err := in.resolution()
	if err != nil {
		return false, err
	}
	point, err := in.position()
	if err != nil {
		return false, err
	}
	if !trailFinite(float64(resolution), float64(point[0]), float64(point[1]), float64(point[2])) || resolution <= 0 || len(h.points) < 2 {
		return false, errors.New("Unit trail TIME lacks its positive resolution/current history")
	}
	head := h.points[0].position
	dx := pc24.Sub(float64(point[0]), float64(head[0]))
	dy := pc24.Sub(float64(point[1]), float64(head[1]))
	dz := pc24.Sub(float64(point[2]), float64(head[2]))

	distance := float32(pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(dz, dz), pc24.Mul(dy, dy)), pc24.Mul(dx, dx))))
	_, _ = math.Modf(pc24.Div(float64(h.length), float64(resolution)))
	if !trailFinite(float64(distance)) {
		return false, errors.New("Unit trail distance leaves the finite source profile")
	}
	alive := false
	err = streams(func(vertices []nap.NIFVec3, uv []nap.NIFVec2, colors []nap.NIFVec4) error {

		count := 3 * (len(h.points) - 1)
		if len(vertices) != count || len(uv) != count || len(colors) != count {
			return errors.New("Unit trail physical stream extent differs from its owned history")
		}
		if distance >= resolution {
			h.points = h.points[:len(h.points)-1]
			h.points = append(h.points, unitTrailPoint{})
			copy(h.points[1:], h.points[:len(h.points)-1])
			h.points[0] = unitTrailPoint{position: point, timestamp: h.time}
		}
		accumulated := float32(0)
		previousDegenerate := true
		for row := 1; row < len(h.points); row++ {
			current, previous := h.points[row], h.points[row-1]
			var difference [3]float32
			for axis := range difference {
				difference[axis] = float32(pc24.Sub(float64(previous.position[axis]), float64(current.position[axis])))
			}
			if in.fadeStart == nil {
				return errors.New("Unit trail lacks its reached fade-start getter")
			}
			fadeStart, err := in.fadeStart()
			if err != nil {
				return err
			}
			if !trailFinite(float64(fadeStart)) {
				return errors.New("Unit trail fade-start is nonfinite")
			}
			age := pc24.Sub(pc24.Sub(float64(h.time), float64(current.timestamp)), float64(fadeStart))
			z := float32(pc24.Add(float64(current.position[2]), 5))
			angle := pc24.Atan2Add(difference[0], difference[1], math.Float32frombits(0x3fc90fdb))
			x, y, d := float64(difference[0]), float64(difference[1]), float64(difference[2])

			length := pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(d, d), pc24.Mul(x, x)), pc24.Mul(y, y)))
			degenerate := length < pc24.Mul(float64(resolution), .5)
			accumulated = float32(pc24.Add(length, float64(accumulated)))
			nominal := float64(0)
			if !degenerate {
				reciprocal := pc24.Div(1, float64(h.length))
				curve := pc24.Add(pc24.Mul(pc24.Mul(reciprocal, age), float64(accumulated)), 1)
				along := pc24.Mul(reciprocal, float64(accumulated))
				nominal = pc24.Mul(pc24.Mul(pc24.Sub(1, pc24.Mul(pc24.Sub(1, pc24.Mul(along, curve)), float64(h.taper))), float64(h.width)), 100)
			}
			if in.scale == nil {
				return errors.New("Unit trail lacks its current UnitScale word")
			}
			scale, err := in.scale()
			if err != nil {
				return err
			}
			scaleWide := pc24.Mul(float64(scale), float64(math.Float32frombits(0x3f19999a)))
			scaleStored := float32(scaleWide)
			rawWidth := float32(pc24.Mul(scaleWide, nominal))
			edge := pc24.Mul(float64(scaleStored), float64(h.width))
			tooWide := pc24.Mul(150, edge) < float64(rawWidth)
			maximum := float32(pc24.Mul(edge, 200))
			if !trailFinite(age, length, float64(accumulated), float64(angle), float64(z), float64(scale), float64(rawWidth), float64(maximum)) || maximum < 0 {
				return fmt.Errorf("Unit trail row %d leaves its finite section profile", row-1)
			}
			width := rawWidth
			if width < 0 {
				width = 0
			}
			if width > maximum {
				width = maximum
			}
			offsetX, offsetY := pc24.TrailOffsets(angle, width)
			i := 3 * (row - 1)
			vertices[i] = nap.NIFVec3{
				X: float32(pc24.Add(float64(current.position[0]), offsetX)),
				Y: float32(pc24.Add(float64(offsetY), float64(current.position[1]))), Z: z,
			}
			vertices[i+1] = nap.NIFVec3{X: current.position[0], Y: current.position[1], Z: z}
			vertices[i+2] = nap.NIFVec3{
				X: float32(pc24.Sub(float64(current.position[0]), offsetX)),
				Y: float32(pc24.Sub(float64(current.position[1]), float64(offsetY))), Z: z,
			}

			bounded := age
			if bounded < 0 {
				bounded = 0
			}
			if bounded > 100 {
				bounded = 100
			}
			boundedAge := float32(bounded)
			alpha := float64(0)
			if current.timestamp >= 0 {
				if in.falloff == nil {
					return errors.New("Unit trail lacks its reached fade-falloff getter")
				}
				falloff, err := in.falloff()
				if err != nil {
					return err
				}
				if !trailFinite(float64(falloff)) {
					return errors.New("Unit trail fade-falloff is nonfinite")
				}
				alpha = pc24.TrailOpacity(boundedAge, falloff)
				if alpha < 0 {
					alpha = 0
				}
				if alpha > 1 {
					alpha = 1
				}
			}
			if row-1 > len(h.points)/2 {
				alpha = pc24.Mul(alpha, .5)
			}
			if tooWide {
				alpha = 0
			}
			if current.timestamp < 0 || alpha > 0 {
				alive = true
			}
			if previousDegenerate {
				alpha = 0
			}
			color := nap.NIFVec4{X: 1, Y: 1, Z: 1, W: float32(alpha)}
			colors[i], colors[i+1], colors[i+2] = color, color, color
			uv[i].Y = current.timestamp
			uv[i].X = 0
			uv[i+1] = nap.NIFVec2{X: .5, Y: current.timestamp}
			uv[i+2] = nap.NIFVec2{X: 1, Y: current.timestamp}
			previousDegenerate = degenerate
		}
		return nil
	})
	if err != nil {
		return false, err
	}

	return alive, nil
}
