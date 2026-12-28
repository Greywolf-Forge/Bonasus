package save

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

type MapSign struct {
	X, Y, Owner int32
	Caption     []uint16
}

func ReadSignBlock(data []byte) ([]MapSign, int, error) {
	return readSignBlock(data, true)
}

func readSignBlock(data []byte, keep bool) ([]MapSign, int, error) {
	r := NewReader(data)
	header, err := r.Take(8)
	if err != nil {
		return nil, 0, errors.New("truncated Sign manager")
	}
	count := binary.LittleEndian.Uint32(header[4:])

	if count > math.MaxInt32 || uint64(count) > uint64(r.Left())/20 {
		return nil, 0, errors.New("Sign count exceeds source")
	}
	var rows []MapSign
	if keep {
		rows = make([]MapSign, 0, int(count))
	}
	for range count {
		row, err := r.Take(20)
		if err != nil {
			return nil, 0, errors.New("truncated Sign record")
		}
		units := binary.LittleEndian.Uint32(row[16:])
		if units > math.MaxInt32 {
			return nil, 0, errors.New("negative Sign caption extent")
		}
		raw, err := r.Take(uint64(units) * 2)
		if err != nil {
			return nil, 0, errors.New("truncated Sign caption")
		}
		if !keep {
			continue
		}
		n := 0
		for n < len(raw)/2 && binary.LittleEndian.Uint16(raw[n*2:]) != 0 {
			n++
		}
		sign := MapSign{
			X:       int32(binary.LittleEndian.Uint32(row[4:])),
			Y:       int32(binary.LittleEndian.Uint32(row[8:])),
			Owner:   int32(binary.LittleEndian.Uint32(row[12:])),
			Caption: make([]uint16, n),
		}
		for i := range sign.Caption {
			sign.Caption[i] = binary.LittleEndian.Uint16(raw[i*2:])
		}
		rows = append(rows, sign)
	}
	return rows, len(data) - r.Left(), nil
}

func EncodeSignBlock(signs []MapSign) ([]byte, error) {
	if len(signs) > math.MaxInt32 {
		return nil, errors.New("Sign count exceeds BTS int32")
	}
	size := uint64(8) + uint64(len(signs))*20
	for _, sign := range signs {
		if len(sign.Caption) > math.MaxInt32 || slices.Contains(sign.Caption, 0) {
			return nil, errors.New("Sign writer requires a committed caption")
		}
		size += uint64(len(sign.Caption)) * 2
		if size > uint64(math.MaxInt) {
			return nil, errors.New("Sign archive exceeds addressable memory")
		}
	}
	if size > uint64(math.MaxInt) {
		return nil, errors.New("Sign archive exceeds addressable memory")
	}
	out := make([]byte, 0, int(size))
	word := func(value uint32) { out = binary.LittleEndian.AppendUint32(out, value) }
	word(0)
	word(uint32(len(signs)))
	for _, sign := range signs {
		word(0)
		word(uint32(sign.X))
		word(uint32(sign.Y))
		word(uint32(sign.Owner))
		word(uint32(len(sign.Caption)))
		for _, unit := range sign.Caption {
			out = binary.LittleEndian.AppendUint16(out, unit)
		}
	}
	return out, nil
}

func ReplaceSignBlock(data []byte, signs []MapSign) ([]byte, error) {
	_, end, err := readSignBlock(data, false)
	if err != nil {
		return nil, err
	}
	out, err := EncodeSignBlock(signs)
	if err != nil {
		return nil, err
	}
	if len(data)-end > math.MaxInt-len(out) {
		return nil, errors.New("interface archive exceeds addressable memory")
	}
	out = slices.Grow(out, len(data)-end)
	return append(out, data[end:]...), nil
}
