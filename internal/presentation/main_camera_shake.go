// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/pc24"

func (z *OrdinaryZoom) ApplyMainCameraNuke() error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth {
		return m.fail(mainCameraUnsupported("camera shake requires an active main camera"))
	}
	m.sourceShakeFrequency = 30
	m.sourceShakeTime = 2
	m.sourceShakeAmplitude = 10
	return nil
}

func (z *OrdinaryZoom) applyMainCameraShake(originalDelta float32, random func() (float32, error)) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	same := func() error {
		live, err := z.mainCameraLive()
		if err != nil {
			return err
		}
		if live != m {
			return mainCameraUnsupported("camera shake: callback replaced the camera")
		}
		return nil
	}
	delta := pc24.Sub(float64(m.sourceShakeTime), float64(originalDelta))
	remaining := float32(delta)
	if delta < 0 {
		remaining = 0
	}
	m.sourceShakeTime = remaining
	envelope := pc24.MainCameraShakeEnvelope(remaining, m.sourceShakeFrequency, m.sourceShakeAmplitude)
	eye := z.current.Eye
	up := [3]float32{z.current.Matrix[1], z.current.Matrix[4], z.current.Matrix[7]}
	draw := func(at string) (float32, error) {
		if random == nil {
			return 0, m.fail(mainCameraUnsupported(at))
		}
		value, err := random()
		if err != nil {
			return value, m.fail(err)
		}
		if err = same(); err != nil {
			return value, m.fail(err)
		}
		return value, nil
	}
	r1, err := draw("camera shake: first SDK random draw is missing")
	if err != nil {
		return err
	}

	right := [3]float32{z.current.Matrix[2], z.current.Matrix[5], z.current.Matrix[8]}
	a := float64(envelope)
	ux := float32(pc24.Mul(pc24.Mul(float64(up[0]), float64(r1)), a))
	uy := float32(pc24.Mul(float64(float32(pc24.Mul(float64(up[1]), float64(r1)))), a))
	uz := float32(pc24.Mul(float64(float32(pc24.Mul(float64(up[2]), float64(r1)))), a))
	r2, err := draw("camera shake: second SDK random draw is missing")
	if err != nil {
		return err
	}
	scale := pc24.Mul(float64(r2), a)
	vx := pc24.Mul(float64(right[0]), scale)
	vy := float32(pc24.Mul(float64(right[1]), scale))
	vz := float32(pc24.Mul(float64(right[2]), scale))

	z.current.Eye[0] = float32(pc24.Add(pc24.Add(float64(eye[0]), vx), float64(ux)))
	z.current.Eye[1] = float32(pc24.Add(pc24.Add(float64(eye[1]), float64(vy)), float64(uy)))
	z.current.Eye[2] = float32(pc24.Add(float64(float32(pc24.Add(float64(eye[2]), float64(vz)))), float64(uz)))
	if err = z.applyMainCameraSource(&z.current); err != nil {
		return err
	}
	if err = same(); err != nil {
		return m.fail(err)
	}
	z.current.Eye = eye
	return nil
}
