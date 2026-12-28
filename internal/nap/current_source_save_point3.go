// SPDX-License-Identifier: MIT
package nap

func currentSourceOrdinaryPoint3Read(p *currentPoint3Interpolator) error {
	if p == nil || p.life.kind != "NiPoint3Interpolator" ||
		p.life.snapshot || p.life.terminal || p.life.retired {
		return unsupportedCurrent("SOURCE ordinary Point3 field requires a live physical receiver")
	}
	return nil
}

func (s *currentSourceStream) registerSaveOrdinaryPoint3(p *currentPoint3Interpolator) error {
	if err := currentSourceOrdinaryPoint3Read(p); err != nil {
		return err
	}
	if d := p.data.Borrow().data; d != nil {
		if _, err := s.registerSaveObject(currentSourceRootReference{keyData: d}); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) saveOrdinaryPoint3(p *currentPoint3Interpolator) error {
	for axis := 0; axis < 3; axis++ {
		if err := currentSourceOrdinaryPoint3Read(p); err != nil {
			return err
		}
		mask := uint16(0x0f) << (axis * 4)
		if p.sampled == nil || p.pointKnown&mask != mask {
			return unsupportedCurrent("SOURCE ordinary Point3 Save reached unknown axis%d bytes", axis)
		}
		if err := s.saveFloat(p.sampled.value[axis]); err != nil {
			return err
		}
	}
	if err := currentSourceOrdinaryPoint3Read(p); err != nil {
		return err
	}
	return s.saveLink(currentSourceRootReference{keyData: p.data.Borrow().data})
}

func (s *currentSourceStream) savePosData(d *currentKeyData) error {
	frame, dispatch, err := s.saveKeyDataHeader(d, "NiPosData")
	if err != nil || !dispatch {
		return err
	}
	switch frame.mode {
	case 1, 2, 3:
	default:
		return unsupportedCurrent("SOURCE PosData Save mode%d dispatch is not qualified", frame.mode)
	}
	read := func() error {
		if !frame.present || frame.freed == nil || *frame.freed {
			return unsupportedCurrent("SOURCE PosData key read lacks its captured live allocation")
		}
		return nil
	}

	return s.saveKeyArrayWithReadGuard(frame.keys, frame.mode, 3, read)
}
