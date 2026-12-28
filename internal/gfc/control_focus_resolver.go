package gfc

import "errors"

var ErrControlFocusResolverAdapter = errors.New("control focus resolver adapter returned no owned cursor")
var ErrControlFocusReason = errors.New("control focus resolver supports only source reasons 0, 1, 8 and 9")
var ErrControlFocusNavigationContext = errors.New("source focus navigation requires a present container")

type ControlFocusTarget struct {
	Ref     ActivityRef
	Present bool
}
type ControlFocusResolution struct {
	Target             ActivityRef
	Present, Completed bool
}
type ControlFocusWords struct {
	Primary, Dynamic uint32
}

type ControlFocusCursor interface {
	Current() (ControlFocusTarget, error)
	Next() (bool, error)
	Previous() error
	Clone() (ControlFocusCursor, error)
	Assign(ControlFocusCursor) error
	Release() error
}

type ControlFocusResolverHost interface {
	ControlActivationHost
	ReadFocusWords(ActivityRef) (ControlFocusWords, error)
	FocusCurrentChild(ActivityRef) (ControlFocusTarget, error)
	FocusShown(ActivityRef) (bool, error)
	FocusParentControl(ActivityRef) (ControlFocusTarget, error)
	FocusPolicyParent(ActivityRef) (ControlFocusTarget, error)
	FocusNavigationLink(ActivityRef, uint32) (ControlFocusTarget, error)
	NewFocusCursor() (ControlFocusCursor, error)
	FillFocusChildren(parent ActivityRef, dst ControlFocusCursor, mode uint32) (bool, error)
	FillFocusPosition(parent, child ActivityRef, dst ControlFocusCursor, mode uint32) (bool, error)
}

func ResolveControlFocus(host ControlFocusResolverHost, self ActivityRef, reason uint32, bounded, descendFirst bool) (result ControlFocusResolution, err error) {
	if reason != 0 && reason != 1 && reason != 8 && reason != 9 {
		return result, ErrControlFocusReason
	}
	if host == nil {
		return result, ErrControlFocusResolverAdapter
	}
	r := focusResolverRun{host: host, a: controlActivationRun{host: host, self: self}, reason: reason, bounded: bounded,
		origin: ControlFocusTarget{Ref: self, Present: true}, candidate: ControlFocusTarget{Ref: self, Present: true}}
	var live bool
	r.container, live, err = r.parentControl(self)
	if err != nil || !live {
		return result, err
	}
	main, live, err := r.newCursor()
	if main == nil {
		return result, err
	}
	r.main = main
	r.visited = map[ActivityRef]struct{}{}
	defer func() {
		clear(r.visited)
		r.a.finish(&result.Completed, &err, main.release)
	}()
	if err != nil || !live {
		return result, err
	}
	target, complete, e := r.run(descendFirst || reason < 8)
	return ControlFocusResolution{Target: target.Ref, Present: target.Present, Completed: complete}, e
}

type focusResolverRun struct {
	host                                              ControlFocusResolverHost
	a                                                 controlActivationRun
	reason                                            uint32
	bounded                                           bool
	origin, candidate, container, fallback, lastChild ControlFocusTarget
	main                                              *focusOwnedCursor
	visited                                           map[ActivityRef]struct{}
}
type focusOwnedCursor struct {
	value ControlFocusCursor
	held  bool
}

func (c *focusOwnedCursor) release() error {
	if c == nil || !c.held {
		return nil
	}
	c.held = false
	return c.value.Release()
}

func (c *focusOwnedCursor) next() error {
	_, err := c.value.Next()
	return err
}

