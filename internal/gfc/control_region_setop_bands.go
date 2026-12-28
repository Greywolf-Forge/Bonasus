package gfc

func (r *controlRegion) emitSubtract(mem controlRegionStorage, a []controlRegionRect, ai, ae uint32, b []controlRegionRect, bi, be uint32, top, bottom int32) {
	left := a[ai].left
	for ai != ae && bi != be {
		if b[bi].right <= left {
			bi++
			continue
		}
		if b[bi].left <= left {
			left = b[bi].right
			if left >= a[ai].right {
				ai++
				if ai == ae {
					return
				}
				left = a[ai].left
			} else {
				bi++
			}
			continue
		}
		if b[bi].left < a[ai].right {
			out := r.prepareAppend(mem)
			*out = controlRegionRect{left, top, b[bi].left, bottom}
			r.count++
			left = b[bi].right
			if left >= a[ai].right {
				ai++
				if ai == ae {
					return
				}
				left = a[ai].left
			} else {
				bi++
			}
			continue
		}
		if a[ai].right > left {
			out := r.prepareAppend(mem)
			*out = controlRegionRect{left, top, a[ai].right, bottom}
			r.count++
		}
		ai++
		if ai == ae {
			return
		}
		left = a[ai].left
	}

	for ai != ae {
		out := r.prepareAppend(mem)
		*out = controlRegionRect{left, top, a[ai].right, bottom}
		r.count++
		ai++
		if ai != ae {
			left = a[ai].left
		}
	}
}

func (r *controlRegion) emitIntersection(mem controlRegionStorage, a []controlRegionRect, ai, ae uint32, b []controlRegionRect, bi, be uint32, top, bottom int32) {
	for ai != ae && bi != be {
		left, right := max(a[ai].left, b[bi].left), min(a[ai].right, b[bi].right)
		if left < right {
			out := r.prepareAppend(mem)
			*out = controlRegionRect{left, top, right, bottom}
			r.count++
		}
		ar, br := a[ai].right, b[bi].right
		if ar <= br {
			ai++
		}
		if br <= ar {
			bi++
		}
	}
}
