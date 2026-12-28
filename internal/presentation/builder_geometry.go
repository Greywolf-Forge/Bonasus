// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"
	"slices"

	"bonasusx5/internal/pc24"
)

type WallTemplate struct {
	Vertices, Normals [][3]float32
	Rotation          [9]float32
	Translation       [3]float32
	Scale             float32
}

type WallPart struct {
	Post              bool
	Vertices, Normals [][3]float32
	Center            [3]float32
}

type WallBuilderSources struct {
	WorldUp                           [3]float32
	ResetRotation                     [9]float32
	ResetTranslation, CenterReference [3]float32
	Draw                              func(uint16) (uint16, error)
	Normalize                         func([3]float32) ([3]float32, error)
}

func builderFinite(v float32) bool { return math.Float32bits(v)&0x7fffffff < 0x7f800000 }
func builderFinitePoint(p [3]float32) bool {
	return builderFinite(p[0]) && builderFinite(p[1]) && builderFinite(p[2])
}

type builderBounds struct{ min, max [3]float32 }

func measureBuilder(points [][3]float32, axes int, transform func([3]float32) [3]float32) builderBounds {
	b := builderBounds{min: [3]float32{9999999, 9999999, 9999999}, max: [3]float32{-9999999, -9999999, -9999999}}
	for _, p := range points {
		if transform != nil {
			p = transform(p)
		}
		for a := range axes {
			if p[a] > b.max[a] {
				b.max[a] = p[a]
			} else if p[a] < b.min[a] {
				b.min[a] = p[a]
			}
		}
	}
	return b
}

type builderTemplate struct {
	vertices, normals [][3]float32
	minimumX          float32
}

func prepareBuilderTemplate(t WallTemplate, mainScale float32, post bool, src WallBuilderSources) (builderTemplate, error) {
	var result builderTemplate
	if len(t.Vertices) == 0 || (len(t.Normals) != 0 && len(t.Normals) != len(t.Vertices)) {
		return result, errors.New("builder template requires matching geometry arrays")
	}
	scale := math.Float32frombits(math.Float32bits(float32(pc24.Mul(float64(t.Scale), float64(mainScale)))) & 0x7fffffff)
	matrix := pc24.ScaledRotation(t.Rotation, scale)
	result.vertices = make([][3]float32, len(t.Vertices))
	for i, p := range t.Vertices {
		result.vertices[i] = pc24.TransformPoint(matrix, p, &t.Translation)
		if !builderFinitePoint(result.vertices[i]) {
			return builderTemplate{}, errors.New("nonfinite builder vertex")
		}
	}
	result.normals = make([][3]float32, len(t.Normals))
	for i, p := range t.Normals {
		result.normals[i] = pc24.TransformPoint(t.Rotation, p, nil)
		if !builderFinitePoint(result.normals[i]) {
			return builderTemplate{}, errors.New("nonfinite builder normal")
		}
	}
	axes := 2
	if post {
		axes = 1
	}
	b := measureBuilder(result.vertices, axes, nil)
	var center [3]float32
	for a := range axes {
		half := pc24.Mul(pc24.Sub(float64(b.max[a]), float64(b.min[a])), .5)
		if !post && a == 0 {
			half = float64(float32(half))
		}
		center[a] = float32(pc24.Add(float64(b.min[a]), half))
	}
	dx := pc24.Sub(float64(center[0]), float64(src.CenterReference[0]))
	dy := pc24.Sub(float64(center[1]), float64(src.CenterReference[1]))
	dz := -float64(src.CenterReference[2])
	sq := pc24.Add(pc24.Add(pc24.Mul(dz, dz), pc24.Mul(dy, dy)), pc24.Mul(dx, dx))
	if sq >= .01 {
		for i := range result.vertices {
			for a := range axes {
				result.vertices[i][a] = float32(pc24.Sub(float64(result.vertices[i][a]), float64(center[a])))
			}
		}
	}
	if !post {
		b = measureBuilder(result.vertices, 3, func(p [3]float32) [3]float32 { return pc24.TransformPoint(src.ResetRotation, p, &src.ResetTranslation) })
		result.minimumX = b.min[0]
	}
	return result, nil
}

type builderPiece struct {
	length, leftHeight, rightHeight float32
	center                          [3]float32
}

func (t *builderTemplate) segment(p builderPiece, heightScale float32, shear *[2][2]float32) ([][3]float32, error) {
	low := float32(pc24.Mul(float64(p.length), -.5))
	high := float32(pc24.Mul(float64(p.length), .5))
	if t.minimumX == 0 {
		return nil, errors.New("zero builder segment X extent")
	}
	xScale := float32(pc24.Div(float64(low), float64(t.minimumX)))
	var slopes [2]float32
	if shear != nil {
		for i, d := range shear {
			if d[1] == 0 {
				return nil, errors.New("undefined builder edge shear")
			}
			slopes[i] = float32(pc24.Div(float64(d[0]), float64(d[1])))
		}
	}
	span := pc24.Sub(float64(high), float64(low))
	points := slices.Clone(t.vertices)
	for i, v := range points {
		x := float32(pc24.Mul(float64(xScale), float64(v[0])))
		var t float64
		if span != 0 || x != high {
			if span == 0 {
				return nil, errors.New("zero builder segment interpolation span")
			}
			t = pc24.Div(pc24.Sub(float64(x), float64(low)), span)
		}
		u := pc24.Sub(1, t)
		if shear != nil {
			slope := float32(pc24.Add(pc24.Mul(float64(slopes[0]), u), pc24.Mul(t, float64(slopes[1]))))
			x = float32(pc24.Add(pc24.Mul(float64(slope), float64(v[1])), float64(x)))
		}
		h := pc24.Add(pc24.Mul(u, float64(p.leftHeight)), pc24.Mul(t, float64(p.rightHeight)))
		points[i][0] = x
		points[i][2] = float32(pc24.Add(pc24.Mul(float64(heightScale), float64(v[2])), h))
		if !builderFinitePoint(points[i]) {
			return nil, errors.New("nonfinite builder segment")
		}
	}
	return points, nil
}
