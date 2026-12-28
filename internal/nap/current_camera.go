// SPDX-License-Identifier: MIT
package nap

type CurrentCameraState struct {
	WorldToClip          [16]float32
	Frustum              [6]float32
	Orthographic         bool
	MinNearPlaneDistance float32
	MaxFarNearRatio      float32
	Viewport             [4]float32
	LODAdjust            float32
}

func newCurrentCameraState(world NIFTransformRaw) CurrentCameraState {
	out := CurrentCameraState{
		Frustum:              [6]float32{-0.5, 0.5, 0.5, -0.5, 1, 2},
		MinNearPlaneDistance: 0.1,
		MaxFarNearRatio:      10000,
		Viewport:             [4]float32{0, 1, 1, 0},
		LODAdjust:            1,
	}
	out.updateWorld(world)
	return out
}

func (s *CurrentCameraState) load(lens NIFCameraLens) {
	s.Frustum = lens.Frustum
	s.Orthographic = lens.Orthographic
	s.Viewport = lens.Viewport
	s.LODAdjust = lens.LODAdjust
}

func (s *CurrentCameraState) updateWorld(world NIFTransformRaw) {
	s.WorldToClip = currentCameraWorldToClip(world.Rotation, world.Translation, s.Frustum, s.Orthographic)
}

func copyCurrentCameraMembers(dst, src *CurrentCameraState, dstWorld *NIFTransformRaw, srcWorld NIFTransformRaw) {
	dst.WorldToClip = src.WorldToClip
	dstWorld.Translation = srcWorld.Translation
	dst.Frustum = src.Frustum
	dst.Orthographic = src.Orthographic
	dst.Viewport = src.Viewport
	dst.LODAdjust = src.LODAdjust
	dst.MinNearPlaneDistance = src.MinNearPlaneDistance
	dst.MaxFarNearRatio = src.MaxFarNearRatio
}
