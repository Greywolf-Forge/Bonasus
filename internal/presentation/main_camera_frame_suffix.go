// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/pc24"

type MainCameraFrameSuffixCalls struct {
	WrapEye                                          func([3]float32) ([3]float32, error)
	Maximum                                          *float32
	GlobeFirst, Minimum, FarClipHeight, NearFarRatio func() (float32, error)
	RandomFloat                                      func() (float32, error)
}

func (z *OrdinaryZoom) ApplyMainCameraFrameSuffix(originalDelta float32, c MainCameraFrameSuffixCalls) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || !m.initialized {
		return m.fail(mainCameraUnsupported("camera frame completion: main camera is uninitialized"))
	}
	eye := z.current.Eye
	if c.WrapEye == nil {
		return m.fail(mainCameraUnsupported("camera frame completion: terrain query is unavailable"))
	}
	wrapped, err := c.WrapEye(eye)
	if err != nil {
		return m.fail(err)
	}
	if _, err = z.mainCameraLive(); err != nil {
		return err
	}
	if wrapped != eye {
		dx := pc24.Sub(float64(wrapped[0]), float64(eye[0]))
		dy := pc24.Sub(float64(wrapped[1]), float64(eye[1]))
		dz := float64(float32(pc24.Sub(float64(wrapped[2]), float64(eye[2]))))

		for _, point := range []*[3]float32{&z.current.Eye, &z.current.Target, &z.desired.Eye, &z.desired.Target} {
			point[0] = float32(pc24.Add(dx, float64(point[0])))
			point[1] = float32(pc24.Add(dy, float64(point[1])))
			point[2] = float32(pc24.Add(dz, float64(point[2])))
		}
	}
	read := func(get func() (float32, error), at string) (float32, error) {
		value, err := cameraSourceReadFloat(get, at)
		if err != nil {
			return value, err
		}
		_, err = z.mainCameraLive()
		return value, err
	}
	if err = cameraSourceClip(&z.current, &z.desired, func() uint32 { return z.look.mode }, c.Maximum,
		func() (float64, error) {
			first, err := read(c.GlobeFirst, "camera frame completion: first globe key")
			if err != nil {
				return 0, err
			}
			if c.Maximum == nil {
				return 0, mainCameraUnsupported("camera frame completion: maximum distance is unavailable")
			}
			return cameraSourceInverse(first, c.Maximum, func() (float32, error) {
				return read(c.Minimum, "camera frame completion: minimum distance")
			})
		},
		func() (float32, error) { return read(c.FarClipHeight, "camera frame completion: far clip height") },
		func() (float32, error) { return read(c.NearFarRatio, "camera frame completion: clipping ratio") },
	); err != nil {
		return m.fail(err)
	}
	if _, err = z.mainCameraLive(); err != nil {
		return err
	}

	if m.sourceShakeTime > 0 {
		return z.applyMainCameraShake(originalDelta, c.RandomFloat)
	}
	return z.applyMainCameraSource(&z.current)
}
