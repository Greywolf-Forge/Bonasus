// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"
)

type currentKeyData struct {
	life                          currentAnimationLifetime
	record                        int
	track                         KFTrack
	point3Source                  *currentPoint3Source
	loaded, payloadPresent, freed bool
	stride                        uint8
	strideKnown                   bool
	pending                       *currentTransformKeyLoad

	floatTCB      []currentFloatTCB
	floatTCBKnown []uint8
}

func isCurrentPhysicalKeyDataKind(kind string) bool {
	return kind == "NiFloatData" || kind == "NiBoolData" || kind == "NiColorData" || kind == "NiPosData"
}
func newCurrentKeyData(kind string) (*currentKeyData, error) {
	if !isCurrentPhysicalKeyDataKind(kind) {
		return nil, unsupportedCurrent("CURRENT %s key Data factory is not qualified", kind)
	}
	return &currentKeyData{life: currentAnimationLifetime{kind: kind}, record: -1,

		strideKnown: kind != "NiColorData"}, nil
}
func (d *currentKeyData) retain() error {
	if d == nil {
		return nil
	}
	return d.life.retain()
}
func (d *currentKeyData) release() error {
	if d == nil {
		return nil
	}
	return d.life.release(func() error {
		if d.pending != nil && d.pending.floating != nil {
			return unsupportedCurrent("SOURCE FloatData terminal cannot unwind a retained Load/Fill frame")
		}
		if d.life.phase == 0 {
			if d.payloadPresent {
				switch d.life.kind {
				case "NiFloatData":
					if _, err := currentKeyDataStride(d.life.kind, d.track.Mode); err != nil {
						return err
					}
				case "NiColorData", "NiPosData":
					if _, err := currentKeyDataStride(d.life.kind, d.track.Mode); err != nil {
						return err
					}
				case "NiBoolData":

				default:
					return unsupportedCurrent("CURRENT %s typed key Data delete is missing", d.life.kind)
				}
				d.freed = true
			}
			d.life.phase = 1
		}
		d.life.retired = true
		return nil
	})
}
func currentKeyDataStride(kind string, mode uint32) (uint8, error) {
	switch kind {
	case "NiFloatData":
		switch mode {
		case 1, 5:
			return 8, nil
		case 2:
			return 16, nil
		case 3:
			return 28, nil
		}
	case "NiBoolData":
		if mode == 5 {
			return 8, nil
		}
	case "NiPosData":

		switch mode {
		case 1:
			return 16, nil
		case 2:
			return 64, nil
		case 3:
			return 76, nil
		}
	case "NiColorData":
		if mode == 1 || mode == 5 {
			return 20, nil
		}
	}
	return 0, unsupportedCurrent("CURRENT %s key mode %d has no qualified Load/delete dispatch", kind, mode)
}

type CurrentKeyDataReference struct{ data *currentKeyData }

func (r CurrentKeyDataReference) IsNull() bool { return r.data == nil }
func (r CurrentKeyDataReference) Kind() string {
	if r.data == nil {
		return ""
	}
	return r.data.life.kind
}
func (r CurrentKeyDataReference) Retain() error  { return r.data.retain() }
func (r CurrentKeyDataReference) Release() error { return r.data.release() }
func (r CurrentKeyDataReference) ReferenceCount() (uint32, error) {
	if r.data == nil {
		return 0, nil
	}
	if r.data.life.snapshot {
		return 0, unsupportedCurrent("key Data snapshot has no native reference count")
	}
	return r.data.life.references, nil
}

func (r CurrentKeyDataReference) Track() (*KFTrack, error) {
	if r.data == nil {
		return nil, nil
	}
	if !r.data.loaded || (!r.data.life.snapshot && r.data.life.terminal) {
		return nil, unsupportedCurrent("CURRENT key Data is incomplete or terminal")
	}
	return &r.data.track, nil
}

func (r CurrentKeyDataReference) Stride() (uint8, bool, error) {
	if r.data == nil {
		return 0, false, nil
	}
	if !r.data.loaded || (!r.data.life.snapshot && r.data.life.terminal) {
		return 0, false, unsupportedCurrent("CURRENT key Data is incomplete or terminal")
	}
	return r.data.stride, r.data.strideKnown, nil
}

func (r CurrentKeyDataReference) CopyNative() (CurrentKeyDataReference, error) {
	if r.data != nil && (r.data.life.snapshot || r.data.life.terminal) {
		return CurrentKeyDataReference{}, unsupportedCurrent("native key Data copy requires a live physical source")
	}
	return r, nil
}

