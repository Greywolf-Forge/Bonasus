package gfc

import "errors"

var errControlRuntimeCallbackFrame = errors.New("callback frame requires actual shared storage and known physical words")

type controlRuntimeFrameWordKind uint8

const (
	controlRuntimeFrameScalar controlRuntimeFrameWordKind = iota
	controlRuntimeFrameRegion
	controlRuntimeFrameBlock
	controlRuntimeFrameLink
)

type controlRuntimeFrameWord struct {
	bits   uint32
	known  bool
	kind   controlRuntimeFrameWordKind
	region *controlRegion
	block  *controlRegionBlock
	link   controlRuntimeCallbackStateLink
}

func controlRuntimeKnownWord(bits uint32) controlRuntimeFrameWord {
	return controlRuntimeFrameWord{bits: bits, known: true}
}

func (w controlRuntimeFrameWord) checked() (controlRuntimeFrameWord, error) {
	var nonnil bool
	switch w.kind {
	case controlRuntimeFrameScalar:
		return w, nil
	case controlRuntimeFrameRegion:
		nonnil = w.region != nil
	case controlRuntimeFrameBlock:
		nonnil = w.block != nil
	case controlRuntimeFrameLink:
		nonnil = w.link != nil
	default:
		return w, errControlRuntimeCallbackFrame
	}
	if w.known && (nonnil == (w.bits == 0)) {
		return w, errControlRuntimeCallbackFrame
	}
	if !nonnil {
		w.bits, w.known = 0, true
	}
	return w, nil
}
func (w controlRuntimeFrameWord) raw32() (uint32, error) {
	var err error
	w, err = w.checked()
	if err != nil {
		return 0, err
	}
	if !w.known {
		return 0, errControlRuntimeCallbackFrame
	}
	return w.bits, nil
}
func (w controlRuntimeFrameWord) regionReference() (*controlRegion, error) {
	if _, err := w.checked(); err != nil {
		return nil, err
	}
	if w.kind != controlRuntimeFrameRegion || w.region == nil {
		return nil, errControlRuntimeCallbackFrame
	}
	return w.region, nil
}

type controlRuntimeFramePointerBits interface {
	CallbackRegionAddressBits(*controlRegion) (uint32, bool)
	CallbackRegionBlockAddressBits(*controlRegionBlock) (uint32, bool)
}

type controlRuntimeCallbackFrame struct {
	words       [54]controlRuntimeFrameWord
	regions     [3]controlRegion
	regionBound [3]bool
	regionAlive [3]bool

	regionDataWords [3]controlRuntimeFrameWord
	pointerBits     controlRuntimeFramePointerBits
}

func controlRuntimeFrameIndex(offset int32) (int, error) {
	if offset < -0x68 || offset >= 0x70 || offset&3 != 0 {
		return 0, errControlRuntimeCallbackFrame
	}
	return int((offset + 0x68) / 4), nil
}
func (f *controlRuntimeCallbackFrame) readWord(offset int32) (controlRuntimeFrameWord, error) {
	index, err := controlRuntimeFrameIndex(offset)
	if f == nil || err != nil {
		return controlRuntimeFrameWord{}, errControlRuntimeCallbackFrame
	}
	if r, field, slot, ok := f.projectedRegionWord(offset); ok {
		return f.readRegionWord(r, field, slot)
	}
	return f.words[index].checked()
}
func (f *controlRuntimeCallbackFrame) readRaw32(offset int32) (uint32, error) {
	word, err := f.readWord(offset)
	if err != nil {
		return 0, err
	}
	return word.raw32()
}
func (f *controlRuntimeCallbackFrame) storeWord(offset int32, word controlRuntimeFrameWord) error {
	index, err := controlRuntimeFrameIndex(offset)
	if f == nil || err != nil {
		return errControlRuntimeCallbackFrame
	}
	word, err = word.checked()
	if err != nil {
		return err
	}
	if r, field, slot, ok := f.projectedRegionWord(offset); ok {
		return f.storeRegionWord(r, field, slot, word)
	}
	f.words[index] = word
	return nil
}
func (f *controlRuntimeCallbackFrame) storeRaw32(offset int32, bits uint32) error {
	return f.storeWord(offset, controlRuntimeKnownWord(bits))
}

type controlRuntimeCallbackPointReader interface {
	ReadRuntimePointX() (int32, error)
	ReadRuntimePointY() (int32, error)
}
type controlRuntimeCallbackPointView struct {
	frame  *controlRuntimeCallbackFrame
	offset int32
}

func (p controlRuntimeCallbackPointView) ReadRuntimePointX() (int32, error) {
	word, err := p.frame.readRaw32(p.offset)
	return int32(word), err
}
func (p controlRuntimeCallbackPointView) ReadRuntimePointY() (int32, error) {
	word, err := p.frame.readRaw32(p.offset + 4)
	return int32(word), err
}
func (p controlRuntimeCallbackPointView) StoreRuntimePointX(value int32) error {
	return p.frame.storeRaw32(p.offset, uint32(value))
}
func (p controlRuntimeCallbackPointView) StoreRuntimePointY(value int32) error {
	return p.frame.storeRaw32(p.offset+4, uint32(value))
}

type controlRuntimeCallbackRectView struct {
	frame  *controlRuntimeCallbackFrame
	offset int32
}

func (r controlRuntimeCallbackRectView) ReadRuntimeBounds() (ControlBounds, error) {
	var values [4]int32
	for i := range values {
		word, err := r.frame.readRaw32(r.offset + int32(i)*4)
		if err != nil {
			return ControlBounds{}, err
		}
		values[i] = int32(word)
	}
	return ControlBounds{Left: values[0], Top: values[1], Right: values[2], Bottom: values[3]}, nil
}
func (r controlRuntimeCallbackRectView) StoreRuntimeBoundsWord(offset, bits uint32) error {
	if offset > 12 || offset&3 != 0 {
		return errControlRuntimeCallbackFrame
	}
	return r.frame.storeRaw32(r.offset+int32(offset), bits)
}

type controlRuntimeCallbackStateView struct {
	frame  *controlRuntimeCallbackFrame
	offset int32
}

func (s controlRuntimeCallbackStateView) ReadCallbackStateWord(offset uint32) (uint32, error) {
	if offset >= 0x38 || offset&3 != 0 {
		return 0, errControlRuntimeCallbackFrame
	}
	return s.frame.readRaw32(s.offset + int32(offset))
}
func (s controlRuntimeCallbackStateView) StoreCallbackStateWord(offset, bits uint32) {
	if offset >= 0x38 || offset&3 != 0 {
		panic(errControlRuntimeCallbackFrame)
	}
	if err := s.frame.storeRaw32(s.offset+int32(offset), bits); err != nil {
		panic(err)
	}
}
func (s controlRuntimeCallbackStateView) CallbackStateLink10() controlRuntimeCallbackStateLink {
	word, err := s.frame.readWord(s.offset + 0x10)
	if err != nil {
		panic(err)
	}
	if word.kind == controlRuntimeFrameLink {
		return word.link
	}
	if word.known && word.bits == 0 {
		return nil
	}

	panic(errControlRuntimeCallbackFrame)
}
func (s controlRuntimeCallbackStateView) StoreCallbackStateLink10(link controlRuntimeCallbackStateLink, bits uint32, known bool) error {
	if link == nil {
		if known && bits != 0 {
			return errControlRuntimeCallbackFrame
		}
		bits, known = 0, true
	}
	return s.frame.storeWord(s.offset+0x10, controlRuntimeFrameWord{
		bits: bits, known: known, kind: controlRuntimeFrameLink, link: link,
	})
}
