package gfc

import "errors"

type ButtonReflow struct {
	lastWidth   int32
	savedQ2     [2]int32
	cachedOuter [2]int32
}

type ButtonReflowPolicy struct {
	Multiline           bool
	First140, Second144 bool
	LayoutActive        func() (bool, error)
}

type ButtonContentMeasure func(available [2]int32) (outer [2]int32, err error)

func (r *ButtonReflow) Allocate(size [2]int32, multiline bool, content ButtonContentMeasure, invalidate func() error) (bool, error) {
	if !multiline || size[0] == r.lastWidth || size == r.savedQ2 {
		return false, nil
	}
	r.lastWidth = size[0]
	if content == nil {
		return false, errors.New("ReflowButton q4 content receiver is unbound")
	}
	measured, e := content(size)
	if e != nil {
		return false, e
	}
	if measured[1] == r.cachedOuter[1] {
		return false, nil
	}
	r.cachedOuter = measured
	if invalidate == nil {
		return true, errors.New("ReflowButton pending400 receiver is unbound")
	}
	return true, invalidate()
}

func (r *ButtonReflow) Query(query BoxSizeQuery, base func(BoxSizeQuery) ([2]int32, error), content ButtonContentMeasure, policy ButtonReflowPolicy) ([2]int32, error) {
	if base == nil {
		return [2]int32{}, errors.New("ReflowButton inherited size query is unbound")
	}
	size, e := base(query)
	if e != nil {
		return size, e
	}
	if query == BoxMaximum || !policy.Multiline {
		return size, nil
	}
	if query == BoxPreferred && policy.First140 && !policy.Second144 {
		if content == nil {
			return size, errors.New("ReflowButton q1 content receiver is unbound")
		}
		measured, e := content(size)
		if e != nil {
			return size, e
		}
		size[1] = measured[1]
	}
	if query == BoxMinimum {
		r.savedQ2 = size
	}
	if size[1] < r.cachedOuter[1] {
		if policy.LayoutActive == nil {
			return size, errors.New("ReflowButton secondary vA8 receiver is unbound")
		}
		active, e := policy.LayoutActive()
		if e != nil {
			return size, e
		}
		if active {
			size[1] = r.cachedOuter[1]
		}
	}
	return size, nil
}
