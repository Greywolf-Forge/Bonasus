package gfc

import "encoding/binary"

type controlRegionBitmapBlock struct {
	bytes []byte
}

type controlRegionBitmapStorage interface {
	AllocateBitmap(byteSize uint32) *controlRegionBitmapBlock
	FreeBitmap(block *controlRegionBitmapBlock)
}

func controlRegionBitmapPhysicalBlock(b *controlRegionBitmapBlock, size uint32) *controlRegionBitmapBlock {
	if b == nil || uint64(len(b.bytes)) < uint64(size) {
		panic(errControlRectVectorStorage)
	}
	return b
}

func (b *controlRegionBitmapBlock) test(index uint32) bool {
	word := binary.LittleEndian.Uint32(b.bytes[(index>>5)*4:])
	return word&(uint32(1)<<(index&31)) != 0
}

func (b *controlRegionBitmapBlock) set(index uint32) {
	offset := (index >> 5) * 4
	word := binary.LittleEndian.Uint32(b.bytes[offset:])
	binary.LittleEndian.PutUint32(b.bytes[offset:], word|(uint32(1)<<(index&31)))
}

func (r *controlRegion) exportInclusiveNilClip(vectorMem controlRectVectorStorage, bitmapMem controlRegionBitmapStorage, out *controlRectVector) uint32 {
	if out == nil {
		return 0
	}
	out.clear(vectorMem)
	initialCount := r.count
	if initialCount == 0 {
		return 0
	}
	if initialCount == 1 {
		box := r.box[0]
		out.appendExported(vectorMem, ControlBounds{box.left, box.top, box.right - 1, box.bottom - 1})
		return 1
	}
	if initialCount > 0x07ffffff {
		panic(errControlRectVectorStorage)
	}
	zeroBytes := (initialCount >> 3) + 1
	bitmap := controlRegionBitmapPhysicalBlock(bitmapMem.AllocateBitmap(zeroBytes+3), zeroBytes+3)
	clear(bitmap.bytes[:zeroBytes])

	out.reserveEmpty(vectorMem, r.count)
	countAfterReserve := r.count

	type cursor struct {
		block  *controlRegionBlock
		offset uint32
	}
	end := cursor{r.data, countAfterReserve << 4}
	var emitted uint32
	for i, offset := uint32(0), uint32(0); i < r.count; i, offset = i+1, offset+16 {
		if bitmap.test(i) {
			continue
		}
		block := r.data
		current := block.rects[offset>>4]
		left, top, right, bottom := current.left, current.top, current.right, current.bottom
		candidate := cursor{block, offset + 16}
		for candidate != end {
			q := candidate.block.rects[candidate.offset>>4]
			if bottom > q.top || left > q.left {
				candidate.offset += 16
				continue
			}
			if bottom != q.top || left != q.left || right != q.right {
				break
			}
			bottom = q.bottom

			if candidate.block != r.data {
				panic(errControlRectVectorStorage)
			}
			bitmap.set(uint32(int32(candidate.offset) >> 4))

		}
		out.appendExported(vectorMem, ControlBounds{left, top, right - 1, bottom - 1})
		emitted++
	}
	bitmapMem.FreeBitmap(bitmap)
	out.finishExportSize(emitted)
	return emitted
}
