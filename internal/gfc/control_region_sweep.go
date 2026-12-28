package gfc

type controlRegionOperation uint8

const (
	controlRegionUnion controlRegionOperation = iota
	controlRegionSubtract
	controlRegionIntersection
)

func (r *controlRegion) sweepRegions(mem controlRegionStorage, src *controlRegion, op controlRegionOperation) {
	ac, bc := r.count, src.count
	a, b := r.data.rects[:ac], src.data.rects[:bc]
	oldData := r.data
	oldCapacity := r.rawHeader & 0x7fffffff
	oldMarker := r.rawHeader & 0x80000000

	r.count = 0
	r.rawHeader = max(ac, bc) * 2
	size := r.rawHeader << 4
	r.data = controlRegionPhysicalBlock(mem.Allocate(size), size)
	yBottom := min(r.box[0].top, src.box[0].top)
	previousStart := uint32(0)
	ai, bi := uint32(0), uint32(0)

	for ai != ac && bi != bc {
		currentStart := r.count
		ae := controlRegionBandEnd(a, ai, ac)
		be := controlRegionBandEnd(b, bi, bc)
		at, bt := a[ai].top, b[bi].top
		var overlapTop int32
		switch {
		case at < bt:
			top, bottom := max(yBottom, at), min(a[ai].bottom, bt)
			if top != bottom && op != controlRegionIntersection {
				r.emitOnly(mem, a, ai, ae, top, bottom)
			}
			overlapTop = b[bi].top
		case bt < at:
			top, bottom := max(yBottom, bt), min(b[bi].bottom, at)
			if top != bottom && op == controlRegionUnion {
				r.emitOnly(mem, b, bi, be, top, bottom)
			}
			overlapTop = a[ai].top
		default:
			overlapTop = at
		}
		if r.count != currentStart {
			previousStart = r.coalesceBands(previousStart, currentStart)
		}

		yBottom = min(b[bi].bottom, a[ai].bottom)
		currentStart = r.count
		if yBottom > overlapTop {
			switch op {
			case controlRegionUnion:
				r.emitUnion(mem, a, ai, ae, b, bi, be, overlapTop, yBottom)
			case controlRegionSubtract:
				r.emitSubtract(mem, a, ai, ae, b, bi, be, overlapTop, yBottom)
			case controlRegionIntersection:
				r.emitIntersection(mem, a, ai, ae, b, bi, be, overlapTop, yBottom)
			}
		}
		if r.count != currentStart {
			previousStart = r.coalesceBands(previousStart, currentStart)
		}
		if a[ai].bottom == yBottom {
			ai = ae
		}
		if b[bi].bottom == yBottom {
			bi = be
		}
	}

	currentStart := r.count
	if ai != ac {
		for op != controlRegionIntersection && ai != ac {
			ae := controlRegionBandEnd(a, ai, ac)
			r.emitOnly(mem, a, ai, ae, max(yBottom, a[ai].top), a[ai].bottom)
			ai = ae
		}
	} else {
		for op == controlRegionUnion && bi != bc {
			be := controlRegionBandEnd(b, bi, bc)
			r.emitOnly(mem, b, bi, be, max(yBottom, b[bi].top), b[bi].bottom)
			bi = be
		}
	}
	if r.count != currentStart {
		r.coalesceBands(previousStart, currentStart)
	}

	if oldMarker != 0 {
		if r.rawHeader < oldCapacity {
			r.rawHeader = oldCapacity
			size = r.rawHeader << 4
			r.data = controlRegionPhysicalBlock(mem.Reallocate(r.data, size), size)
		}
		r.rawHeader |= 0x80000000
	} else if r.count < r.rawHeader>>1 {
		if r.count != 0 {
			r.rawHeader = r.count
			size = r.rawHeader << 4
			r.data = controlRegionPhysicalBlock(mem.Reallocate(r.data, size), size)
		} else {
			mem.Free(r.data)
			r.rawHeader = 0
			r.data = &r.inline
			r.box[0] = controlRegionRect{}
		}
	}
	if oldData != &r.inline {
		mem.Free(oldData)
	}
}
