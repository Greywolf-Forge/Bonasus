// SPDX-License-Identifier: MIT
package presentation

func (z *OrdinaryZoom) ForcedCameraMaximumApplied() error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	m.forcedCameraMaximum = true
	return nil
}

func (z *OrdinaryZoom) ReloadMainCameraForViewChange(view func(stars *uint8) (uint8, error), keepFit bool) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || !m.initialized {
		return m.fail(mainCameraUnsupported("view change: main camera is uninitialized"))
	}
	if view == nil {
		return m.fail(mainCameraUnsupported("view change: globe view query is missing"))
	}
	var stars uint8
	round, err := view(&stars)
	if err != nil {
		return m.fail(err)
	}
	sameOwner := func() error {
		current, err := z.mainCameraLive()
		if err != nil {
			return m.fail(err)
		}
		if current != m {
			return m.fail(mainCameraUnsupported("view change: camera changed during the query"))
		}
		return nil
	}
	if err = sameOwner(); err != nil {
		return err
	}

	if !m.sourceByte134Known && m.forcedCameraMaximum {
		m.sourceByte134, m.sourceByte134Known = round, true
		return nil
	}
	if !m.sourceByte134Known {
		return m.fail(mainCameraUnsupported("view change: previous view is unknown"))
	}
	if m.sourceByte134 == round {
		return nil
	}
	m.sourceByte134 = round

	if keepFit {
		return nil
	}
	if m.calls.Reload == nil {
		return m.fail(mainCameraUnsupported("view change: reload callback is missing"))
	}
	if err = m.calls.Reload(z); err != nil {
		return m.fail(err)
	}

	return sameOwner()
}
