//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func currentUnitViewProjection(camera nap.CurrentShaderDrawCamera, state currentSourceCameraState) ([16]uint32, error) {
	if err := state.admitPerspective(); err != nil {
		return [16]uint32{}, err
	}
	if !camera.PerspectiveKnown {
		return [16]uint32{}, &nap.UnsupportedCurrent{Operation: "VIEWPROJ requires the observed camera projection"}
	}
	if pc24.ReadMXCSR()&0xffc0 != 0x1f80 {
		return [16]uint32{}, &nap.UnsupportedCurrent{Operation: "VIEWPROJ SSE candidate requires RN/masked/noDAZ/noFTZ on the owning Window thread"}
	}

	for _, words := range [][]float32{camera.Eye[:], camera.Basis[:]} {
		for _, word := range words {
			if math.IsNaN(float64(word)) || math.IsInf(float64(word), 0) {
				return [16]uint32{}, &nap.UnsupportedCurrent{Operation: "VIEWPROJ camera is outside the finite source profile"}
			}
		}
	}
	projection, err := currentSourceCameraProjection(camera.Frustum, !camera.Perspective)
	if err != nil {
		return [16]uint32{}, err
	}
	view := currentUnitSourceViewValues(camera.Eye, camera.Basis)
	var result [16]float32

	pc24.D3DXMatrixMultiplySSE(&result, &view, &projection)
	var words [16]uint32
	for i, value := range result {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return [16]uint32{}, &nap.UnsupportedCurrent{Operation: "VIEWPROJ result is outside the finite source profile"}
		}
		words[i] = math.Float32bits(value)
	}
	return words, nil
}

func currentSourcePerspectiveProjection(frustum [6]float32) ([16]float32, error) {
	return currentSourceCameraProjection(frustum, false)
}

func currentSourceCameraProjection(frustum [6]float32, orthographic bool) ([16]float32, error) {
	var f [6]float64
	for i, value := range frustum {
		f[i] = float64(value)
		if math.IsNaN(f[i]) || math.IsInf(f[i], 0) {
			return [16]float32{}, &nap.UnsupportedCurrent{Operation: "VIEWPROJ frustum is outside the finite source profile"}
		}
	}
	if f[1] <= f[0] || f[2] <= f[3] || (!orthographic && f[4] <= 0) || f[5] <= f[4] {
		operation := "VIEWPROJ requires a nondegenerate source perspective frustum"
		if orthographic {
			operation = "VIEWPROJ requires a nondegenerate source orthographic frustum"
		}
		return [16]float32{}, &nap.UnsupportedCurrent{Operation: operation}
	}

	depth := pc24.Sub(f[5], f[4])
	width := float64(float32(pc24.Sub(f[1], f[0])))
	sumX := float64(float32(pc24.Add(f[0], f[1])))
	height := float64(float32(pc24.Sub(f[2], f[3])))
	sumY := float64(float32(pc24.Add(f[2], f[3])))
	inverseDepth := pc24.Div(1, depth)
	inverseWidth := pc24.Div(1, width)
	inverseHeight := pc24.Div(1, height)
	var result [16]float32
	if orthographic {

		result[0] = float32(pc24.Add(inverseWidth, inverseWidth))
		result[12] = float32(-pc24.Mul(inverseWidth, sumX))
		result[5] = float32(pc24.Add(inverseHeight, inverseHeight))
		result[13] = float32(-pc24.Mul(inverseHeight, sumY))
		result[10] = float32(inverseDepth)
		result[14] = float32(-pc24.Mul(inverseDepth, f[4]))
		result[15] = 1
	} else {
		result = [16]float32{
			float32(pc24.Add(inverseWidth, inverseWidth)), 0, 0, 0,
			0, float32(pc24.Add(inverseHeight, inverseHeight)), 0, 0,
			float32(-pc24.Mul(inverseWidth, sumX)),
			float32(-pc24.Mul(inverseHeight, sumY)),
			float32(pc24.Mul(inverseDepth, f[5])), 1,
			0, 0, float32(-pc24.Mul(pc24.Mul(f[5], f[4]), inverseDepth)), 0,
		}
	}
	for _, value := range result {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return [16]float32{}, &nap.UnsupportedCurrent{Operation: "VIEWPROJ projection is outside the finite source profile"}
		}
	}
	return result, nil
}
