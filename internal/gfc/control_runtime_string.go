package gfc

import (
	"encoding/binary"
	"errors"
)

var errControlRuntimeString = errors.New("runtime string requires a valid physical NUL-terminated borrow")

type controlRuntimeCStringView struct {
	bytes []byte
}

type controlRuntimeStringBlock struct {
	bytes []byte
}

type controlRuntimeString struct {
	block *controlRuntimeStringBlock
}

type controlRuntimeStringStorage interface {
	AllocateRuntimeString(uint32) *controlRuntimeStringBlock
	FreeRuntimeString(*controlRuntimeStringBlock)
}

func (s *controlRuntimeString) initCString(mem controlRuntimeStringStorage, input *controlRuntimeCStringView, sentinel *controlRuntimeStringBlock) {
	if sentinel == nil {
		panic(errControlRuntimeString)
	}
	if input == nil {
		s.block = sentinel
		return
	}
	var length uint64
	terminated := false
	for i, b := range input.bytes {
		if b == 0 {
			length, terminated = uint64(i), true
			break
		}
	}
	if !terminated || length > 0xfffffff0 {
		panic(errControlRuntimeString)
	}
	n := uint32(length)
	size := (n + 15) &^ uint32(7)
	s.block = mem.AllocateRuntimeString(size)
	if s.block == nil {
		s.block = sentinel
		return
	}
	if uint64(len(s.block.bytes)) < uint64(size) {
		panic(errControlRuntimeString)
	}
	binary.LittleEndian.PutUint32(s.block.bytes[:4], n)
	copy(s.block.bytes[4:4+n], input.bytes[:n])

	binary.LittleEndian.PutUint32(s.block.bytes[4+n:8+n], 0)
}

func (s *controlRuntimeString) payload() controlRuntimeCStringView {
	return controlRuntimeCStringView{bytes: s.block.bytes[4:]}
}

func (s *controlRuntimeString) dispose(mem controlRuntimeStringStorage, sentinel *controlRuntimeStringBlock) {
	if s.block != sentinel {
		mem.FreeRuntimeString(s.block)
	}
}
