package gfc

import "errors"

var ErrControlContextAdapter = errors.New("Control context requires the existing physical property/manager graph")

type ControlContextQuerySlot uint8

const (
	ControlContextMode2Query ControlContextQuerySlot = iota
	ControlContextBoundsQuery
)

type ControlContextProperty interface {
	SameContextProperty(ControlContextProperty) bool
	IsContextControl() (bool, error)
	ContextControlFromProperty() (ActivityRef, error)
	QueryContextControl(token PropertyTypeRef) (ControlFocusTarget, error)
}

type ControlContextManagerView struct {
	Present      bool
	Mode         uint32
	RootProperty ControlContextProperty
}

type ControlContextHost interface {
	ControlBoundsHost
	ContextManager(ActivityRef) (ControlContextManagerView, error)
	ContextParentProperty(ActivityRef) (ControlContextProperty, error)
	HasContextWindow(ActivityRef) (bool, error)
	ContextQueryClass(ControlContextQuerySlot) (PropertyTypeRef, error)
}

func sameControlContextProperty(a, b ControlContextProperty) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.SameContextProperty(b)
}

type controlContextRun struct {
	host ControlContextHost
	self ActivityRef
}

func (r controlContextRun) current(ref ActivityRef) (bool, error) {
	live, err := r.host.Current(r.self)
	if err != nil || !live {
		return false, err
	}
	if ref != r.self {
		return r.host.Current(ref)
	}
	return true, nil
}

func (r controlContextRun) after(ref ActivityRef, callErr error) (bool, error) {
	live, err := r.current(ref)
	err = errors.Join(callErr, err)
	return live && err == nil, err
}

func ResolveControlContextTarget(host ControlContextHost, self ActivityRef) (result ControlFocusResolution, err error) {
	if host == nil {
		return result, ErrControlContextAdapter
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	r := controlContextRun{host: host, self: self}
	live, err := r.current(self)
	if err != nil || !live {
		return result, err
	}
	m, err := host.ContextManager(self)
	if err != nil {
		return result, err
	}
	if !m.Present {
		result.Completed = true
		return result, nil
	}
	if m.Mode == 2 {
		if m.RootProperty == nil {
			return result, ErrControlContextAdapter
		}
		p, e := host.ContextParentProperty(self)
		if e != nil {
			return result, e
		}
		if sameControlContextProperty(p, m.RootProperty) {
			return ControlFocusResolution{Target: self, Present: true, Completed: true}, nil
		}
		yes, complete, e := r.mode2Predicate()
		if e != nil || !complete {
			return result, e
		}
		if yes {
			return ControlFocusResolution{Target: self, Present: true, Completed: true}, nil
		}
	} else {
		has, e := host.HasContextWindow(self)
		if e != nil {
			return result, e
		}
		if has {
			return ControlFocusResolution{Target: self, Present: true, Completed: true}, nil
		}
	}
	target, complete, e := r.capturedParent()
	return ControlFocusResolution{Target: target.Ref, Present: target.Present, Completed: complete}, e
}

func (r controlContextRun) capturedParent() (ControlFocusTarget, bool, error) {
	node := r.self
	for {
		live, err := r.current(node)
		if err != nil || !live {
			return ControlFocusTarget{}, false, err
		}
		p, err := r.host.ContextParentProperty(node)
		if err != nil {
			return ControlFocusTarget{}, false, err
		}
		if p == nil {
			return ControlFocusTarget{}, true, nil
		}
		isControl, callErr := p.IsContextControl()
		live, err = r.after(node, callErr)
		if err != nil || !live {
			return ControlFocusTarget{}, false, err
		}
		if !isControl {
			if node == r.self {
				return ControlFocusTarget{}, true, nil
			}
			return ControlFocusTarget{Ref: node, Present: true}, true, nil
		}
		node, err = p.ContextControlFromProperty()
		if err != nil {
			return ControlFocusTarget{}, false, err
		}
		live, err = r.current(node)
		if err != nil || !live {
			return ControlFocusTarget{}, false, err
		}
		has, err := r.host.HasContextWindow(node)
		if err != nil {
			return ControlFocusTarget{}, false, err
		}
		if has {
			return ControlFocusTarget{Ref: node, Present: true}, true, nil
		}
	}
}

func (r controlContextRun) mode2Predicate() (bool, bool, error) {
	m, err := r.host.ContextManager(r.self)
	if err != nil {
		return false, false, err
	}
	if !m.Present {
		return false, true, nil
	}
	words, err := r.host.ReadFocusWords(r.self)
	if err != nil {
		return false, false, err
	}
	if words.Dynamic&0x200 != 0 {
		return words.Dynamic&0x08000000 == 0, true, nil
	}
	if m.RootProperty == nil {
		return false, false, ErrControlContextAdapter
	}
	p, err := r.host.ContextParentProperty(r.self)
	if err != nil {
		return false, false, err
	}
	if sameControlContextProperty(p, m.RootProperty) {
		return true, true, nil
	}
	node := r.self
	for {
		live, err := r.current(node)
		if err != nil || !live {
			return false, false, err
		}
		words, err = r.host.ReadFocusWords(node)
		if err != nil {
			return false, false, err
		}
		if words.Dynamic&0x100 == 0 {
			fresh, e := r.host.ContextManager(r.self)
			if e != nil {
				return false, false, e
			}
			var root ControlContextProperty
			if fresh.Present {
				root = fresh.RootProperty
				if root == nil {
					return false, false, ErrControlContextAdapter
				}
			}
			p, e := r.host.ContextParentProperty(node)
			if e != nil {
				return false, false, e
			}
			return sameControlContextProperty(p, root), true, nil
		}
		p, err = r.host.ContextParentProperty(node)
		if err != nil {
			return false, false, err
		}
		if p == nil {
			return true, true, nil
		}
		token, err := r.host.ContextQueryClass(ControlContextMode2Query)
		if err != nil {
			return false, false, err
		}
		next, callErr := p.QueryContextControl(token)
		live, err = r.after(node, callErr)
		if err != nil || !live {
			return false, false, err
		}
		if !next.Present {
			return true, true, nil
		}
		node = next.Ref
	}
}
