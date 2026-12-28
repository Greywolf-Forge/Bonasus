package gfc

func controlRegionBoxesDisjoint(a, b controlRegionRect) bool {
	return a.right <= b.left || a.left >= b.right || a.bottom <= b.top || a.top >= b.bottom
}

func (r *controlRegion) subtractRegion(mem controlRegionStorage, src *controlRegion) {
	if r.count == 0 || src.count == 0 || controlRegionBoxesDisjoint(r.box[0], src.box[0]) {
		return
	}
	a, b := r.box[0], src.box[0]
	if src.count == 1 && b.left <= a.left && b.right >= a.right &&
		b.top <= a.top && b.bottom >= a.bottom {
		r.resetEmpty(mem, 0)
		return
	}
	r.sweepRegions(mem, src, controlRegionSubtract)
	r.rebuildBounds()
}

func (r *controlRegion) subtractInclusive(mem controlRegionStorage, b ControlBounds) {
	if b.Left > b.Right || b.Top > b.Bottom {
		return
	}
	var local controlRegion
	local.initEmpty()
	local.assignInclusive(mem, b)
	r.subtractRegion(mem, &local)
	local.disposeStorage(mem)
}

func (r *controlRegion) intersectRegion(mem controlRegionStorage, src *controlRegion) {
	a, b := r.box[0], src.box[0]
	if r.count == 0 || src.count == 0 || controlRegionBoxesDisjoint(a, b) {
		r.resetEmpty(mem, 0)
		return
	}
	if r.count == 1 && src.count == 1 {
		ar, ab, br, bb := a.right-1, a.bottom-1, b.right-1, b.bottom-1
		out := ControlBounds{0, 0, -1, -1}
		if ab >= b.top && bb >= a.top && br >= a.left && ar >= b.left {
			out = ControlBounds{max(a.left, b.left), max(a.top, b.top), min(ar, br), min(ab, bb)}
		}
		r.assignInclusive(mem, out)
		return
	}
	r.sweepRegions(mem, src, controlRegionIntersection)
	r.rebuildBounds()
}

func (r *controlRegion) intersectInclusive(mem controlRegionStorage, b ControlBounds) {
	var local controlRegion
	local.initEmpty()
	local.assignInclusive(mem, b)
	r.intersectRegion(mem, &local)
	local.disposeStorage(mem)
}

func (r *controlRegion) rebuildBounds() {
	if r.count == 0 {
		r.box[0] = controlRegionRect{}
		return
	}
	first, last := r.data.rects[0], r.data.rects[r.count-1]
	r.box[0].right = last.right
	r.box[0].left = first.left
	r.box[0].top = first.top
	r.box[0].bottom = last.bottom
	for i := uint32(0); i < r.count; i++ {
		r.box[0].left = min(r.box[0].left, r.data.rects[i].left)
		r.box[0].right = max(r.box[0].right, r.data.rects[i].right)
	}
}
