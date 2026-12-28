// SPDX-License-Identifier: MIT
package presentation

type MainCameraFrameCalls struct {
	ScrollStep          float32
	Lens                *MainLensSamples
	FlightTerrain       func([3]float32) (height, water float32, err error)
	ViewConfiguration   func(*uint8) (uint8, error)
	KeepFitOnViewChange bool
	Startup             MainCameraStartupCalls
	MaximumTravel       func() (float32, error)
	Suffix              MainCameraFrameSuffixCalls
}

func (z *OrdinaryZoom) AdvanceMainCameraFrame(originalDelta float32, c MainCameraFrameCalls) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || !m.initialized {
		return m.fail(mainCameraUnsupported("camera frame: main camera is uninitialized"))
	}
	same := func() error {
		live, err := z.mainCameraLive()
		if err != nil {
			return err
		}
		if live != m {
			return mainCameraUnsupported("camera frame: callback replaced the active camera")
		}
		return nil
	}

	if err = z.ReloadMainCameraForViewChange(c.ViewConfiguration, c.KeepFitOnViewChange); err != nil {
		return m.fail(err)
	}
	if err = same(); err != nil {
		return m.fail(err)
	}
	child := z.look.child
	if child == nil {
		return m.fail(mainCameraUnsupported("camera frame: child is absent"))
	}
	enabled := child.enabled
	child.forced = 0
	if enabled == 0 {
		return m.fail(mainCameraUnsupported("camera frame: child animation is unavailable"))
	}

	child = z.look.child
	if child == nil {
		return m.fail(mainCameraUnsupported("camera frame: child lost after animation"))
	}
	if child.forced != 0 {
		if err = z.RestoreMainCamera(c.Startup); err != nil {
			return m.fail(err)
		}
		if err = same(); err != nil {
			return m.fail(err)
		}
	}

	if err = z.LimitMainCameraTravel(c.MaximumTravel); err != nil {
		return m.fail(err)
	}
	if err = same(); err != nil {
		return m.fail(err)
	}
	child = z.look.child
	if child == nil {
		return m.fail(mainCameraUnsupported("camera frame: child lost after travel"))
	}
	if child.enabled == 0 {
		return m.fail(mainCameraUnsupported("camera frame: disabled child has no pose"))
	}
	if z.MainCameraFlying() && c.FlightTerrain == nil {
		return m.fail(mainCameraUnsupported("camera frame: interpolation and terrain constraint are missing in mode 1"))
	}
	if err = z.selectSampledLens(originalDelta, c); err != nil {
		return m.fail(err)
	}
	if err = same(); err != nil {
		return m.fail(err)
	}
	if z.MainCameraFlying() {
		if err = z.current.applyFlightTerrain(c.FlightTerrain); err != nil {
			return m.fail(err)
		}
		if err = same(); err != nil {
			return m.fail(err)
		}
	}

	if err = z.ApplyMainCameraFrameSuffix(originalDelta, c.Suffix); err != nil {
		return m.fail(err)
	}
	if err = same(); err != nil {
		return m.fail(err)
	}
	return nil
}
