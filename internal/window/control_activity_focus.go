//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/processinput"
)

func (a *windowActivity) ReadFocusWords(ref activityRef) (gfc.ControlFocusWords, error) {
	n, e := a.lookup(ref)
	if e != nil {
		return gfc.ControlFocusWords{}, e
	}
	return n.words, nil
}
func (a *windowActivity) FocusCurrentChild(ref activityRef) (focusTarget, error) {
	n, e := a.lookup(ref)
	if e != nil {
		return focusTarget{}, e
	}
	return n.child, nil
}
func (a *windowActivity) FocusShown(ref activityRef) (bool, error) {
	w, e := a.ReadFocusWords(ref)
	return w.Dynamic&0x01000000 != 0, e
}
func (a *windowActivity) FocusParentControl(ref activityRef) (focusTarget, error) {
	n, e := a.lookup(ref)
	if e != nil {
		return focusTarget{}, e
	}

	p := n.contextParent
	if p == nil {
		return focusTarget{}, nil
	}
	isControl, e := p.IsContextControl()
	if e != nil || !isControl {
		return focusTarget{}, e
	}
	p = n.contextParent
	if p == nil {
		return focusTarget{}, nil
	}
	parent, e := p.ContextControlFromProperty()
	return focusTarget{Ref: parent, Present: e == nil}, e
}
func (a *windowActivity) FocusPolicyParent(ref activityRef) (focusTarget, error) {
	n, e := a.lookup(ref)
	if e != nil {
		return focusTarget{}, e
	}
	p := n.parent()
	if p == nil {
		return focusTarget{}, nil
	}
	if e = p.receiver.Retain(); e != nil {
		return focusTarget{}, e
	}
	return focusTarget{Ref: p.ref, Present: true}, p.receiver.Release()
}
func (a *windowActivity) FocusNavigationLink(ref activityRef, reason uint32) (focusTarget, error) {

	_, e := a.lookup(ref)
	return focusTarget{}, e
}
func (a *windowActivity) HasFocusManager(ref activityRef) (bool, error) {
	n, e := a.lookup(ref)
	if e != nil {
		return false, e
	}
	return n.receiver.runtime == a.window.nativeMessages, nil
}

type activityWindowBorrow struct {
	a    *windowActivity
	root nodeRef
}

func (a *windowActivity) FocusWindow(ref activityRef) (gfc.ControlFocusWindow, error) {
	n, e := a.lookup(ref)
	if e != nil {
		return nil, e
	}
	s := scene{w: a.window}

	node := s.objectByID(n.receiver.backing.id)
	root := s.borrowedNode(a.window.guiRoot, "get_window")
	if root == nil || node == nil || s.borrowedNode(node, "get_window") != root {
		return nil, errActivityProfile
	}
	return &activityWindowBorrow{a, root}, s.err
}
func (b *activityWindowBorrow) IsFocused() (bool, error) {
	s := scene{w: b.a.window}
	if s.borrowedNode(s.w.guiRoot, "get_window") != b.root {
		return false, errDialogTreeRetired
	}
	return s.integer(b.root, "has_focus") != 0, s.err
}

func (*activityWindowBorrow) SetFocus() error { return errActivityProfile }
func (*windowActivity) BeginFocusWindowTransition(activityRef) (gfc.ControlFocusWindowTransition, error) {
	return nil, errActivityProfile
}

func (a *windowActivity) MouseCaptureOwner(self activityRef) (activityRef, bool, error) {
	if a.window.buttonPointer.pressed != nil {
		return activityRef{}, false, errActivityProfile
	}
	return activityRef{}, false, nil
}
func (*windowActivity) KeyCaptureOwner(activityRef) (activityRef, bool, error) {
	return activityRef{}, false, nil
}
func (*windowActivity) ClearRootCaptureFlags(activityRef) error   { return errActivityProfile }
func (*windowActivity) ReleaseRootMouseCapture(activityRef) error { return errActivityProfile }
func (*windowActivity) ReleaseRootKeyCapture(activityRef) error   { return errActivityProfile }
func (*windowActivity) ClearInterfaceCapture() error              { return errActivityProfile }
func (a *windowActivity) MainScreenCheckboxMember(other activityRef, present bool) (bool, error) {

	if present {
		if _, e := a.lookup(other); e != nil {
			return false, e
		}
	}
	return false, nil
}
func (a *windowActivity) ProcessInputOwner() (*processinput.Owner, error) {
	if a.process == nil {
		return nil, gfc.ErrGUIRootFocusAdapter
	}
	return a.process, nil
}
