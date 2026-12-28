package gfc

func controlRuntimeFrameRegionSlot(base int32) (int, error) {
	switch base {
	case -0x68:
		return 0, nil
	case -0x4c:
		return 1, nil
	case 0x24:
		return 2, nil
	default:
		return 0, errControlRuntimeCallbackFrame
	}
}
func (f *controlRuntimeCallbackFrame) projectedRegionWord(offset int32) (*controlRegion, uint32, int, bool) {
	for slot, base := range [...]int32{-0x68, -0x4c, 0x24} {
		if f.regionBound[slot] && offset >= base && offset < base+0x1c {
			return &f.regions[slot], uint32(offset - base), slot, true
		}
	}
	return nil, 0, 0, false
}
func (f *controlRuntimeCallbackFrame) readRegionWord(r *controlRegion, field uint32, slot int) (controlRuntimeFrameWord, error) {
	switch field {
	case 0:
		return controlRuntimeKnownWord(r.rawHeader), nil
	case 4:
		return controlRuntimeKnownWord(r.count), nil
	case 8:
		word := controlRuntimeFrameWord{kind: controlRuntimeFrameBlock, block: r.data}
		if r.data == nil {
			return word.checked()
		}
		stored := f.regionDataWords[slot]
		if stored.kind == controlRuntimeFrameBlock && stored.block == r.data {
			word.bits, word.known = stored.bits, stored.known
		}
		if f.pointerBits != nil {
			bits, known := f.pointerBits.CallbackRegionBlockAddressBits(r.data)
			if known {
				if word.known && word.bits != bits {
					return word, errControlRuntimeCallbackFrame
				}
				word.bits, word.known = bits, true
			}
		}
		return word.checked()
	case 12:
		return controlRuntimeKnownWord(uint32(r.box[0].left)), nil
	case 16:
		return controlRuntimeKnownWord(uint32(r.box[0].top)), nil
	case 20:
		return controlRuntimeKnownWord(uint32(r.box[0].right)), nil
	case 24:
		return controlRuntimeKnownWord(uint32(r.box[0].bottom)), nil
	default:
		return controlRuntimeFrameWord{}, errControlRuntimeCallbackFrame
	}
}
func (f *controlRuntimeCallbackFrame) storeRegionWord(r *controlRegion, field uint32, slot int, word controlRuntimeFrameWord) error {
	if field == 8 {
		if word.kind != controlRuntimeFrameBlock {
			if !word.known || word.bits != 0 {
				return errControlRuntimeCallbackFrame
			}
			word = controlRuntimeFrameWord{kind: controlRuntimeFrameBlock, known: true}
		}
		r.data = word.block
		f.regionDataWords[slot] = word
		return nil
	}
	bits, err := word.raw32()
	if err != nil {
		return err
	}
	switch field {
	case 0:
		r.rawHeader = bits
	case 4:
		r.count = bits
	case 12:
		r.box[0].left = int32(bits)
	case 16:
		r.box[0].top = int32(bits)
	case 20:
		r.box[0].right = int32(bits)
	case 24:
		r.box[0].bottom = int32(bits)
	default:
		return errControlRuntimeCallbackFrame
	}
	return nil
}

func (f *controlRuntimeCallbackFrame) constructRegionCopy(base int32, mem controlRegionStorage, src *controlRegion) (*controlRegion, error) {
	slot, err := controlRuntimeFrameRegionSlot(base)
	if f == nil || err != nil || src == nil || mem == nil {
		return nil, errControlRuntimeCallbackFrame
	}
	if f.regionBound[slot] {
		return nil, errControlRuntimeCallbackFrame
	}
	r := &f.regions[slot]
	r.initCopy(mem, src)
	f.regionBound[slot], f.regionAlive[slot] = true, true
	return r, nil
}
func (f *controlRuntimeCallbackFrame) liveRegion(base int32) (*controlRegion, error) {
	slot, err := controlRuntimeFrameRegionSlot(base)
	if f == nil || err != nil || !f.regionBound[slot] || !f.regionAlive[slot] {
		return nil, errControlRuntimeCallbackFrame
	}
	return &f.regions[slot], nil
}
func (f *controlRuntimeCallbackFrame) storeRegionReference(offset, base int32) error {
	r, err := f.liveRegion(base)
	if err != nil {
		return err
	}
	word := controlRuntimeFrameWord{kind: controlRuntimeFrameRegion, region: r}
	if f.pointerBits != nil {
		word.bits, word.known = f.pointerBits.CallbackRegionAddressBits(r)
	}
	return f.storeWord(offset, word)
}
func (f *controlRuntimeCallbackFrame) disposeRegion(base int32, mem controlRegionStorage) error {
	r, err := f.liveRegion(base)
	if err != nil || mem == nil {
		return errControlRuntimeCallbackFrame
	}
	r.disposeStorage(mem)
	slot, _ := controlRuntimeFrameRegionSlot(base)
	f.regionAlive[slot] = false

	return nil
}
