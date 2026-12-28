package gfc

func (r *controlRegion) reserveAssignment(mem controlRegionStorage, want uint32) {
	oldCapacity, marker := r.rawHeader&0x7fffffff, r.rawHeader&0x80000000
	if int32(want) <= int32(oldCapacity) && (marker != 0 || oldCapacity <= want<<1) {
		return
	}
	old := r.data
	r.rawHeader = want
	size := want << 4
	var next *controlRegionBlock
	if old == &r.inline {
		next = controlRegionPhysicalBlock(mem.Allocate(size), size)
	} else {
		next = controlRegionPhysicalBlock(mem.Reallocate(old, size), size)
	}
	r.rawHeader |= marker
	r.data = next
}

func (r *controlRegion) assignRegion(mem controlRegionStorage, src *controlRegion) {
	if r == src {
		return
	}
	if src.count == 0 {
		r.resetEmpty(mem, 0)
		return
	}
	if src.count == 1 {
		r.assignHalfOpen(mem, src.box[0])
		return
	}
	r.count = src.count
	r.box[0].left = src.box[0].left
	r.box[0].right = src.box[0].right
	r.box[0].top = src.box[0].top
	r.box[0].bottom = src.box[0].bottom
	r.reserveAssignment(mem, r.count)
	copy(r.data.rects[:r.count], src.data.rects[:r.count])
}