type CurrentKeyDataSlot struct {
	data          *currentKeyData
	pendingRetain bool
	released      bool
}

func (s *CurrentKeyDataSlot) Borrow() CurrentKeyDataReference {
	if s == nil {
		return CurrentKeyDataReference{}
	}
	return CurrentKeyDataReference{s.data}
}
func (s *CurrentKeyDataSlot) finishRetain() error {
	if s.pendingRetain {
		if err := s.data.retain(); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	return nil
}
func (s *CurrentKeyDataSlot) Set(ref CurrentKeyDataReference) error {
	if s == nil {
		return errors.New("nil CURRENT key Data strong slot")
	}
	if s.released {
		return unsupportedCurrent("CURRENT key Data slot was destroyed")
	}
	if err := s.finishRetain(); err != nil {
		return err
	}
	if s.data == ref.data {
		if s.data != nil && s.data.life.terminal {
			return unsupportedCurrent("CURRENT key Data slot is pending retirement")
		}
		return nil
	}
	if ref.data != nil && (ref.data.life.snapshot || ref.data.life.terminal) {
		return unsupportedCurrent("CURRENT key Data store requires a live physical source")
	}
	if err := s.data.release(); err != nil {
		return err
	}
	s.data = ref.data
	if s.data != nil {
		s.pendingRetain = true
		return s.finishRetain()
	}
	return nil
}
func (s *CurrentKeyDataSlot) Clear() error { return s.Set(CurrentKeyDataReference{}) }

func (s *CurrentKeyDataSlot) Release() error {
	if s == nil || s.released {
		return nil
	}
	if err := s.finishRetain(); err != nil {
		return err
	}
	if err := s.data.release(); err != nil {
		return err
	}
	s.released = true
	return nil
}

type CurrentKeyDataSnapshot struct {
	copied map[*currentKeyData]*currentKeyData
}

func (s *CurrentKeyDataSnapshot) Reference(ref CurrentKeyDataReference) CurrentKeyDataReference {
	if ref.data == nil {
		return CurrentKeyDataReference{}
	}
	if s.copied == nil {
		s.copied = make(map[*currentKeyData]*currentKeyData)
	}
	if copy := s.copied[ref.data]; copy != nil {
		return CurrentKeyDataReference{copy}
	}
	copy := *ref.data
	copy.life.references, copy.life.snapshot = 0, true
	copy.track.Keys = slices.Clone(ref.data.track.Keys)
	copy.floatTCB = slices.Clone(ref.data.floatTCB)
	copy.floatTCBKnown = slices.Clone(ref.data.floatTCBKnown)
	if ref.data.point3Source != nil {
		view := *ref.data.point3Source
		view.keys = &copy.track
		view.derived = slices.Clone(view.derived)
		view.tcb = slices.Clone(view.tcb)
		copy.point3Source = &view
	}
	if copy.pending != nil {
		p := *copy.pending
		if p.floating != nil {
			frame := *p.floating
			if frame.buffer != nil {
				buffer := *frame.buffer
				buffer.Keys = slices.Clone(buffer.Keys)
				frame.buffer = &buffer
			}
			frame.derived = slices.Clone(frame.derived)
			frame.known = slices.Clone(frame.known)
			p.floating = &frame
		}
		copy.pending = &p
	}
	s.copied[ref.data] = &copy
	return CurrentKeyDataReference{&copy}
}
func (s *currentSourceStream) keyDataForRecord(record int32) (CurrentKeyDataReference, error) {
	if record == -1 {
		return CurrentKeyDataReference{}, nil
	}
	if s == nil || record < 0 || int(record) >= len(s.records) {
		return CurrentKeyDataReference{}, errors.New("SOURCE key Data reference outside factory table")
	}
	d := s.records[record].keyData
	if d == nil {
		return CurrentKeyDataReference{}, unsupportedCurrent("SOURCE record %d has no qualified physical key Data", record)
	}
	return CurrentKeyDataReference{d}, nil
}
func (v CurrentSourceView) KeyDataForRecord(record int) (CurrentKeyDataReference, error) {
	if v.stream == nil || record < 0 || record >= len(v.stream.records) {
		return CurrentKeyDataReference{}, fmt.Errorf("SOURCE key Data record %d is outside the active table", record)
	}
	return v.stream.keyDataForRecord(int32(record))
}
