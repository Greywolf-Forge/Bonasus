package gfc

func (r *controlRegion) initCopy(mem controlRegionStorage, src *controlRegion) {
	r.inline.rects = r.box[:]
	switch src.count {
	case 0:
		r.initEmpty()
	case 1:
		r.rawHeader = 0
		r.count = 1
		r.data = &r.inline
		r.box[0].left = src.box[0].left
		r.box[0].right = src.box[0].right
		r.box[0].top = src.box[0].top
		r.box[0].bottom = src.box[0].bottom
	default:
		size := src.count << 4
		r.data = controlRegionPhysicalBlock(mem.Allocate(size), size)
		r.count = src.count
		r.rawHeader = src.count
		r.box[0].left = src.box[0].left
		r.box[0].right = src.box[0].right
		r.box[0].top = src.box[0].top
		r.box[0].bottom = src.box[0].bottom
		copy(r.data.rects[:src.count], src.data.rects[:src.count])
	}
}

func (r *controlRegion) equalsRegion(other *controlRegion) bool {
	if r.count != other.count {
		return false
	}
	if r.count == 0 {
		return true
	}
	a, b := r.box[0], other.box[0]
	if a.left != b.left || a.right != b.right || a.top != b.top || a.bottom != b.bottom {
		return false
	}
	for i := uint32(0); i < r.count; i++ {
		a, b = r.data.rects[i], other.data.rects[i]
		if a.left != b.left || a.right != b.right || a.top != b.top || a.bottom != b.bottom {
			return false
		}
	}
	return true
}

func (r *controlRegion) area32() uint32 {
	var area uint32
	for i := uint32(0); i < r.count; i++ {
		p := r.data.rects[i]
		area += uint32(p.bottom-p.top) * uint32(p.right-p.left)
	}
	return area
}
