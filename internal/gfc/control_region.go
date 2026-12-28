package gfc

import "errors"

var errControlRegionStorage = errors.New("control region requires valid physical rectangle storage")

type controlRegionRect struct {
	left, top, right, bottom int32
}

type controlRegionBlock struct {
	rects []controlRegionRect
}

type controlRegionStorage interface {
	Allocate(byteSize uint32) *controlRegionBlock
	Reallocate(old *controlRegionBlock, byteSize uint32) *controlRegionBlock
	Free(old *controlRegionBlock)
}

type controlRegion struct {
	rawHeader uint32
	count     uint32
	box       [1]controlRegionRect
	inline    controlRegionBlock
	data      *controlRegionBlock
}

func (r *controlRegion) initEmpty() {
	r.rawHeader = 0
	r.count = 0
	r.box[0] = controlRegionRect{}
	r.inline.rects = r.box[:]
	r.data = &r.inline
}

func controlRegionPhysicalBlock(b *controlRegionBlock, byteSize uint32) *controlRegionBlock {
	if b == nil || uint64(len(b.rects))*16 < uint64(byteSize) {
		panic(errControlRegionStorage)
	}
	return b
}

func (r *controlRegion) releaseAssignableStorage(mem controlRegionStorage) {
	if r.rawHeader&0x7fffffff != 0 && r.rawHeader&0x80000000 == 0 {
		mem.Free(r.data)
		r.data = &r.inline
		r.rawHeader = 0
	}
}

func (r *controlRegion) assignInclusive(mem controlRegionStorage, b ControlBounds) {
	r.releaseAssignableStorage(mem)
	if b.Right-b.Left+1 <= 0 || b.Bottom-b.Top+1 <= 0 {
		r.count = 0
		r.box[0] = controlRegionRect{}
		return
	}
	r.count = 1
	r.box[0] = controlRegionRect{b.Left, b.Top, b.Right + 1, b.Bottom + 1}
}

func (r *controlRegion) assignHalfOpen(mem controlRegionStorage, b controlRegionRect) {
	r.releaseAssignableStorage(mem)
	if b.right-b.left <= 0 || b.bottom-b.top <= 0 {
		r.count = 0
		r.box[0] = controlRegionRect{}
		return
	}
	r.count = 1
	r.box[0] = b
}

func (r *controlRegion) resetEmpty(mem controlRegionStorage, keep uint32) {
	if r.rawHeader&0x7fffffff != 0 {
		if r.rawHeader&0x80000000 == 0 && byte(keep) == 0 {
			mem.Free(r.data)
			r.data = &r.inline
			r.rawHeader = 0
		} else {
			r.data.rects[0] = controlRegionRect{}
		}
	}
	r.count = 0
	r.box[0] = controlRegionRect{}
}

func (r *controlRegion) disposeStorage(mem controlRegionStorage) {
	if r.rawHeader&0x7fffffff != 0 {
		mem.Free(r.data)
	}
}

func (r *controlRegion) offset(dx, dy int32) {
	if dx == 0 && dy == 0 {
		return
	}
	for i := uint32(0); i < r.count; i++ {
		p := &r.data.rects[i]
		p.left += dx
		p.right += dx
		p.top += dy
		p.bottom += dy
	}
	if r.data != &r.inline {
		r.box[0].left += dx
		r.box[0].right += dx
		r.box[0].top += dy
		r.box[0].bottom += dy
	}
}

func (r *controlRegion) clipSingleInclusive(mem controlRegionStorage, b ControlBounds) {
	if r.count > 1 {
		panic("control region single intersection requires count<=1")
	}
	r.intersectInclusive(mem, b)
}
