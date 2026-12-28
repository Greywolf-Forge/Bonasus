// SPDX-License-Identifier: MIT
package presentation

func (z *OrdinaryZoom) InterpolateMainCameraCurrent(weight float32, c MainCameraStartupCalls) error {
	return z.interpolateMainCameraCurrent(weight, 0, c)
}

func (z *OrdinaryZoom) interpolateMainCameraCurrent(weight, scrollStep float32, c MainCameraStartupCalls) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || !m.initialized {
		return m.fail(mainCameraUnsupported("interpolation requires an initialized main camera"))
	}
	pan := weight
	if scrollStep > 0 && z.ordinaryScrollOwner() {
		pan = cameraSourceWeight(scrollStep)
	}
	local, err := cameraSourceInterpolate(&z.current, &z.desired, weight, pan, m.sourceByte126 != 0, c)
	if err != nil {
		return m.fail(err)
	}
	if _, err = z.mainCameraLive(); err != nil {
		return err
	}
	z.current.copyFrom(&local)
	return nil
}
