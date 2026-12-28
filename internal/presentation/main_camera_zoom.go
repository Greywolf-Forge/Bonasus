// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/pc24"
)

type MainCameraZoomCalls struct {
	Startup   MainCameraStartupCalls
	GlobeLast func() (float32, error)
}

func (z *OrdinaryZoom) SetMainCameraZoom(value float32, c MainCameraZoomCalls) (bool, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return false, err
	}
	if !m.sourceBirth || !m.initialized {
		return false, m.fail(mainCameraUnsupported("zoom requires an initialized main camera"))
	}
	if z.look.blocked != 0 || z.look.mode > 1 {
		return false, nil
	}
	same := func() error {
		live, err := z.mainCameraLive()
		if err != nil {
			return err
		}
		if live != m {
			return mainCameraUnsupported("zoom callback replaced the camera")
		}
		return nil
	}
	first, err := cameraSourceReadFloat(c.Startup.GlobeFirst, "first globe terrain key")
	if err != nil {
		return false, m.fail(err)
	}
	if err := same(); err != nil {
		return false, m.fail(err)
	}
	firstMargin := float32(pc24.Mul(float64(first), float64(math.Float32frombits(0x3f733333))))
	last, err := cameraSourceReadFloat(c.GlobeLast, "last globe terrain key")
	if err != nil {
		return false, m.fail(err)
	}
	if err := same(); err != nil {
		return false, m.fail(err)
	}

	if c.Startup.Maximum == nil {
		return false, m.fail(mainCameraUnsupported("maximum zoom distance is unavailable"))
	}
	minimum := func() (float32, error) {
		return cameraSourceReadFloat(c.Startup.Minimum, "camera frame completion: minimum distance")
	}
	nearWide, err := cameraSourceInverse(firstMargin, c.Startup.Maximum, minimum)
	if err != nil {
		return false, m.fail(err)
	}
	if err := same(); err != nil {
		return false, m.fail(err)
	}
	near := float32(nearWide)
	lastMargin := float32(pc24.Mul(float64(last), float64(math.Float32frombits(0x3f866666))))
	farWide, err := cameraSourceInverse(lastMargin, c.Startup.Maximum, minimum)
	if err != nil {
		return false, m.fail(err)
	}
	if err := same(); err != nil {
		return false, m.fail(err)
	}
	far := float32(farWide)
	if value >= near && value <= far {

		if value > z.desired.Zoom {
			value = far
		} else {
			value = near
		}
	}

	if value < 0 {
		value = 0
	} else if value > 1 {
		value = 1
	}

	if z.MainCameraFlying() && z.desired.Flags[cameraSourceSpecialPitch] == 0 && z.desired.Zoom != value {
		distance, err := cameraSourceDistance(value, c.Startup.Maximum, minimum)
		if err != nil {
			return false, m.fail(err)
		}
		pitch, err := cameraSourceBasisPitch(cameraSourceBasisOperands{Distance: float32(distance)}, cameraSourceBasisCalls{
			GlobeFirst: c.Startup.GlobeFirst, Minimum: minimum, UpperPitch: c.Startup.UpperPitch, LowerPitch: c.Startup.LowerPitch,
		})
		if err != nil {
			return false, m.fail(err)
		}
		z.desired.BasePitch = z.desired.flightPitch() - float32(pitch)
	}
	z.desired.Zoom = value
	if err := z.desired.rebuild(c.Startup.rebuild()); err != nil {
		return false, m.fail(err)
	}
	if err := same(); err != nil {
		return false, m.fail(err)
	}
	return true, nil
}
