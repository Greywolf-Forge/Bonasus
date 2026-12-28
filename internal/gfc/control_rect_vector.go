package gfc

import "errors"

var errControlRectVectorStorage = errors.New("control rectangle vector requires admitted physical storage")

type controlRectVectorBlock struct {
	rects []ControlBounds
}

type controlRectVector struct {
	begin         *controlRectVectorBlock
	endBytes      uint32
	capacityBytes uint32
}

type controlRectVectorStorage interface {
	AllocateVector(byteSize uint32) *controlRectVectorBlock
	FreeVector(block *controlRectVectorBlock)
}

func controlRectVectorPhysicalBlock(b *controlRectVectorBlock, size uint32) *controlRectVectorBlock {
	if b == nil || uint64(len(b.rects))*16 < uint64(size) {
		panic(errControlRectVectorStorage)
	}
	return b
}

func (v *controlRectVector) clear(mem controlRectVectorStorage) {
	if v.begin != nil {
		mem.FreeVector(v.begin)
	}
	v.begin = nil
	v.endBytes = 0
	v.capacityBytes = 0
}

func (v *controlRectVector) size() uint32 {
	if v.begin == nil {
		return 0
	}
	return uint32(int32(v.endBytes) >> 4)
}

func (v *controlRectVector) capacity() uint32 {
	if v.begin == nil {
		return 0
	}
	return uint32(int32(v.capacityBytes) >> 4)
}

func (v *controlRectVector) reserveEmpty(mem controlRectVectorStorage, count uint32) {
	if v.begin != nil || v.endBytes != 0 || v.capacityBytes != 0 || count > 0x07ffffff {
		panic(errControlRectVectorStorage)
	}
	if count == 0 {
		return
	}
	size := count << 4
	block := controlRectVectorPhysicalBlock(mem.AllocateVector(size), size)
	v.capacityBytes = size
	v.endBytes = 0
	v.begin = block
}

func (v *controlRectVector) appendExported(mem controlRectVectorStorage, rect ControlBounds) {
	if v.begin != nil && v.size() < v.capacity() {
		v.begin.rects[v.endBytes>>4] = rect
		v.endBytes += 16
		return
	}
	if v.begin != nil || v.endBytes != 0 || v.capacityBytes != 0 {
		panic(errControlRectVectorStorage)
	}
	block := controlRectVectorPhysicalBlock(mem.AllocateVector(16), 16)

	block.rects[0] = rect
	v.capacityBytes = 16
	v.endBytes = 16
	v.begin = block
}

func (v *controlRectVector) finishExportSize(emitted uint32) {
	if v.size() < emitted {
		panic(errControlRectVectorStorage)
	}
	if emitted < v.size() {
		panic(errControlRectVectorStorage)
	}
}
