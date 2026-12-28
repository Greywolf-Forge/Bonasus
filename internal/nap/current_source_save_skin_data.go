// SPDX-License-Identifier: MIT
package nap

func (s *currentSourceStream) saveSkinFloat(value *float32, known *uint8, live func() error) error {
	if err := live(); err != nil {
		return err
	}
	if *known != 0x0f {
		return unsupportedCurrent("SOURCE SkinData Save reached UNKNOWN float bytes")
	}
	return s.saveFloat(*value)
}

func (s *currentSourceStream) saveSkinTransform(resolve func() (*NIFTransformRaw, *[13]uint8, error)) error {
	for i := 0; i < 9; i++ {
		value, known, err := resolve()
		if err != nil {
			return err
		}
		if known[i] != 0x0f {
			return unsupportedCurrent("SOURCE SkinData rotation cleanup reached UNKNOWN float bytes")
		}
		currentSourceCleanRotationFloat(currentSkinTransformFields(value)[i])
	}
	for i := 0; i < 13; i++ {
		value, known, err := resolve()
		if err != nil {
			return err
		}
		if known[i] != 0x0f {
			return unsupportedCurrent("SOURCE SkinData Save reached UNKNOWN float bytes")
		}
		if err := s.saveFloat(*currentSkinTransformFields(value)[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) saveSkinData(d *currentSkinData) error {
	header := func() error { return currentSourceSkinDataHeader(d) }
	if err := header(); err != nil {
		return err
	}
	if err := s.saveSkinTransform(func() (*NIFTransformRaw, *[13]uint8, error) { return &d.value.Transform, &d.transformKnown, header() }); err != nil {
		return err
	}
	count, err := d.sourceBoneCount()
	if err != nil {
		return err
	}
	if err := s.saveU32(count); err != nil {
		return err
	}
	first, err := d.sourceBone(0)
	if err != nil {
		return err
	}
	firstValue, _, err := first.fields()
	if err != nil {
		return err
	}
	hasWeights := firstValue.Weights != nil
	flag := uint8(0)
	if hasWeights {
		flag = 1
	}
	if err := s.saveByte(flag); err != nil {
		return err
	}
	offset := uint32(0)
	for index := uint32(0); ; index++ {
		count, err := d.sourceBoneCount()
		if err != nil {
			return err
		}
		if index >= count {
			return nil
		}
		bone, err := d.sourceBone(offset)
		if err != nil {
			return err
		}
		if err := s.saveSkinTransform(bone.transform); err != nil {
			return err
		}
		for i := 0; i < 4; i++ {
			value, state, err := bone.fields()
			if err != nil {
				return err
			}
			if err := s.saveSkinFloat(currentSkinBoundsFields(&value.Bounds)[i], &state.boundsKnown[i], bone.live); err != nil {
				return err
			}
		}
		n, err := bone.count()
		if err != nil {
			return err
		}
		if err := s.saveU16(n); err != nil {
			return err
		}
		if hasWeights {
			for index := uint32(0); ; index++ {
				n, err := bone.count()
				if err != nil {
					return err
				}
				if index >= uint32(n) {
					break
				}
				weight, allocation, err := bone.weight(index)
				if err != nil {
					return err
				}
				if err := s.saveU16(weight.Vertex); err != nil {
					return err
				}

				if allocation.freed {
					return unsupportedCurrent("SOURCE SkinData weight FLOAT reached a retired captured allocation")
				}
				if allocation.floatKnown[index] != 0x0f {
					return unsupportedCurrent("SOURCE SkinData Save reached UNKNOWN weight FLOAT bytes")
				}
				if err := s.saveFloat(weight.Weight); err != nil {
					return err
				}
			}
		}
		offset += 0x4c
	}
}
