// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/pc24"
)

func (z *OrdinaryZoom) ResetMainCameraAfterLoading(c MainCameraStartupCalls) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || !m.initialized {
		return m.fail(mainCameraUnsupported("camera loading requires an initialized main camera"))
	}
	same := func() error {
		live, err := z.mainCameraLive()
		if err != nil {
			return err
		}
		if live != m {
			return mainCameraUnsupported("camera changed during loading")
		}
		return nil
	}
	if m.calls.Reload == nil {
		return m.fail(mainCameraUnsupported("camera loading has no reload callback"))
	}
	if err = m.calls.Reload(z); err != nil {
		return m.fail(err)
	}
	if err = same(); err != nil {
		return m.fail(err)
	}
	z.current.Viewport = [4]float32{0, 1, 1, 0}
	z.current.Center = [2]float32{math.Float32frombits(0x3f000000), math.Float32frombits(0x3f11aaaa)}
	z.current.centerKnown = true
	start, err := cameraSourceReadFloat(c.StartDistance, "initial view distance")
	if err != nil {
		return m.fail(err)
	}
	if err = same(); err != nil {
		return m.fail(err)
	}
	if c.Maximum == nil {
		return m.fail(mainCameraUnsupported("maximum camera distance missing during loading"))
	}
	zoom, err := cameraSourceInverse(start, c.Maximum, func() (float32, error) {
		value, err := cameraSourceReadFloat(c.Minimum, "camera frame completion: minimum distance")
		if err != nil {
			return value, err
		}
		return value, same()
	})
	if err != nil {
		return m.fail(err)
	}
	z.current.Zoom = float32(zoom)
	if err = z.current.rebuild(c.rebuild()); err != nil {
		return m.fail(err)
	}
	if err = same(); err != nil {
		return m.fail(err)
	}
	offset := float64(math.Float32frombits(0x49742400))
	z.current.Eye[0] = float32(pc24.Add(float64(z.current.Eye[0]), offset))
	z.current.Target[0] = float32(pc24.Add(float64(z.current.Target[0]), offset))
	z.desired.copyFrom(&z.current)
	z.saved.copyFrom(&z.desired)
	if err = z.applyMainCameraSource(&z.current); err != nil {
		return m.fail(err)
	}
	if err = same(); err != nil {
		return m.fail(err)
	}
	z.look.copyCurrent = true
	return nil
}
