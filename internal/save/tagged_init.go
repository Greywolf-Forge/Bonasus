package save

import (
	"errors"
	"fmt"
)

type TaggedInitHeader struct {
	Flags                uint32
	ClassMaps, TypeNames int
	DictionaryEntries    int
	Object               string
	PayloadOffset        int
}

func (h TaggedInitHeader) IsANDInit() bool {
	return h.Flags == 66 && (h.Object == "CvInitCore::write" || h.Object == "write")
}

func ReadTaggedInitHeader(data []byte) (TaggedInitHeader, error) {
	r := NewReader(data)
	flags, err := r.Word()
	if err != nil {
		return TaggedInitHeader{}, err
	}
	if flags&2 == 0 {
		return TaggedInitHeader{}, errors.New("InitCore has no tagged-format flag")
	}
	h := TaggedInitHeader{Flags: flags}
	for {
		marker, err := r.Word()
		if err != nil {
			return TaggedInitHeader{}, err
		}
		switch int32(marker) {
		case -3:
			cls, err := r.Word()
			if err != nil {
				return TaggedInitHeader{}, err
			}
			count, err := r.Word()
			if err != nil {
				return TaggedInitHeader{}, err
			}
			if int32(cls) < 0 || int32(count) < 0 || uint64(count)*4 > uint64(r.Left()) {
				return TaggedInitHeader{}, fmt.Errorf("invalid tagged class table %d with %d entries", cls, count)
			}
			for range count {
				if _, err := r.StringBytes(false); err != nil {
					return TaggedInitHeader{}, fmt.Errorf("tagged class %d: %w", cls, err)
				}
			}
			h.ClassMaps++
			h.TypeNames += int(count)
		case -1:
			entry, err := r.Take(9)
			if err != nil {
				return TaggedInitHeader{}, err
			}
			if _, err := r.Take(uint64(entry[8])); err != nil {
				return TaggedInitHeader{}, err
			}
			h.DictionaryEntries++
		case -2:
			entry, err := r.Take(2)
			if err != nil {
				return TaggedInitHeader{}, err
			}
			if entry[0] != 1 {
				return TaggedInitHeader{}, errors.New("expected tagged object start")
			}
			name, err := r.Take(uint64(entry[1]))
			if err != nil {
				return TaggedInitHeader{}, err
			}
			h.Object = string(name)
			h.PayloadOffset = len(data) - r.Left()
			return h, nil
		default:
			return TaggedInitHeader{}, fmt.Errorf("unexpected tagged record %d before first object", int32(marker))
		}
	}
}
