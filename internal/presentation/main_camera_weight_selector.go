// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/pc24"
)

func cameraSourceWeightTargetDistance(current, desired [3]float32) float64 {
	z := pc24.Sub(float64(current[2]), float64(desired[2]))
	y := pc24.Sub(float64(current[1]), float64(desired[1]))
	x := pc24.Sub(float64(current[0]), float64(desired[0]))
	x, y, z = float64(float32(x)), float64(float32(y)), float64(float32(z))
	return pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(x, x), pc24.Mul(y, y)), pc24.Mul(z, z)))
}

func (z *OrdinaryZoom) SelectMainCameraCurrent(delta float32, c MainCameraStartupCalls) error {
	return z.selectMainCameraCurrent(delta, 0, c)
}

func cameraSourceWeight(delta float32) float32 {
	weight := float32(pc24.Mul(float64(delta), 5))
	cap := math.Float32frombits(0x3e99999a)
	if cap < weight {
		weight = cap
	}
	return weight
}

func (z *OrdinaryZoom) selectMainCameraCurrent(delta, scrollStep float32, c MainCameraStartupCalls) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || !m.initialized {
		return m.fail(mainCameraUnsupported("camera weight selection requires an initialized camera"))
	}
	copyDesired := func() error {
		z.current.copyFrom(&z.desired)
		m.sourceByte126 = 0
		m.sourceMode128 = 0
		return nil
	}

	if delta == 0 || z.MainCameraFlying() {
		return copyDesired()
	}
	metric, err := cameraSourceMetric(&z.current, &z.desired)
	if err != nil {
		return m.fail(err)
	}

	if metric < float64(math.Float32frombits(0x3dcccccd)) {
		return copyDesired()
	}
	weight := cameraSourceWeight(delta)
	switch m.sourceMode128 {
	case 2:
		weight = float32(pc24.Add(float64(weight), float64(weight)))
	case 1:
		distance := cameraSourceWeightTargetDistance(z.current.Target, z.desired.Target)
		if distance > 0 {
			candidate := pc24.Div(pc24.Mul(float64(delta), 500), distance)
			storedCandidate := float32(candidate)

			if candidate < float64(weight) {
				weight = storedCandidate
			}
		}
	}

	return z.interpolateMainCameraCurrent(weight, scrollStep, c)
}
