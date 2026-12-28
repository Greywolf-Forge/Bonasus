//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type privateSceneCameraPacket struct {
	rawView       [12]float32
	rawProjection [16]float32
	pixelViewport [4]int32
	orthographic  bool
}

func (w *Window) privateSceneSourceCameraPacket(camera nap.CurrentCameraState, world lsystem.DefinitionTransform, width, height int32) (privateSceneCameraPacket, error) {
	if err := w.check(); err != nil {
		return privateSceneCameraPacket{}, err
	}
	state, err := w.observeCurrentSourceCameraState(w.RendererIdentity, w.currentShaderCapabilities)
	if err != nil {
		return privateSceneCameraPacket{}, err
	}
	return makePrivateSceneCameraPacket(camera, world, width, height, state)
}

func makePrivateSceneCameraPacket(camera nap.CurrentCameraState, world lsystem.DefinitionTransform, width, height int32, state currentSourceCameraState) (privateSceneCameraPacket, error) {

	if err := state.admitPerspective(); err != nil {
		return privateSceneCameraPacket{}, err
	}
	if pc24.ReadMXCSR()&0xffc0 != 0x1f80 {
		return privateSceneCameraPacket{}, &nap.UnsupportedCurrent{Operation: "PrivateScene camera requires RN/masked/noDAZ/noFTZ on the owning Window thread"}
	}
	for _, words := range [][]float32{world.Rotation[:], world.Translation[:]} {
		for _, word := range words {
			if math.IsNaN(float64(word)) || math.IsInf(float64(word), 0) {
				return privateSceneCameraPacket{}, &nap.UnsupportedCurrent{Operation: "PrivateScene camera World is outside the finite source profile"}
			}
		}
	}
	view := currentUnitSourceViewValues(world.Translation, world.Rotation)
	for _, word := range view {
		if math.IsNaN(float64(word)) || math.IsInf(float64(word), 0) {
			return privateSceneCameraPacket{}, &nap.UnsupportedCurrent{Operation: "PrivateScene camera VIEW is outside the finite source profile"}
		}
	}
	projection, err := currentSourceCameraProjection(camera.Frustum, camera.Orthographic)
	if err != nil {
		return privateSceneCameraPacket{}, err
	}
	viewport, err := privateSceneSourcePixelViewport(camera.Viewport, width, height)
	if err != nil {
		return privateSceneCameraPacket{}, err
	}

	packet := privateSceneCameraPacket{
		rawView: [12]float32{
			view[0], view[1], -view[2],
			view[8], view[9], -view[10],
			-view[4], -view[5], view[6],
			view[12], view[13], -view[14],
		},
		rawProjection: projection,
		pixelViewport: viewport,
		orthographic:  camera.Orthographic,
	}

	for i := 8; i < 12; i++ {
		packet.rawProjection[i] = -packet.rawProjection[i]
	}
	return packet, nil
}

func privateSceneSourcePixelViewport(viewport [4]float32, width, height int32) ([4]int32, error) {
	if width <= 0 || height <= 0 {
		return [4]int32{}, &nap.UnsupportedCurrent{Operation: "PrivateScene viewport requires the actual positive target dimensions"}
	}
	for _, word := range viewport {
		if math.IsNaN(float64(word)) || math.IsInf(float64(word), 0) {
			return [4]int32{}, &nap.UnsupportedCurrent{Operation: "PrivateScene viewport is outside the finite source profile"}
		}
	}
	w := float64(float32(width))
	y := pc24.Sub(1, float64(viewport[2]))
	h := pc24.Sub(float64(viewport[2]), float64(viewport[3]))

	products := [4]float64{
		pc24.Mul(w, float64(viewport[0])),
		float64(pc24.MulInt32F32(height, float32(y))),
		pc24.Mul(pc24.Sub(float64(viewport[1]), float64(viewport[0])), w),
		float64(pc24.MulInt32F32(height, float32(h))),
	}
	var pixels [4]int32
	for i, product := range products {
		if math.IsNaN(product) || math.IsInf(product, 0) {
			return [4]int32{}, &nap.UnsupportedCurrent{Operation: "PrivateScene pixel viewport cannot be represented by source FISTP32"}
		}
		value := math.Trunc(product)
		if value < -2147483648 || value >= 2147483648 {
			return [4]int32{}, &nap.UnsupportedCurrent{Operation: "PrivateScene pixel viewport cannot be represented by source FISTP32"}
		}
		pixels[i] = int32(value)
	}
	if pixels[0] < 0 || pixels[1] < 0 || pixels[2] <= 0 || pixels[3] <= 0 ||
		int64(pixels[0])+int64(pixels[2]) > int64(width) || int64(pixels[1])+int64(pixels[3]) > int64(height) {
		return [4]int32{}, &nap.UnsupportedCurrent{Operation: "PrivateScene pixel viewport is outside its actual target"}
	}
	return pixels, nil
}
