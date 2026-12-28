package gfc

func initControlRuntimeRegionInclusive(mem controlRegionStorage, dst *controlRegion, bounds ControlBounds) {
	dst.initEmpty()
	dst.assignInclusive(mem, bounds)
}

func runtimeChildBoundsArea(bounds ControlBounds) int32 {
	return (bounds.Right - bounds.Left + 1) * (bounds.Bottom - bounds.Top + 1)
}

func (r controlRuntimeChildRun) candidateAndAccumulate(child ActivityRef, acc *controlRegion, bounds ControlBounds, originX, originY int32, class uint32) (candidate *controlRegion, err error) {
	defer func() {
		if err != nil {
			r.destroyRegion(candidate)
			candidate = nil
		}
	}()
	switch class {
	case 0:
		candidate = r.allocateRegion()
		candidate.initEmpty()
	case 1:

	case 2:
		candidate = r.allocateRegion()
		var clipped controlRegion
		clipped.initCopy(r.host, acc)
		clipped.intersectInclusive(r.host, bounds)
		candidate.initCopy(r.host, &clipped)
		clipped.disposeStorage(r.host)
		candidate.offset(-originX, -originY)
	default:
		return nil, errControlRuntimeChildren
	}
	secondary, err := r.host.RuntimeSecondaryState(child)
	if err != nil {
		return candidate, err
	}
	if secondary != nil {
		if candidate == nil {
			candidate = r.allocateRegion()
			relative := ControlBounds{bounds.Left - originX, bounds.Top - originY, bounds.Right - originX, bounds.Bottom - originY}
			initControlRuntimeRegionInclusive(r.host, candidate, relative)
			secondary, err = r.host.RuntimeSecondaryState(child)
			if err != nil {
				return candidate, err
			}
			if secondary == nil {
				return candidate, errControlRuntimeChildren
			}
		}
		candidate.subtractRegion(r.host, &secondary.region1C)
	}
	if err = r.accumulateChild(child, acc, bounds, originX, originY); err != nil {
		return candidate, err
	}
	return candidate, nil
}

func (r controlRuntimeChildRun) accumulateChild(child ActivityRef, acc *controlRegion, bounds ControlBounds, originX, originY int32) error {

	if bounds.Right+1 < bounds.Left || bounds.Bottom+1 < bounds.Top || runtimeChildBoundsArea(bounds) <= 30000 {
		return nil
	}
	flags, err := r.host.ReadFocusWords(child)
	if err != nil {
		return err
	}
	secondary, err := r.host.RuntimeSecondaryState(child)
	if err != nil {
		return err
	}
	if secondary == nil {
		if flags.Primary&0x04000000 == 0 {
			acc.subtractInclusive(r.host, bounds)
		}
		return nil
	}
	if flags.Primary&0x04000000 != 0 {
		box := secondary.region0.box[0]
		if (box.right-box.left)*(box.bottom-box.top) <= 30000 {
			return nil
		}
		var offsetCopy, subtractor controlRegion
		offsetCopy.initCopy(r.host, &secondary.region0)
		offsetCopy.offset(originX, originY)
		subtractor.initCopy(r.host, &offsetCopy)
		offsetCopy.disposeStorage(r.host)
		acc.subtractRegion(r.host, &subtractor)
		subtractor.disposeStorage(r.host)
		return nil
	}
	var difference controlRegion
	initControlRuntimeRegionInclusive(r.host, &difference, bounds)
	defer difference.disposeStorage(r.host)

	secondary, err = r.host.RuntimeSecondaryState(child)
	if err != nil {
		return err
	}
	if secondary == nil {
		return errControlRuntimeChildren
	}

	region1C, region38 := &secondary.region1C, &secondary.region38
	var unionTemp, unionCopy, offsetTemp, offsetCopy controlRegion
	unionTemp.initCopy(r.host, region1C)
	unionTemp.unionRegion(r.host, region38)
	unionCopy.initCopy(r.host, &unionTemp)
	unionTemp.disposeStorage(r.host)
	offsetTemp.initCopy(r.host, &unionCopy)
	offsetTemp.offset(originX, originY)
	offsetCopy.initCopy(r.host, &offsetTemp)
	offsetTemp.disposeStorage(r.host)
	difference.subtractRegion(r.host, &offsetCopy)
	offsetCopy.disposeStorage(r.host)
	unionCopy.disposeStorage(r.host)

	if difference.area32() > 30000 {
		var out controlRectVector
		difference.exportInclusiveNilClip(r.host, r.host, &out)
		for i := uint32(0); i < out.size(); i++ {
			rect := out.begin.rects[i]
			if runtimeChildBoundsArea(rect) > 30000 {
				acc.subtractInclusive(r.host, rect)
			}
		}
		out.clear(r.host)
	}
	return nil
}