func (r *focusResolverRun) valid(ref ActivityRef) (bool, error) {
	ok, err := r.a.current()
	if err != nil || !ok {
		return false, err
	}
	return r.host.Current(ref)
}
func (r *focusResolverRun) words(ref ActivityRef) (ControlFocusWords, bool, error) {
	ok, err := r.valid(ref)
	if err != nil || !ok {
		return ControlFocusWords{}, false, err
	}
	w, err := r.host.ReadFocusWords(ref)
	return w, err == nil, err
}
func (r *focusResolverRun) targetCall(ref ActivityRef, call func() (ControlFocusTarget, error)) (ControlFocusTarget, bool, error) {
	ok, err := r.valid(ref)
	if err != nil || !ok {
		return ControlFocusTarget{}, false, err
	}
	out, err := call()
	ok, err = r.a.after(err)
	return out, ok, err
}
func (r *focusResolverRun) parentControl(ref ActivityRef) (ControlFocusTarget, bool, error) {
	return r.targetCall(ref, func() (ControlFocusTarget, error) { return r.host.FocusParentControl(ref) })
}
func (r *focusResolverRun) policyParent(ref ActivityRef) (ControlFocusTarget, bool, error) {
	return r.targetCall(ref, func() (ControlFocusTarget, error) { return r.host.FocusPolicyParent(ref) })
}
func (r *focusResolverRun) newCursor() (*focusOwnedCursor, bool, error) {
	ok, err := r.a.current()
	if err != nil || !ok {
		return nil, false, err
	}
	c, err := r.host.NewFocusCursor()
	if c == nil {
		if err == nil {
			err = ErrControlFocusResolverAdapter
		}
		return nil, false, err
	}
	owned := &focusOwnedCursor{value: c, held: true}
	ok, err = r.a.after(err)
	return owned, ok, err
}
func (r *focusResolverRun) cursorCurrent(c *focusOwnedCursor) (ControlFocusTarget, bool, error) {
	ok, err := r.a.current()
	if err != nil || !ok {
		return ControlFocusTarget{}, false, err
	}
	out, err := c.value.Current()
	ok, err = r.a.after(err)
	return out, ok, err
}
func (r *focusResolverRun) cursorEffect(call func() error) (bool, error) {
	ok, err := r.a.current()
	if err != nil || !ok {
		return false, err
	}
	return r.a.after(call())
}

func (r *focusResolverRun) constructed(parent ActivityRef, child ControlFocusTarget, position bool) (out *focusOwnedCursor, completed bool, err error) {
	source, live, err := r.newCursor()
	if source == nil {
		return nil, false, err
	}
	defer func() {
		r.a.finish(&completed, &err, source.release)
		if !completed && out != nil {
			r.a.finish(&completed, &err, out.release)
			out = nil
		}
	}()
	if err != nil || !live {
		return nil, false, err
	}
	live, err = r.valid(parent)
	if err != nil || !live {
		return nil, false, err
	}
	if position {
		_, err = r.host.FillFocusPosition(parent, child.Ref, source.value, 1)
	} else {
		_, err = r.host.FillFocusChildren(parent, source.value, 1)
	}
	if live, err = r.a.after(err); err != nil || !live {
		return nil, false, err
	}
	cloned, e := source.value.Clone()
	err = e
	if cloned == nil {
		if err == nil {
			err = ErrControlFocusResolverAdapter
		}
		return nil, false, err
	}
	out = &focusOwnedCursor{value: cloned, held: true}
	if live, err = r.a.after(err); err != nil || !live {
		return out, false, err
	}
	if live, err = r.a.after(source.release()); err != nil || !live {
		return out, false, err
	}
	return out, true, nil
}
func (r *focusResolverRun) loadMain(parent ActivityRef, child ControlFocusTarget, position bool) (completed bool, err error) {
	temp, live, err := r.constructed(parent, child, position)
	if temp == nil {
		return false, err
	}
	defer r.a.finish(&completed, &err, temp.release)
	if err != nil || !live {
		return false, err
	}
	return r.cursorEffect(func() error { return r.main.value.Assign(temp.value) })
}
func (r *focusResolverRun) scanLast(scan, last *focusOwnedCursor) (bool, error) {
	for {
		target, live, err := r.cursorCurrent(scan)
		if err != nil || !live {
			return false, err
		}
		if !target.Present {
			return true, nil
		}
		if live, err = r.cursorEffect(func() error { return last.value.Assign(scan.value) }); err != nil || !live {
			return false, err
		}
		if live, err = r.cursorEffect(scan.next); err != nil || !live {
			return false, err
		}
	}
}
func focusEligible(w ControlFocusWords) bool {
	return w.Primary&0x133 == 0 && w.Dynamic&0x01000000 == 0x01000000
}

