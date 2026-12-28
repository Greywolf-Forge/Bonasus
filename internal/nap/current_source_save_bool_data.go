// SPDX-License-Identifier: MIT
package nap

func (s *currentSourceStream) saveBoolData(d *currentKeyData) error {
	frame, dispatch, err := s.saveKeyDataHeader(d, "NiBoolData")
	if err != nil || !dispatch {
		return err
	}
	if frame.mode != 5 {
		return unsupportedCurrent("SOURCE Bool Data Save mode%d dispatch is not qualified", frame.mode)
	}

	for i := 0; i < frame.count; i++ {
		if !frame.present || *frame.freed || i >= len(frame.keys) {
			return unsupportedCurrent("SOURCE Bool key Time read lacks its captured live allocation")
		}
		key := &frame.keys[i]
		if err := s.saveFloat(key.Time); err != nil {
			return err
		}
		if *frame.freed {
			return unsupportedCurrent("SOURCE Bool key BYTE read reached its retired captured allocation")
		}

		value := key.Value[0]
		if value != 0 && value != 1 {
			return unsupportedCurrent("SOURCE Bool key value lacks its physical normalized BYTE")
		}
		var saved byte
		if value != 0 {
			saved = 1
		}
		if err := s.saveByte(saved); err != nil {
			return err
		}
	}
	return nil
}
