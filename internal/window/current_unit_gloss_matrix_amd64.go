//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func currentUnitGlossView(pose *nap.Pose) ([16]float32, error) {
	if pose == nil || pose.Viewpoint == nil || pose.CameraBasis == nil {
		return [16]float32{}, &nap.UnsupportedCurrent{Operation: "Gloss INVVIEW requires the actual draw Eye and camera basis"}
	}
	eye := [3]float64{float64(pose.Viewpoint.X), float64(pose.Viewpoint.Y), float64(pose.Viewpoint.Z)}
	basis := *pose.CameraBasis
	direction := [3]float64{float64(basis[0]), float64(basis[3]), float64(basis[6])}
	up := [3]float64{float64(basis[1]), float64(basis[4]), float64(basis[7])}
	right := [3]float64{float64(basis[2]), float64(basis[5]), float64(basis[8])}
	return currentUnitSourceView(eye, direction, up, right), nil
}

func currentUnitSourceView(eye, direction, up, right [3]float64) [16]float32 {
	view := [16]float32{
		float32(right[0]), float32(up[0]), float32(direction[0]), 0,
		float32(right[1]), float32(up[1]), float32(direction[1]), 0,
		float32(right[2]), float32(up[2]), float32(direction[2]), 0,
		0, 0, 0, 1,
	}

	r := pc24.Add(pc24.Mul(eye[0], right[0]), pc24.Mul(right[2], eye[2]))
	view[12] = float32(-pc24.Add(r, pc24.Mul(right[1], eye[1])))

	u := pc24.Add(pc24.Mul(up[1], eye[1]), pc24.Mul(eye[0], up[0]))
	view[13] = float32(-pc24.Add(u, pc24.Mul(eye[2], up[2])))

	d := pc24.Add(pc24.Mul(eye[0], direction[0]), pc24.Mul(direction[2], eye[2]))
	view[14] = float32(-pc24.Add(d, pc24.Mul(eye[1], direction[1])))
	return view
}

func currentUnitSourceViewValues(eye [3]float32, basis [9]float32) [16]float32 {
	return currentUnitSourceView(
		[3]float64{float64(eye[0]), float64(eye[1]), float64(eye[2])},
		[3]float64{float64(basis[0]), float64(basis[3]), float64(basis[6])},
		[3]float64{float64(basis[1]), float64(basis[4]), float64(basis[7])},
		[3]float64{float64(basis[2]), float64(basis[5]), float64(basis[8])},
	)
}

func currentUnitGlossInverseView(pose *nap.Pose) ([16]uint32, error) {
	if pc24.ReadMXCSR()&0xffc0 != 0x1f80 {
		return [16]uint32{}, &nap.UnsupportedCurrent{Operation: "Gloss INVVIEW SSE candidate requires RN/masked/noDAZ/noFTZ on the owning Window thread"}
	}
	view, err := currentUnitGlossView(pose)
	if err != nil {
		return [16]uint32{}, err
	}
	return currentUnitGlossInverseViewWords(view), nil
}

func currentUnitGlossInverseViewValues(eye [3]float32, basis [9]float32) ([16]uint32, error) {
	if pc24.ReadMXCSR()&0xffc0 != 0x1f80 {
		return [16]uint32{}, &nap.UnsupportedCurrent{Operation: "Gloss INVVIEW SSE candidate requires RN/masked/noDAZ/noFTZ on the owning Window thread"}
	}
	return currentUnitGlossInverseViewWords(currentUnitSourceViewValues(eye, basis)), nil
}

func currentUnitGlossInverseViewWords(view [16]float32) [16]uint32 {

	pc24.D3DXMatrixInverseSSE(&view, nil, &view)
	var words [16]uint32
	for i, value := range view {
		words[i] = math.Float32bits(value)
	}
	return words
}
