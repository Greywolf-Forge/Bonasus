package winnls

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	ErrInvalidData     = errors.New("winnls: invalid data")
	ErrTruncated       = errors.New("winnls: truncated data")
	ErrUnsupported     = errors.New("winnls: unsupported data or operation")
	ErrIncompleteInput = errors.New("winnls: incomplete multibyte unit")
	ErrUninitialized   = errors.New("winnls: uninitialized data owner")
)

func region(data []byte, offset, size uint64, part string) ([]byte, error) {
	if offset > uint64(len(data)) || size > uint64(len(data))-offset {
		return nil, fmt.Errorf("%w: %s", ErrTruncated, part)
	}
	return data[int(offset):int(offset+size)], nil
}

func readWord(data []byte, offset uint64, part string) (uint16, error) {
	b, err := region(data, offset, 2, part)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(b), nil
}

func tableWord(data []byte, index int) uint16 {
	return binary.LittleEndian.Uint16(data[index*2 : index*2+2])
}
