package gfc

import "errors"

var ErrControlActivationAdapter = errors.New("control activation adapter returned no owned value")

type ControlActivationState struct {
	PrimaryFlags               uint32
	Active                     bool
	Parent, CurrentChild       ActivityRef
	HasParent, HasCurrentChild bool
}

type ControlActivationMessageKind uint8

const (
	ControlActivationCommand ControlActivationMessageKind = iota + 1
	ControlActivationNotification
)

type ControlActivationMessage interface {
	Send(ActivityRef) (uint32, error)
	Release() error
}

type ControlActivationChildren interface {
	Count() int
	At(int) (ActivityRef, error)
	ReleaseReferences() error
	ReleaseIterator() error
}

type ControlActivationHost interface {
	Current(ActivityRef) (bool, error)
	ReadActivation(ActivityRef) (ControlActivationState, error)
	WriteActive(ActivityRef, bool) error
	WriteCurrentChild(parent, child ActivityRef, present bool) error
	KeyboardOwner(ActivityRef) (ActivityRef, bool, error)
	IsAncestorOrSelf(ancestor, owner ActivityRef) (bool, error)
	NewActivationMessage(ControlActivationMessageKind, bool) (ControlActivationMessage, error)
	CaptureChildren(parent, exclude ActivityRef, hasExclude bool) (ControlActivationChildren, error)
}

func ApplyControlActivation(host ControlActivationHost, target ActivityRef, on bool) (completed bool, err error) {
	if host == nil {
		return false, ErrControlActivationAdapter
	}
	r := controlActivationRun{host: host, self: target}
	completed, err = r.apply(on)
	live, after := host.Current(target)
	err = errors.Join(err, after)
	return completed && live && err == nil, err
}

type controlActivationRun struct {
	host ControlActivationHost
	self ActivityRef
}

func (r controlActivationRun) current() (bool, error) { return r.host.Current(r.self) }
func (r controlActivationRun) read(ref ActivityRef) (ControlActivationState, bool, error) {
	live, err := r.current()
	if err != nil || !live {
		return ControlActivationState{}, false, err
	}
	live, err = r.host.Current(ref)
	if err != nil || !live {
		return ControlActivationState{}, false, err
	}
	state, err := r.host.ReadActivation(ref)
	return state, err == nil, err
}
func (r controlActivationRun) after(err error) (bool, error) {
	live, ownerErr := r.current()
	err = errors.Join(err, ownerErr)
	return live && err == nil, err
}
func (r controlActivationRun) finish(completed *bool, err *error, release func() error) {
	*err = errors.Join(*err, release())
	live, after := r.current()
	*err = errors.Join(*err, after)
	*completed = *completed && live && *err == nil
}
func (r controlActivationRun) sendMessage(m ControlActivationMessage, target ActivityRef) (bool, error) {
	live, err := r.current()
	if err != nil || !live {
		return false, err
	}
	live, err = r.host.Current(target)
	if err != nil || !live {
		return false, err
	}
	_, err = m.Send(target)
	return r.after(err)
}
func (r controlActivationRun) sendNew(target ActivityRef, kind ControlActivationMessageKind, on bool) (completed bool, err error) {
	live, err := r.current()
	if err != nil || !live {
		return false, err
	}
	m, err := r.host.NewActivationMessage(kind, on)
	if m == nil {
		if err == nil {
			err = ErrControlActivationAdapter
		}
		return false, err
	}
	defer r.finish(&completed, &err, m.Release)
	if err != nil {
		return false, err
	}
	return r.sendMessage(m, target)
}

type activationOwnedChildren struct {
	value                ControlActivationChildren
	references, iterator bool
}

func (s *activationOwnedChildren) releaseReferences() error {
	if !s.references {
		return nil
	}
	s.references = false
	return s.value.ReleaseReferences()
}
func (s *activationOwnedChildren) releaseIterator() error {
	if !s.iterator {
		return nil
	}
	s.iterator = false
	return s.value.ReleaseIterator()
}
func (s *activationOwnedChildren) close() error {
	a := s.releaseReferences()
	b := s.releaseIterator()
	return errors.Join(a, b)
}
func (r controlActivationRun) capture(parent, exclude ActivityRef, hasExclude bool) (*activationOwnedChildren, error) {
	s, err := r.host.CaptureChildren(parent, exclude, hasExclude)
	if s == nil {
		if err == nil {
			err = ErrControlActivationAdapter
		}
		return nil, err
	}
	owned := &activationOwnedChildren{value: s, references: true, iterator: true}
	if s.Count() < 0 {
		err = errors.Join(err, ErrControlActivationAdapter)
	}
	return owned, err
}

func (r controlActivationRun) apply(on bool) (bool, error) {
	self, live, err := r.read(r.self)
	if err != nil || !live {
		return false, err
	}
	if on && self.Active {
		return r.alreadyActive(self)
	}
	if !on && !self.Active {
		return true, nil
	}
	if live, err = r.after(r.host.WriteActive(r.self, on)); err != nil || !live {
		return false, err
	}
	if !on {
		return r.deactivateChildren()
	}

	self, live, err = r.read(r.self)
	if err != nil || !live {
		return false, err
	}
	if self.HasParent {
		parent := self.Parent
		if self.PrimaryFlags&0x30 == 0 {
			if live, err = r.deactivatePeers(parent); err != nil || !live {
				return false, err
			}
		}
		p, valid, e := r.read(parent)
		if e != nil || !valid {
			return false, e
		}
		if !p.Active {
			if live, err = r.sendNew(parent, ControlActivationCommand, true); err != nil || !live {
				return false, err
			}
		}
	}
	if live, err = r.sendNew(r.self, ControlActivationNotification, true); err != nil || !live {
		return false, err
	}

	return r.activateChildren()
}

