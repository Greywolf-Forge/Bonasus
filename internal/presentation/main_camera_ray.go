// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func mainCameraRayFinite(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}

func mainCameraViewportRay(state nap.CurrentCameraState, eye [3]float32, rotation [9]float32, point [2]float32) (origin, direction [3]float32, err error) {
	for _, values := range [][]float32{state.Viewport[:], state.Frustum[:4], eye[:], rotation[:], point[:]} {
		for _, value := range values {
			if !mainCameraRayFinite(value) {
				return origin, direction, mainCameraUnsupported("camera ray: projection values must be finite")
			}
		}
	}
	viewport, frustum := state.Viewport, state.Frustum
	dy := pc24.Sub(float64(viewport[2]), float64(viewport[3]))
	if dy == 0 {
		return origin, direction, mainCameraUnsupported("camera ray: viewport height is zero")
	}
	sy := pc24.Div(pc24.Sub(float64(point[1]), float64(viewport[3])), dy)
	dx := pc24.Sub(float64(viewport[1]), float64(viewport[0]))
	if dx == 0 {
		return origin, direction, mainCameraUnsupported("camera ray: viewport width is zero")
	}
	sx := pc24.Div(pc24.Sub(float64(point[0]), float64(viewport[0])), dx)
	x := float32(pc24.Add(pc24.Mul(sx, pc24.Sub(float64(frustum[1]), float64(frustum[0]))), float64(frustum[0])))
	y := float32(pc24.Add(pc24.Mul(pc24.Sub(float64(frustum[2]), float64(frustum[3])), sy), float64(frustum[3])))
	if !mainCameraRayFinite(x) || !mainCameraRayFinite(y) {
		return origin, direction, mainCameraUnsupported("camera ray: mapped coordinates cannot be represented")
	}
	forward := [3]float32{rotation[0], rotation[3], rotation[6]}
	var length float64
	if state.Orthographic {
		direction, length = NormalizeEntityDirectionPC24(forward)
		origin = mainCameraRayCombine(eye, rotation, x, y)
	} else {
		direction, length = NormalizeEntityDirectionPC24(mainCameraRayCombine(forward, rotation, x, y))
		origin = eye
	}
	if math.IsNaN(length) || math.IsInf(length, 0) {
		return origin, direction, mainCameraUnsupported("camera ray: direction cannot be normalized")
	}
	for _, values := range [][3]float32{origin, direction} {
		for _, value := range values {
			if !mainCameraRayFinite(value) {
				return origin, direction, mainCameraUnsupported("camera ray: ray cannot be represented")
			}
		}
	}
	return origin, direction, nil
}

func mainCameraRayCombine(base [3]float32, rotation [9]float32, x, y float32) [3]float32 {
	rx := pc24.Mul(float64(rotation[2]), float64(x))
	xx := float32(pc24.Add(float64(base[0]), rx))
	xx = float32(pc24.Add(float64(xx), pc24.Mul(float64(rotation[1]), float64(y))))
	yy := pc24.Add(float64(base[1]), pc24.Mul(float64(rotation[5]), float64(x)))
	yy = pc24.Add(yy, pc24.Mul(float64(rotation[4]), float64(y)))
	rz := float32(pc24.Mul(float64(rotation[8]), float64(x)))
	zz := float32(pc24.Add(float64(base[2]), float64(rz)))
	uz := float32(pc24.Mul(float64(rotation[7]), float64(y)))
	zz = float32(pc24.Add(float64(zz), float64(uz)))
	return [3]float32{xx, float32(yy), zz}
}
