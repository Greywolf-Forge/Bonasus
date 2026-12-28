// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/pc24"

type MainCameraRelativeZoomCalls struct {
	Zoom MainCameraZoomCalls

	ShiftDown func() (bool, error)
}

func (z *OrdinaryZoom) ChangeMainCameraZoom(amount float32, out bool, c MainCameraRelativeZoomCalls) (bool, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return false, err
	}
	if !m.sourceBirth || !m.initialized {
		return false, m.fail(mainCameraUnsupported("relative zoom requires the initialized physical Main"))
	}
	if z.look.blocked != 0 {
		return false, nil
	}
	if z.look.mode > 1 {
		return false, m.fail(mainCameraUnsupported("relative zoom has no input for the selected mode"))
	}
	if c.ShiftDown == nil {
		return false, m.fail(mainCameraUnsupported("relative zoom reached absent actual Shift owner"))
	}
	shift, err := c.ShiftDown()
	if err != nil {
		return false, m.fail(err)
	}
	live, err := z.mainCameraLive()
	if err != nil {
		return false, err
	}
	if live != m {
		return false, m.fail(mainCameraUnsupported("relative zoom callback replaced Main"))
	}
	if shift {
		return false, nil
	}
	var value float64
	if out {
		value = pc24.Add(float64(amount), float64(z.desired.Zoom))
	} else {
		value = pc24.Sub(float64(z.desired.Zoom), float64(amount))
	}
	return z.SetMainCameraZoom(float32(value), c.Zoom)
}