func (r controlActivationRun) alreadyActive(self ControlActivationState) (bool, error) {
	if !self.HasCurrentChild {
		return true, nil
	}
	child, live, err := r.read(self.CurrentChild)
	if err != nil || !live {
		return false, err
	}
	if !child.Active || self.PrimaryFlags&0x40 != 0 {
		return true, nil
	}
	self, live, err = r.read(r.self)
	if err != nil || !live {
		return false, err
	}
	if !self.HasCurrentChild {
		return true, nil
	}
	child, live, err = r.read(self.CurrentChild)
	if err != nil || !live {
		return false, err
	}
	if child.PrimaryFlags&0x30 != 0 {
		return true, nil
	}
	owner, hasOwner, err := r.host.KeyboardOwner(r.self)
	if err != nil {
		return false, err
	}
	if hasOwner {
		within, e := r.host.IsAncestorOrSelf(self.CurrentChild, owner)
		if e != nil {
			return false, e
		}
		if within {
			return true, nil
		}
	}

	self, live, err = r.read(r.self)
	if err != nil || !live {
		return false, err
	}
	if !self.HasCurrentChild {
		return true, nil
	}
	if live, err = r.sendNew(self.CurrentChild, ControlActivationCommand, false); err != nil || !live {
		return false, err
	}

	return r.after(r.host.WriteCurrentChild(r.self, ActivityRef{}, false))
}

func (r controlActivationRun) deactivatePeers(parent ActivityRef) (completed bool, err error) {
	live, err := r.current()
	if err != nil || !live {
		return false, err
	}

	m, err := r.host.NewActivationMessage(ControlActivationCommand, false)
	if m == nil {
		if err == nil {
			err = ErrControlActivationAdapter
		}
		return false, err
	}
	defer r.finish(&completed, &err, m.Release)
	if err != nil {
		return false, err
	}
	live, err = r.current()
	if err != nil || !live {
		return false, err
	}
	s, err := r.capture(parent, r.self, true)
	if s == nil {
		return false, err
	}

	defer r.finish(&completed, &err, s.close)
	if err != nil {
		return false, err
	}
	n := s.value.Count()
	for i := 0; i < n; i++ {
		live, err = r.current()
		if err != nil || !live {
			return false, err
		}
		ref, e := s.value.At(i)
		if e != nil {
			return false, e
		}
		peer, valid, e := r.read(ref)
		if e != nil {
			return false, e
		}
		if !valid || !peer.Active || !peer.HasParent || peer.Parent != parent || peer.PrimaryFlags&0x30 != 0 {
			continue
		}
		if live, err = r.sendMessage(m, ref); err != nil || !live {
			return false, err
		}
	}

	if live, err = r.after(s.releaseReferences()); err != nil || !live {
		return false, err
	}
	self, live, err := r.read(r.self)
	if err != nil || !live {
		return false, err
	}
	if self.PrimaryFlags&0x100 == 0 {

		live, err = r.host.Current(parent)
		if err != nil || !live {
			return false, err
		}
		if live, err = r.after(r.host.WriteCurrentChild(parent, r.self, true)); err != nil || !live {
			return false, err
		}
	}

	return true, nil
}

func (r controlActivationRun) activateChildren() (completed bool, err error) {
	live, err := r.current()
	if err != nil || !live {
		return false, err
	}
	s, err := r.capture(r.self, ActivityRef{}, false)
	if s == nil {
		return false, err
	}
	defer r.finish(&completed, &err, s.close)
	if err != nil {
		return false, err
	}
	n := s.value.Count()
	for i := 0; i < n; i++ {
		live, err = r.current()
		if err != nil || !live {
			return false, err
		}
		ref, e := s.value.At(i)
		if e != nil {
			return false, e
		}
		child, valid, e := r.read(ref)
		if e != nil {
			return false, e
		}
		if !valid || child.Active || !child.HasParent || child.Parent != r.self {
			continue
		}
		if child.PrimaryFlags&0x10 == 0 {
			self, valid, e := r.read(r.self)
			if e != nil || !valid {
				return false, e
			}
			if !self.HasCurrentChild || self.CurrentChild != ref {
				continue
			}
		}

		if live, err = r.sendNew(ref, ControlActivationCommand, true); err != nil || !live {
			return false, err
		}
	}
	return true, nil
}

func (r controlActivationRun) deactivateChildren() (completed bool, err error) {
	live, err := r.current()
	if err != nil || !live {
		return false, err
	}
	s, err := r.capture(r.self, ActivityRef{}, false)
	if s == nil {
		return false, err
	}
	defer r.finish(&completed, &err, s.close)
	if err != nil {
		return false, err
	}
	n := s.value.Count()
	for i := 0; i < n; i++ {
		live, err = r.current()
		if err != nil || !live {
			return false, err
		}
		ref, e := s.value.At(i)
		if e != nil {
			return false, e
		}
		child, valid, e := r.read(ref)
		if e != nil {
			return false, e
		}
		if !valid || !child.Active || !child.HasParent || child.Parent != r.self {
			continue
		}
		if child.PrimaryFlags&0x110 == 0 {
			self, valid, e := r.read(r.self)
			if e != nil || !valid {
				return false, e
			}
			if !self.HasCurrentChild || self.CurrentChild != ref {
				continue
			}
		}
		if live, err = r.sendNew(ref, ControlActivationCommand, false); err != nil || !live {
			return false, err
		}
	}

	if live, err = r.after(s.releaseReferences()); err != nil || !live {
		return false, err
	}
	return r.sendNew(r.self, ControlActivationNotification, false)
}
