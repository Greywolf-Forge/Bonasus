//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"runtime/cgo"
)

type attachedSliderOwner struct {
	current func() *scene
	root    func(*scene) nodeRef
	fail    func(error)
}

func (s *scene) tabSliderOwner(control *tabValueControl) attachedSliderOwner {
	w, frame := s.w, s.tree.frame
	current := func() *scene {
		if main := w.gui; main.alive() {
			for _, candidate := range []*DialogTree{main, main.popup} {
				if candidate.alive() && candidate.frame.SameOwner(frame) && candidate.tabValues[control.key] == control {
					return &scene{w: w, tree: candidate}
				}
			}
		}
		return nil
	}
	return attachedSliderOwner{
		current: current,
		root:    func(view *scene) nodeRef { return view.tree.root },
		fail: func(err error) {
			if err == nil {
				return
			}
			if view := current(); view != nil {
				view.tree.inputError = err
			} else {
				w.guiFailure = errors.Join(w.guiFailure, err)
			}
		},
	}
}

func (s *scene) choiceSliderOwner(root nodeRef, live func() bool) (attachedSliderOwner, error) {
	if live == nil || !live() {
		return attachedSliderOwner{}, errors.New("choice slider requires its live presentation scope")
	}
	rootID := uint64(s.integer(root, "get_instance_id"))
	if s.err != nil {
		return attachedSliderOwner{}, s.err
	}
	current := func() *scene {
		if !live() || s.err != nil {
			return nil
		}
		if err := s.w.check(); err != nil {
			s.err = err
			return nil
		}

		probe := scene{w: s.w}
		if probe.objectByID(rootID) != root {
			s.err = errors.Join(s.err, probe.err)
			return nil
		}

		probe.nativeGuard = func() error {
			s.checkNativeGuard()
			return s.err
		}
		probe.retainChild = s.retainChild
		return &probe
	}
	return attachedSliderOwner{
		current: current,
		root:    func(*scene) nodeRef { return root },
		fail:    func(err error) { s.err = errors.Join(s.err, err) },
	}, nil
}

func (s *scene) bindAttachedSliderPointer(v *attachedSliderSkin, token cgo.Handle) {
	if token == 0 || s.err != nil {
		return
	}
	for _, node := range []nodeRef{v.input, v.hit, v.grip, v.control.node} {
		s.retainSignalEmitter(node)
		if s.err != nil {
			return
		}
		if s.err = s.w.listenControl(node, token); s.err != nil {
			return
		}
	}
}

func (w *Window) retireAttachedSliderRoot(root nodeRef) {
	p := &w.sliderPointer
	if p.attached == nil {
		return
	}
	view := p.attached.owner.current()
	if view == nil || p.attached.owner.root(view) == root {
		*p = sliderPointer{}
	}
}
