// SPDX-License-Identifier: MIT
package presentation

import "math"

func (z *OrdinaryZoom) LimitMainCameraTravel(readMaximum func() (float32, error)) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || !m.initialized {
		return m.fail(mainCameraUnsupported("camera travel: main camera is uninitialized"))
	}
	metric, err := cameraSourceMetric(&z.current, &z.desired)
	if err != nil {
		return m.fail(err)
	}

	m.sourceByte125 = 1
	if metric < float64(math.Float32frombits(0x3dcccccd)) {
		m.sourceByte125 = 0
	}
	exceeds, err := cameraSourceTravelExceeds(&z.current, &z.desired, func() (float32, error) {
		return cameraSourceReadFloat(readMaximum, "camera travel: maximum distance")
	})
	if err != nil {
		return m.fail(err)
	}
	if _, err = z.mainCameraLive(); err != nil {
		return err
	}
	if exceeds {

		z.current.copyFrom(&z.desired)
	}
	return nil
}
