// SPDX-License-Identifier: MIT

package nap

import (
	"encoding/binary"
	"fmt"
	"io"
)

func (header NIFContainerHeader) OrderedRecordTypes() ([]string, error) {
	types := make([]string, len(header.RecordTypeIndices))
	for index, typeIndex := range header.RecordTypeIndices {
		if int(typeIndex) >= len(header.RecordTypeTable) {
			return nil, fmt.Errorf(
				"record %d type index %d outside type table size %d",
				index,
				typeIndex,
				len(header.RecordTypeTable),
			)
		}
		types[index] = header.RecordTypeTable[typeIndex]
	}
	return types, nil
}

type nifPayload struct {
	data   []byte
	offset int
}

func (cursor *nifPayload) remaining() int {
	if cursor.offset >= len(cursor.data) {
		return 0
	}
	return len(cursor.data) - cursor.offset
}

func (cursor *nifPayload) take(size int) ([]byte, error) {
	if size < 0 || size > cursor.remaining() {
		return nil, io.ErrUnexpectedEOF
	}
	start := cursor.offset
	cursor.offset += size
	return cursor.data[start:cursor.offset], nil
}

func (cursor *nifPayload) u8() (uint8, error) {
	data, err := cursor.take(1)
	if err != nil {
		return 0, err
	}
	return data[0], nil
}

func (cursor *nifPayload) u16() (uint16, error) {
	data, err := cursor.take(2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(data), nil
}

func (cursor *nifPayload) u32() (uint32, error) {
	data, err := cursor.take(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(data), nil
}

func (cursor *nifPayload) sizedString() (string, error) {
	size, err := cursor.u32()
	if err != nil {
		return "", err
	}
	if uint64(size) > uint64(cursor.remaining()) {
		return "", io.ErrUnexpectedEOF
	}
	data, err := cursor.take(int(size))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (p *nifPayload) i32() (int32, error) { v, e := p.u32(); return int32(v), e }
