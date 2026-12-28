package gfc

func (r *controlRegion) unionLocal(mem controlRegionStorage, src *controlRegion) {
	if r == src || src.count == 0 {
		return
	}
	if src.count > 1 {
		panic("control region local union requires source count<=1")
	}
	r.unionRegion(mem, src)
}

func (r *controlRegion) unionRegion(mem controlRegionStorage, src *controlRegion) {
	if r == src || src.count == 0 {
		return
	}
	if r.count == 0 {
		r.assignRegion(mem, src)
		return
	}
	a, b := r.box[0], src.box[0]
	if r.count == 1 && a.left <= b.left && a.right >= b.right &&
		a.top <= b.top && a.bottom >= b.bottom {
		return
	}
	if src.count == 1 && b.left <= a.left && b.right >= a.right &&
		b.top <= a.top && b.bottom >= a.bottom {
		r.assignRegion(mem, src)
		return
	}
	r.sweepRegions(mem, src, controlRegionUnion)

	r.box[0].left = min(r.box[0].left, src.box[0].left)
	r.box[0].top = min(r.box[0].top, src.box[0].top)
	r.box[0].right = max(r.box[0].right, src.box[0].right)
	r.box[0].bottom = max(r.box[0].bottom, src.box[0].bottom)
}
