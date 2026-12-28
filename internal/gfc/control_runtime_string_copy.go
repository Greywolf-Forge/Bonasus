package gfc

import "encoding/binary"

func (s *controlRuntimeString) storedLength() uint32 {
	return binary.LittleEndian.Uint32(s.block.bytes[:4])
}

func controlRuntimeStringAllocationSize(n uint32) uint32 {
	if n > 0xfffffff0 {
		panic(errControlRuntimeString)
	}
	return (n + 15) &^ uint32(7)
}

func (s *controlRuntimeString) reset(mem controlRuntimeStringStorage, sentinel *controlRuntimeStringBlock) {
	if sentinel == nil {
		panic(errControlRuntimeString)
	}
	if s.block != sentinel {
		s.dispose(mem, sentinel)
		s.block = sentinel
	}
}

func (s *controlRuntimeString) prefixInto(mem controlRuntimeStringStorage, dst *controlRuntimeString, count uint32, sentinel *controlRuntimeStringBlock) uint32 {
	if sentinel == nil || count > 0x7fffffff {
		panic(errControlRuntimeString)
	}
	n := s.storedLength()
	if n == 0 || count == 0 {
		dst.reset(mem, sentinel)
		return 0
	}
	if n > count {
		n = count
	}
	size := controlRuntimeStringAllocationSize(n)
	dst.reset(mem, sentinel)
	block := mem.AllocateRuntimeString(size)
	if block != nil {
		if uint64(len(block.bytes)) < uint64(size) {
			panic(errControlRuntimeString)
		}
		copy(block.bytes[4:4+n], s.block.bytes[4:4+n])
		binary.LittleEndian.PutUint32(block.bytes[4+n:8+n], 0)
		binary.LittleEndian.PutUint32(block.bytes[:4], n)
		dst.block = block
	}
	return dst.storedLength()
}

func (s *controlRuntimeString) initCopy(mem controlRuntimeStringStorage, input *controlRuntimeString, sentinel *controlRuntimeStringBlock) {
	if sentinel == nil {
		panic(errControlRuntimeString)
	}
	n := input.storedLength()
	if n == 0 {
		s.block = sentinel
		return
	}
	size := controlRuntimeStringAllocationSize(n)
	s.block = mem.AllocateRuntimeString(size)
	if s.block == nil {
		s.block = sentinel
		return
	}
	if uint64(len(s.block.bytes)) < uint64(size) {
		panic(errControlRuntimeString)
	}
	copy(s.block.bytes[:n+8], input.block.bytes[:n+8])
	binary.LittleEndian.PutUint32(s.block.bytes[4+n:8+n], 0)
}

func (s *controlRuntimeString) equalRounded(operand []byte, count uint32) bool {
	if count == 0 {
		return true
	}
	if count > 0xfffffffc {
		panic(errControlRuntimeString)
	}
	block := s.block
	rounded := uint64((count + 3) &^ uint32(3))
	for offset := uint64(0); offset < rounded; offset += 4 {
		left := binary.LittleEndian.Uint32(operand[offset : offset+4])
		right := binary.LittleEndian.Uint32(block.bytes[4+offset : 8+offset])
		if left != right {
			return false
		}
	}
	return true
}
