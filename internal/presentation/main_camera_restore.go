// SPDX-License-Identifier: MIT
package presentation

func (z *OrdinaryZoom) RestoreMainCamera(c MainCameraStartupCalls) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || !m.initialized {
		return m.fail(mainCameraUnsupported("camera restore requires an initialized main camera"))
	}

	restore := z.look.previous >= CameraLookCity && z.look.previous <= CameraLookShrine
	if !restore {
		if z.look.child == nil {
			return m.fail(mainCameraUnsupported("camera restore has no child state"))
		}
		restore = z.look.child.enabled == 0 || z.look.child.forced != 0
	}
	if !restore {
		return nil
	}
	z.desired.copyFrom(&z.saved)
	z.look.previous = 0
	if err = z.desired.rebuild(c.rebuild()); err != nil {
		return m.fail(err)
	}
	m.sourceByte126 = 1
	return nil
}
