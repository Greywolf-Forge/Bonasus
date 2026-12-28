package gfc

func (r *controlRegion) firstBottomAfter(top int32) uint32 {
	first := uint32(0)
	n := int32(r.count<<4) >> 4
	for n > 0 {
		half := n >> 1
		mid := first + uint32(half)
		if r.data.rects[mid].bottom <= top {
			first = mid + 1
			n -= half + 1
		} else {
			n = half
		}
	}
	return first
}

func (r *controlRegion) classifyInclusive(b ControlBounds) uint32 {
	left, right := b.Left, b.Right+1
	top, bottom := b.Top, b.Bottom+1
	box := r.box[0]
	if r.count == 0 || box.right <= left || box.left >= right ||
		box.bottom <= top || box.top >= bottom {
		return 0
	}
	if r.count == 1 {
		if box.left <= left && box.right >= right && box.top <= top && box.bottom >= bottom {
			return 1
		}
		return 2
	}
	hasGap, hasInside := false, false
	for i := r.firstBottomAfter(top); i < r.count; i++ {
		p := r.data.rects[i]
		if p.bottom <= top {
			continue
		}
		if p.top > top {
			hasGap = true
			if hasInside {
				goto found
			}
			if p.top >= bottom {
				return 0
			}
			top = p.top
		}
		if p.right <= left {
			continue
		}
		if p.left > left {
			hasGap = true
			if hasInside {
				goto found
			}
		}
		if p.left < right {
			hasInside = true
			if hasGap {
				goto found
			}
		}
		if p.right < right {
			break
		}
		top = p.bottom
		if top >= bottom {
			break
		}
	}
	if !hasInside {
		return 0
	}
found:
	if top < bottom {
		return 2
	}
	return 1
}
