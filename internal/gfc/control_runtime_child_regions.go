package gfc

import "errors"

func updateControlRuntimeChildRegions(host controlRuntimeChildRegionHost, self ActivityRef, recurseWord uint32, startChild ControlFocusTarget) (result controlRuntimeContextResult, err error) {
	if host == nil {
		return result, errControlRuntimeChildren
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	r := controlRuntimeChildRun{host, self}
	live, err := r.after(self, nil)
	if err != nil || !live {
		return result, err
	}
	initialChildren, err := host.RuntimeChildren(self)
	if err != nil {
		return result, err
	}
	if initialChildren == nil {
		return controlRuntimeContextResult{AL: 1, Completed: true}, nil
	}
	resolved, err := ResolveControlRuntimeEndpoint(host, self)
	if err != nil || !resolved.Completed {
		return result, err
	}
	if resolved.Endpoint == nil {
		return controlRuntimeContextResult{Completed: true}, nil
	}
	endpoint, ok := resolved.Endpoint.(controlRuntimeRegionEndpoint)
	if !ok {
		return result, errControlRuntimeChildren
	}
	c, err := host.RuntimeContext(self)
	if err != nil {
		return result, err
	}
	if c == nil {
		setup, callErr := setupControlRuntimeTokens(host, self, 1)
		live, after := r.after(self, callErr)
		if after != nil || !live || !setup.Completed {
			return result, after
		}
		if setup.AL == 0 {
			return controlRuntimeContextResult{Completed: true}, nil
		}
	}
	rect, err := host.ReadControlRect(self)
	if err != nil {
		return result, err
	}
	var acc controlRegion
	initControlRuntimeRegionInclusive(host, &acc, ControlBounds{0, 0, rect.Width - 1, rect.Height - 1})
	defer acc.disposeStorage(host)
	c, err = r.context(self)
	if err != nil {
		return result, err
	}
	if c.region10 != nil {
		acc.intersectRegion(host, c.region10)
	}
	list, err := host.RuntimeChildren(self)
	if err != nil {
		return result, err
	}
	count, err := countControlRuntimeChildren(list)
	if err != nil {
		return result, err
	}
	found := false
	for index := uint32(0); index < count; index++ {
		child, readErr := r.child(index)
		if readErr != nil {
			return result, readErr
		}
		completed, after := r.childRegionStep(endpoint, child, &acc, recurseWord, startChild, &found)
		if after != nil || !completed {
			return result, after
		}
	}
	return controlRuntimeContextResult{AL: 1, Completed: true}, nil
}

func (r controlRuntimeChildRun) childRegionStep(endpoint controlRuntimeRegionEndpoint, child ActivityRef, acc *controlRegion, recurseWord uint32, startChild ControlFocusTarget, found *bool) (bool, error) {
	live, err := r.after(child, nil)
	if err != nil || !live {
		return false, err
	}
	c, err := r.host.RuntimeContext(child)
	if err != nil {
		return false, err
	}
	if c == nil {
		list, readErr := r.host.RuntimeChildren(child)
		if readErr != nil {
			return false, readErr
		}
		setup, callErr := setupControlRuntimeTokens(r.host, child, runtimeChildrenPresenceWord(list))
		live, after := r.after(child, callErr)
		if after != nil || !live || !setup.Completed {
			return false, after
		}
		if setup.AL == 0 {
			return true, nil
		}
	}
	property, err := r.host.OwnContextProperty(r.self)
	if err != nil {
		return false, err
	}
	if property == nil {
		return false, errControlRuntimeChildren
	}
	bounds, completed, callErr := ReadControlBoundsRelativeToProperty(r.host, child, property)
	live, err = r.after(child, callErr)
	if err != nil || !live || !completed {
		return false, err
	}
	originX, originY := bounds.Left, bounds.Top
	class := acc.classifyInclusive(bounds)
	flags, err := r.host.ReadFocusWords(child)
	if err != nil {
		return false, err
	}
	if flags.Primary&8 == 0 {
		viewport, readErr := r.host.RuntimeChildViewport(r.self)
		if readErr != nil {
			return false, readErr
		}
		if class != 0 {
			if viewport.Bottom < bounds.Top || bounds.Bottom < viewport.Top || bounds.Right < viewport.Left || viewport.Right < bounds.Left {
				class = 0
			} else if viewport.Right < bounds.Right || viewport.Bottom < bounds.Bottom || viewport.Left > bounds.Left || viewport.Top > bounds.Top {
				class = 2
			}
		}

		if viewport.Left > bounds.Left {
			bounds.Left = viewport.Left
		}
		if viewport.Top > bounds.Top {
			bounds.Top = viewport.Top
		}
		if viewport.Right < bounds.Right {
			bounds.Right = viewport.Right
		}
		if viewport.Bottom < bounds.Bottom {
			bounds.Bottom = viewport.Bottom
		}
	}
	candidate, err := r.candidateAndAccumulate(child, acc, bounds, originX, originY, class)
	if err != nil {
		return false, err
	}
	defer func() { r.destroyRegion(candidate) }()
	if startChild.Present && !*found {
		if child != startChild.Ref {
			return true, nil
		}
		*found = true
	}
	c, err = r.context(child)
	if err != nil {
		return false, err
	}
	changed := uint8(c.word14)
	existing := c.region10
	switch {
	case candidate == nil && existing == nil:

	case candidate != nil && existing != nil && candidate.equalsRegion(existing):
		r.destroyRegion(candidate)
		candidate = nil
	default:
		changed = 1
		c, err = r.context(child)
		if err != nil {
			return false, err
		}
		r.destroyRegion(c.region10)
		c, err = r.context(child)
		if err != nil {
			return false, err
		}
		c.region10 = candidate
		candidate = nil
	}
	c, err = r.context(child)
	if err != nil {
		return false, err
	}
	c.word14 &= 0xffffff00
	if uint8(recurseWord) != 0 && changed != 0 {
		nested, nestedErr := updateControlRuntimeChildRegions(r.host, child, 1, ControlFocusTarget{})
		live, after := r.after(child, nestedErr)
		if after != nil || !live || !nested.Completed {
			return false, after
		}

	}
	c, err = r.context(child)
	if err != nil {
		return false, err
	}
	token, region := c.token08, c.region10
	live, err = r.after(child, endpoint.RuntimeTokenRegionB0(token, region))
	if err != nil || !live {
		return false, err
	}
	c, err = r.context(child)
	if err != nil {
		return false, err
	}
	if c.token0C != 0 {
		token, region = c.token0C, c.region10
		live, err = r.after(child, endpoint.RuntimeTokenRegionB0(token, region))
		if err != nil || !live {
			return false, err
		}
	}
	return true, nil
}
