// SPDX-License-Identifier: MIT
package nap

import "math"

type currentSourceKeySaveFrame struct {
	count   int
	keys    []KFKey
	mode    uint32
	present bool
	freed   *bool
}

func currentSourceKeyDataCount(d *currentKeyData, kind string) (int, error) {
	if d == nil || d.life.kind != kind || d.life.snapshot ||
		d.life.terminal || d.life.retired {
		return 0, unsupportedCurrent("SOURCE key Data field requires a live physical %s receiver", kind)
	}
	count := len(d.track.Keys)
	if uint64(count) > math.MaxUint32 {
		return 0, unsupportedCurrent("SOURCE key Data count exceeds its physical DWORD")
	}
	return count, nil
}

func (s *currentSourceStream) saveKeyDataHeader(d *currentKeyData, kind string) (currentSourceKeySaveFrame, bool, error) {
	var frame currentSourceKeySaveFrame
	count, err := currentSourceKeyDataCount(d, kind)
	if err != nil {
		return frame, false, err
	}
	if err := s.saveU32(uint32(count)); err != nil {
		return frame, false, err
	}
	count, err = currentSourceKeyDataCount(d, kind)
	if err != nil || count == 0 {
		return frame, false, err
	}
	if err := s.saveU32(d.track.Mode); err != nil {
		return frame, false, err
	}
	count, err = currentSourceKeyDataCount(d, kind)
	if err != nil {
		return frame, false, err
	}
	keys := d.track.Keys

	present, freed := d.payloadPresent, &d.freed
	mode := d.track.Mode
	return currentSourceKeySaveFrame{
		count: count, keys: keys, mode: mode, present: present, freed: freed,
	}, true, nil
}

func (s *currentSourceStream) saveFloatData(d *currentKeyData) error {
	frame, dispatch, err := s.saveKeyDataHeader(d, "NiFloatData")
	if err != nil || !dispatch {
		return err
	}
	return s.saveFloatKeys(frame)
}

func (s *currentSourceStream) saveFloatKeys(frame currentSourceKeySaveFrame) error {

	switch frame.mode {
	case 1, 2, 3, 5:
	default:
		return unsupportedCurrent("SOURCE Float Data Save mode%d dispatch is not qualified", frame.mode)
	}
	for i := 0; i < frame.count; i++ {
		if !frame.present || frame.freed == nil || *frame.freed || i >= len(frame.keys) {
			return unsupportedCurrent("SOURCE Float key Time read lacks its captured live allocation")
		}
		key := &frame.keys[i]
		fields := [5]*float32{&key.Time, &key.Value[0]}
		names := [5]string{"Time", "Value"}
		words := 2
		switch frame.mode {
		case 2:
			fields[2], fields[3] = &key.In[0], &key.Out[0]
			names[2], names[3], words = "In", "Out", 4
		case 3:
			fields[2], fields[3], fields[4] = &key.TCB[0], &key.TCB[1], &key.TCB[2]
			names[2], names[3], names[4], words = "Tension", "Continuity", "Bias", 5
		}

		for word := 0; word < words; word++ {
			if *frame.freed {
				return unsupportedCurrent("SOURCE Float key %s read reached its retired captured allocation", names[word])
			}
			if err := s.saveFloat(*fields[word]); err != nil {
				return err
			}
		}
	}
	return nil
}
