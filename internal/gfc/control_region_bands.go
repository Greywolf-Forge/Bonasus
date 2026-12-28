package gfc

func (r *controlRegion) prepareAppend(mem controlRegionStorage) *controlRegionRect {
	if int32(r.count) >= int32(r.rawHeader-1) {
		if r.data == &r.inline {
			r.rawHeader = r.count*2 + 1
			size := r.rawHeader << 4
			r.data = controlRegionPhysicalBlock(mem.Allocate(size), size)
		} else {
			r.rawHeader *= 2
			size := r.rawHeader << 4
			r.data = controlRegionPhysicalBlock(mem.Reallocate(r.data, size), size)
		}
	}

	return &r.data.rects[r.count]
}

func (r *controlRegion) emitOnly(mem controlRegionStorage, input []controlRegionRect, first, end uint32, top, bottom int32) {
	for first != end {
		p := &input[first]
		out := r.prepareAppend(mem)
		*out = controlRegionRect{p.left, top, p.right, bottom}
		r.count++
		first++
	}
}

func (r *controlRegion) emitUnionRect(mem controlRegionStorage, p *controlRegionRect, top, bottom int32) {
	if r.count != 0 {
		last := &r.data.rects[r.count-1]
		if last.top == top && last.bottom == bottom && last.right >= p.left {
			if last.right < p.right {
				last.right = p.right
			}
			return
		}
	}
	out := r.prepareAppend(mem)
	*out = controlRegionRect{p.left, top, p.right, bottom}
	r.count++
}

func (r *controlRegion) emitUnion(mem controlRegionStorage, a []controlRegionRect, ai, ae uint32, b []controlRegionRect, bi, be uint32, top, bottom int32) {
	for ai != ae && bi != be {
		if a[ai].left < b[bi].left {
			r.emitUnionRect(mem, &a[ai], top, bottom)
			ai++
		} else {
			r.emitUnionRect(mem, &b[bi], top, bottom)
			bi++
		}
	}
	for ai != ae {
		r.emitUnionRect(mem, &a[ai], top, bottom)
		ai++
	}
	for bi != be {
		r.emitUnionRect(mem, &b[bi], top, bottom)
		bi++
	}
}

func controlRegionBandEnd(input []controlRegionRect, first, end uint32) uint32 {
	top := input[first].top
	for first != end && input[first].top == top {
		first++
	}
	return first
}

func (r *controlRegion) coalesceBands(previousStart, currentStart uint32) uint32 {
	data, n := r.data.rects, r.count
	previousCount := currentStart - previousStart
	end := controlRegionBandEnd(data, currentStart, n)
	newCount := end - currentStart
	result := currentStart
	if end != n {
		result = n - 1
		for data[result-1].top == data[result].top {
			result--
		}
	}
	if newCount != previousCount || newCount == 0 {
		return result
	}
	if data[previousStart].bottom != data[currentStart].top {
		return result
	}
	for i := uint32(0); i < newCount; i++ {
		if data[previousStart+i].left != data[currentStart+i].left ||
			data[previousStart+i].right != data[currentStart+i].right {
			return result
		}
	}
	r.count = n - newCount
	for i := uint32(0); i < newCount; i++ {
		data[previousStart+i].bottom = data[currentStart+i].bottom
	}
	if end == n {
		return previousStart
	}
	to := currentStart
	for from := end; from != n; from++ {
		data[to] = data[from]
		to++
	}
	return result
}