func (r *focusResolverRun) run(descend bool) (ControlFocusTarget, bool, error) {
	if descend {
		if ok, err := r.initialDescent(); err != nil || !ok {
			return r.candidate, false, err
		}
		if ok, err := r.initialC0Fallback(); err != nil || !ok {
			return r.candidate, false, err
		}
		if r.reason < 8 {
			if ok, err := r.policyClimb(); err != nil || !ok {
				return r.candidate, false, err
			}
		}
		w, ok, err := r.words(r.candidate.Ref)
		if err != nil || !ok {
			return r.candidate, false, err
		}
		if focusEligible(w) {
			return r.candidate, true, nil
		}

		r.container, ok, err = r.parentControl(r.candidate.Ref)
		if err != nil || !ok {
			return r.candidate, false, err
		}
		if r.reason < 8 {
			return r.candidate, true, nil
		}
	}
	return r.searchOrdinal()
}
func (r *focusResolverRun) initialLast() (target ControlFocusTarget, completed bool, err error) {
	last, live, err := r.newCursor()
	if last == nil {
		return target, false, err
	}
	defer r.a.finish(&completed, &err, last.release)
	if err != nil || !live {
		return target, false, err
	}
	if live, err = r.scanLast(r.main, last); err != nil || !live {
		return target, false, err
	}
	return r.cursorCurrent(last)
}
func (r *focusResolverRun) initialDescent() (bool, error) {
	r.lastChild = r.candidate
	for {
		w, live, err := r.words(r.candidate.Ref)
		if err != nil || !live {
			return false, err
		}
		if w.Primary&0x40 == 0 || !r.lastChild.Present {
			return true, nil
		}
		if r.reason == 8 || r.reason == 9 {
			if live, err = r.loadMain(r.candidate.Ref, ControlFocusTarget{}, false); err != nil || !live {
				return false, err
			}
			if r.reason == 8 {
				r.lastChild, live, err = r.initialLast()
			} else {
				r.lastChild, live, err = r.cursorCurrent(r.main)
			}
		} else {
			r.lastChild, live, err = r.targetCall(r.candidate.Ref, func() (ControlFocusTarget, error) { return r.host.FocusCurrentChild(r.candidate.Ref) })
		}
		if err != nil || !live {
			return false, err
		}
		if r.lastChild.Present {
			r.candidate = r.lastChild
		}

	}
}
func (r *focusResolverRun) initialC0Fallback() (completed bool, err error) {
	w, live, err := r.words(r.candidate.Ref)
	if err != nil || !live {
		return false, err
	}
	if w.Primary&0xf0 != 0xc0 || r.lastChild.Present {
		return true, nil
	}
	shown, err := r.host.FocusShown(r.candidate.Ref)
	if live, err = r.a.after(err); err != nil || !live {
		return false, err
	}
	if !shown {
		return true, nil
	}
	if live, err = r.loadMain(r.candidate.Ref, ControlFocusTarget{}, false); err != nil || !live {
		return false, err
	}
	last, live, err := r.newCursor()
	if last == nil {
		return false, err
	}
	defer r.a.finish(&completed, &err, last.release)
	if err != nil || !live {
		return false, err
	}
	if live, err = r.scanLast(r.main, last); err != nil || !live {
		return false, err
	}
	child, live, err := r.cursorCurrent(last)
	if err != nil || !live {
		return false, err
	}
	if child.Present {

		direction := uint32(8)
		if r.reason == 9 {
			direction = 9
		}
		result, e := ResolveControlFocus(r.host, child.Ref, direction, true, true)
		if e != nil || !result.Completed {
			return false, e
		}
		if result.Present {
			r.candidate = ControlFocusTarget{Ref: result.Target, Present: true}
		}
	}

	return true, nil
}
func (r *focusResolverRun) policyClimb() (bool, error) {
	for {
		w, live, err := r.words(r.candidate.Ref)
		if err != nil || !live {
			return false, err
		}
		policy := w.Primary & 0xf0
		if policy != 0x10 && policy != 0x20 && policy != 0xc0 {
			return true, nil
		}
		parent, live, err := r.policyParent(r.candidate.Ref)
		if err != nil || !live {
			return false, err
		}

		if !parent.Present {
			return true, nil
		}
		r.container = parent
		r.candidate = parent
	}
}

func (r *focusResolverRun) wrap() (completed bool, err error) {
	if r.reason == 9 {
		live, e := r.loadMain(r.container.Ref, ControlFocusTarget{}, false)
		if e != nil || !live {
			return false, e
		}
		r.candidate, live, e = r.cursorCurrent(r.main)
		return live, e
	}
	last, live, err := r.newCursor()
	if last == nil {
		return false, err
	}
	defer r.a.finish(&completed, &err, last.release)
	if err != nil || !live {
		return false, err
	}
	if live, err = r.loadMain(r.container.Ref, ControlFocusTarget{}, false); err != nil || !live {
		return false, err
	}
	if live, err = r.scanLast(r.main, last); err != nil || !live {
		return false, err
	}
	if live, err = r.cursorEffect(func() error { return r.main.value.Assign(last.value) }); err != nil || !live {
		return false, err
	}
	r.candidate, live, err = r.cursorCurrent(r.main)
	return live, err
}

type focusSearchPhase uint8

const (
	focusSearchNavigation focusSearchPhase = iota
	focusSearchStep
	focusSearchValidate
	focusSearchDone
)

