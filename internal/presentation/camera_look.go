// SPDX-License-Identifier: MIT
package presentation

import "errors"

type CameraLookCurrent struct {
	Known      bool
	Previous   int32
	childKnown bool
	child      cameraLookChild
}

func (c CameraLookCurrent) Value() (int32, error) {
	if !c.Known {
		return 0, errors.New("camera previous-look has no constructed source owner")
	}
	return c.Previous, nil
}

const (
	CameraLookNormal int32 = iota
	CameraLookCity
	CameraLookBattle
	CameraLookBattleZoom
	CameraLookShrine
	CameraLookImmediate
	CameraLookHotseat
)

type cameraLookControl struct {
	constructed bool
	blocked     uint8
	mode        uint32
	mouseFlying bool
	previous    int32
	copyCurrent bool
	child       *cameraLookChild
}

type cameraLookChild struct {
	enabled uint8
	forced  uint8
}

func newCameraLookControl() cameraLookControl {

	return cameraLookControl{
		constructed: true, blocked: 0, mode: 0, previous: 0,
		copyCurrent: true, child: &cameraLookChild{enabled: 1, forced: 0},
	}
}

func (c cameraLookControl) snapshot() CameraLookCurrent {
	v := CameraLookCurrent{Known: c.constructed, Previous: c.previous}
	if c.child != nil {
		v.childKnown = true
		v.child = *c.child
	}
	return v
}

func (v CameraLookCurrent) Locked() (bool, error) {
	mode, err := v.Value()
	if err != nil {
		return false, err
	}
	if mode >= CameraLookCity && mode <= CameraLookShrine {
		return true, nil
	}
	if !v.childKnown {
		return false, errors.New("camera lock reached absent actual child+138")
	}
	return v.child.enabled == 0 || v.child.forced != 0, nil
}

type CameraLookChange struct {
	Accepted, RestoreSaved, CopyCurrent, Immediate bool
}

func (c *cameraLookControl) restore() (bool, error) {
	reached, err := c.snapshot().Locked()
	if err != nil {
		return false, err
	}
	if reached {
		c.previous = 0
	}
	return reached, nil
}

func (z *OrdinaryZoom) RestoreCameraLook() (CameraLookChange, error) {
	if z == nil {
		return CameraLookChange{}, errors.New("camera restore has no owner")
	}
	if z.main != nil && z.main.sourceBirth {
		return CameraLookChange{}, mainCameraUnsupported("physical Main restore requires its SDK-owner RestoreMainCamera call")
	}
	restore, err := z.look.restore()
	return CameraLookChange{Accepted: restore, RestoreSaved: restore}, err
}

func (z *OrdinaryZoom) CameraLookAdmitted() (bool, error) {
	if z == nil || !z.look.constructed {
		return false, errors.New("camera look has no constructed source owner")
	}
	c := &z.look
	if c.blocked != 0 || c.mode != 0 && c.mode != 1 {
		return false, nil
	}
	if c.mode == 1 {
		return false, errors.New("camera look reached unsupported mode 1 rebuild")
	}
	return true, nil
}

func (z *OrdinaryZoom) SelectCameraLook(kind int32) (CameraLookChange, error) {
	if admitted, err := z.CameraLookAdmitted(); err != nil || !admitted {
		return CameraLookChange{}, err
	}
	if z.main != nil && z.main.sourceBirth {
		return CameraLookChange{}, mainCameraUnsupported("main camera target has no terrain look handler")
	}
	c := &z.look
	if kind < CameraLookNormal || kind > CameraLookHotseat {
		return CameraLookChange{}, errors.New("camera look argument is outside the supplied source family")
	}
	restore, err := c.restore()
	if err != nil {
		return CameraLookChange{}, err
	}
	if kind == CameraLookHotseat {
		kind = CameraLookImmediate
	}
	c.previous = kind
	immediate := kind == CameraLookImmediate
	if immediate {
		c.previous = 0
	}
	first := c.copyCurrent
	c.copyCurrent = false
	return CameraLookChange{Accepted: true, RestoreSaved: restore, CopyCurrent: first, Immediate: immediate}, nil
}