func (r *focusResolverRun) selectChildLast(child *focusOwnedCursor) (completed bool, err error) {
	last, live, err := r.newCursor()
	if last == nil {
		return false, err
	}
	defer r.a.finish(&completed, &err, last.release)
	if err != nil || !live {
		return false, err
	}
	if live, err = r.scanLast(child, last); err != nil || !live {
		return false, err
	}
	return r.cursorEffect(func() error { return child.value.Assign(last.value) })
}
func (r *focusResolverRun) descendSearchChild() (phase focusSearchPhase, completed bool, err error) {
	container := r.candidate
	child, live, err := r.constructed(container.Ref, ControlFocusTarget{}, false)
	if child == nil {
		return focusSearchDone, false, err
	}
	defer r.a.finish(&completed, &err, child.release)
	if err != nil || !live {
		return focusSearchDone, false, err
	}
	if r.reason == 8 {
		if live, err = r.selectChildLast(child); err != nil || !live {
			return focusSearchDone, false, err
		}
	}
	target, live, err := r.cursorCurrent(child)
	if err != nil || !live {
		return focusSearchDone, false, err
	}
	if !target.Present {
		w, valid, e := r.words(container.Ref)
		if e != nil || !valid {
			return focusSearchDone, false, e
		}
		if w.Primary&0xf0 == 0x40 {
			return focusSearchDone, true, nil
		}
		return focusSearchStep, true, nil
	}
	r.container = container
	if live, err = r.cursorEffect(func() error { return r.main.value.Assign(child.value) }); err != nil || !live {
		return focusSearchDone, false, err
	}
	r.candidate = target
	w, live, err := r.words(container.Ref)
	if err != nil || !live {
		return focusSearchDone, false, err
	}
	if w.Primary&0xf0 != 0xc0 {
		r.fallback = container
	}

	return focusSearchValidate, true, nil
}

func (r *focusResolverRun) searchOrdinal() (ControlFocusTarget, bool, error) {
	phase := focusSearchNavigation
	for {
		switch phase {
		case focusSearchNavigation:
			link, live, err := r.targetCall(r.candidate.Ref, func() (ControlFocusTarget, error) { return r.host.FocusNavigationLink(r.candidate.Ref, r.reason) })
			if err != nil || !live {
				return r.candidate, false, err
			}
			if link.Present && link.Ref != r.candidate.Ref {
				r.visited[r.candidate.Ref] = struct{}{}
				r.candidate = link
				r.container, live, err = r.parentControl(link.Ref)
				if err != nil || !live {
					return r.candidate, false, err
				}
				if r.container.Present {
					if live, err = r.loadMain(r.container.Ref, r.candidate, true); err != nil || !live {
						return r.candidate, false, err
					}
				}
				phase = focusSearchValidate
				continue
			}
			if !r.container.Present {
				return ControlFocusTarget{}, true, nil
			}
			if live, err = r.loadMain(r.container.Ref, r.candidate, true); err != nil || !live {
				return r.candidate, false, err
			}
			phase = focusSearchStep
		case focusSearchStep:
			step := r.main.value.Previous
			if r.reason == 9 {
				step = r.main.next
			}
			live, err := r.cursorEffect(step)
			if err != nil || !live {
				return r.candidate, false, err
			}
			r.candidate, live, err = r.cursorCurrent(r.main)
			if err != nil || !live {
				return r.candidate, false, err
			}
			if r.candidate.Present {
				phase = focusSearchValidate
				continue
			}
			if !r.container.Present {

				return r.candidate, false, ErrControlFocusNavigationContext
			}

			grandparent, live, err := r.parentControl(r.container.Ref)
			if err != nil || !live {
				return r.candidate, false, err
			}
			w, live, err := r.words(r.container.Ref)
			if err != nil || !live {
				return r.candidate, false, err
			}
			if w.Primary&0x400 == 0 && !r.bounded && grandparent.Present && !r.fallback.Present {
				r.candidate = r.container
				r.container = grandparent
				if live, err = r.loadMain(r.container.Ref, r.candidate, true); err != nil || !live {
					return r.candidate, false, err
				}
				continue
			}
			if live, err = r.wrap(); err != nil || !live {
				return r.candidate, false, err
			}
			phase = focusSearchValidate
		case focusSearchValidate:
			if !r.candidate.Present || r.candidate.Ref == r.origin.Ref {
				return r.fallback, true, nil
			}
			if _, seen := r.visited[r.candidate.Ref]; seen {
				return r.fallback, true, nil
			}
			w, live, err := r.words(r.candidate.Ref)
			if err != nil || !live {
				return r.candidate, false, err
			}
			if focusEligible(w) {
				if w.Primary&0x40 == 0 {
					return r.candidate, true, nil
				}
				r.visited[r.candidate.Ref] = struct{}{}
				phase, live, err = r.descendSearchChild()
				if err != nil || !live {
					return r.candidate, false, err
				}
				if phase == focusSearchDone {
					return r.candidate, true, nil
				}
			} else {
				r.visited[r.candidate.Ref] = struct{}{}
				if r.container.Present {
					phase = focusSearchStep
				} else {
					phase = focusSearchNavigation
				}
			}
		default:
			panic("invalid internal focus search phase")
		}
	}
}
