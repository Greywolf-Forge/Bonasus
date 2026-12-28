//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/processinput"
	"errors"
	"fmt"
	"slices"
)

type activityRef = gfc.ActivityRef
type focusTarget = gfc.ControlFocusTarget

var errActivityProfile = errors.New("unsupported Window control activity path")

type windowActivity struct {
	window     *Window
	snapshot   func() *gfc.Frame
	process    *processinput.Owner
	localBytes uint64
	accepted   *gfc.Frame
	nodes      map[activityRef]*activityControl
	keyboard   *activityControl
	message    *activityMessage
	tail       activityTail
}

type activityControl struct {
	activation    uint64
	request       gfc.ControlFlagWords
	style         theme.Style
	class         gfc.ActivityClass
	host          *windowActivity
	ref           activityRef
	words         gfc.ControlFocusWords
	child         focusTarget
	receiver      *nativeControlReceiver
	contextParent *activityContextProperty
	holds         uint64
}

func (n *activityControl) messageCurrent() (bool, error) {
	a := n.host
	w := a.window
	if w.activity != a || a.nodes[n.ref] != n || !w.gui.current() {
		return false, nil
	}
	if n.receiver == nil {
		return true, nil
	}
	b := n.receiver.backing
	if b == nil {
		return false, errNativeMessageProfile
	}
	s := scene{w: w}
	node := s.objectByID(b.id)
	if s.err != nil || node == nil {
		return false, s.err
	}
	if b.parent != nil {
		parent := s.objectByID(b.parent.id)
		if parent == nil || s.integer(parent, "is_ancestor_of", node) == 0 {
			return false, s.err
		}
	}
	switch {
	case n.ref.Screen == 0:
		return node == w.guiRoot, nil
	case n.ref.Allocation == 0:
		return node == w.screenRoots[n.ref.Screen].node, nil
	default:
		return node == w.gui.activityTargets[n.ref], nil
	}
}
func (n *activityControl) retainMessageTarget() error {
	if n.host.window.nativeCallDepth == 0 {
		return errNativeMessageHold
	}
	n.holds++
	return nil
}
func (n *activityControl) releaseMessageTarget() error {
	if n.holds == 0 {
		return errNativeMessageRelease
	}
	n.holds--
	return nil
}
func (a *windowActivity) Current(ref activityRef) (bool, error) {
	n := a.nodes[ref]
	if n == nil {
		return false, nil
	}
	return n.receiver.Current()
}
func (a *windowActivity) lookup(ref activityRef) (*activityControl, error) {
	live, err := a.Current(ref)
	if err != nil {
		return nil, err
	}
	if !live {
		return nil, fmt.Errorf("activity %v: %w", ref, errDialogTreeRetired)
	}
	return a.nodes[ref], nil
}
func (n *activityControl) parent() *activityControl {
	b := n.receiver.backing.parent
	if b == nil {
		return nil
	}
	return b.receiver.owner.(*activityControl)
}
func (a *windowActivity) ReadActivation(ref activityRef) (gfc.ControlActivationState, error) {
	n, err := a.lookup(ref)
	if err != nil {
		return gfc.ControlActivationState{}, err
	}
	state := gfc.ControlActivationState{PrimaryFlags: n.words.Primary, Active: n.words.Dynamic&0x02000000 != 0, CurrentChild: n.child.Ref, HasCurrentChild: n.child.Present}
	if p := n.parent(); p != nil {
		state.Parent, state.HasParent = p.ref, true
	}
	return state, nil
}
func (a *windowActivity) WriteActive(ref activityRef, value bool) error {
	n, e := a.lookup(ref)
	if e != nil {
		return e
	}
	n.words.Dynamic &^= 0x02000000
	if value {
		n.words.Dynamic |= 0x02000000
	}
	return nil
}
func (a *windowActivity) WriteCurrentChild(parent, child activityRef, present bool) error {
	n, e := a.lookup(parent)
	if e != nil {
		return e
	}
	if present {
		c, e := a.lookup(child)
		if e != nil {
			return e
		}
		if c.parent() != n {
			return errActivityProfile
		}
	}
	n.child = focusTarget{Ref: child, Present: present}
	return nil
}
func (a *windowActivity) KeyboardOwner(self activityRef) (activityRef, bool, error) {
	if _, e := a.lookup(self); e != nil {
		return activityRef{}, false, e
	}
	if a.keyboard == nil {
		return activityRef{}, false, nil
	}
	return a.keyboard.ref, true, nil
}
func (a *windowActivity) IsAncestorOrSelf(ancestor, owner activityRef) (bool, error) {
	n, e := a.lookup(owner)
	if e != nil {
		return false, e
	}
	for ; n != nil; n = n.parent() {
		if n.ref == ancestor {
			return true, nil
		}
	}
	return false, nil
}

type activityChildren struct {
	parent *activityControl
	items  []*activityControl
}

func (c *activityChildren) Count() int { return len(c.items) }
func (c *activityChildren) At(i int) (activityRef, error) {
	if i < 0 || i >= len(c.items) {
		return activityRef{}, errActivityProfile
	}
	return c.items[i].ref, nil
}
func (c *activityChildren) ReleaseReferences() (err error) {
	for _, n := range c.items {
		err = errors.Join(err, n.receiver.Release())
	}
	c.items = nil
	return err
}
func (c *activityChildren) ReleaseIterator() error {
	if c.parent == nil {
		return errNativeMessageRelease
	}
	p := c.parent
	c.parent = nil
	return p.receiver.Release()
}
func (a *windowActivity) CaptureChildren(parent, exclude activityRef, skip bool) (gfc.ControlActivationChildren, error) {
	n, e := a.lookup(parent)
	if e != nil {
		return nil, e
	}
	if e = n.receiver.Retain(); e != nil {
		return nil, e
	}
	c := &activityChildren{parent: n}
	for _, child := range n.receiver.backing.children {
		other := child.receiver.owner.(*activityControl)
		if skip && other.ref == exclude {
			continue
		}
		if e = other.receiver.Retain(); e != nil {
			return c, e
		}
		c.items = append(c.items, other)
	}
	return c, nil
}

func (a *windowActivity) attach(ref, parent activityRef, class gfc.ActivityClass, words gfc.ControlFocusWords, node nodeRef) error {
	if node == nil || a.nodes[ref] != nil {
		return errActivityProfile
	}
	var p *nativeMessageBacking
	if ref.Screen != 0 {
		n, e := a.lookup(parent)
		if e != nil {
			return e
		}
		p = n.receiver.backing
	}
	s := scene{w: a.window}
	id := uint64(s.integer(node, "get_instance_id"))
	if s.err != nil {
		return s.err
	}
	n := &activityControl{ref: ref, host: a, words: words, class: class}
	a.nodes[ref] = n
	m := a.window.nativeMessages
	r, e := m.newReceiver(n, nativePreprocessorAbsent, nativeAbsentControlPreprocessor, n.receive)
	if e != nil {
		delete(a.nodes, ref)
		return e
	}
	if _, e = newNativeMessageBacking(p, id, "", r); e != nil {
		delete(a.nodes, ref)
		return errors.Join(e, r.retire())
	}
	n.receiver = r
	r.activityProperty.receiver = r

	if p != nil {
		n.contextParent = &p.receiver.activityProperty
	}
	return nil
}
func (a *windowActivity) retire() (err error) {
	if a.keyboard != nil {
		err = a.keyboard.receiver.Release()
		a.keyboard = nil
	}
	for ref, n := range a.nodes {
		delete(a.nodes, ref)
		err = errors.Join(err, n.receiver.retire())
	}
	return err
}

type activityCursor struct {
	parent   *activityControl
	index    int
	released bool
}

func (c *activityCursor) currentControl() (*activityControl, error) {
	if c.released {
		return nil, errActivityProfile
	}
	if c.parent == nil {
		return nil, nil
	}
	children := c.parent.receiver.backing.children
	if c.index < 0 || c.index >= len(children) {
		return nil, nil
	}
	return children[c.index].receiver.owner.(*activityControl), nil
}
func (c *activityCursor) Current() (focusTarget, error) {
	n, err := c.currentControl()
	if n == nil {
		return focusTarget{}, err
	}
	return focusTarget{Ref: n.ref, Present: true}, err
}
func (c *activityCursor) Next() (bool, error) {
	if c.released {
		return false, errActivityProfile
	}
	c.index++

	return c.parent != nil && c.index >= 0 && c.index < len(c.parent.receiver.backing.children), nil
}
func (c *activityCursor) Previous() error {
	if c.released {
		return errActivityProfile
	}
	c.index--
	return nil
}
func (c *activityCursor) Clone() (gfc.ControlFocusCursor, error) {
	dst := &activityCursor{}
	return dst, dst.Assign(c)
}
func (c *activityCursor) set(parent *activityControl, index int) error {
	if c.released {
		return errActivityProfile
	}
	if parent != nil {
		if e := parent.receiver.Retain(); e != nil {
			return e
		}
	}
	old := c.parent
	c.parent, c.index = parent, index
	if old != nil {
		return old.receiver.Release()
	}
	return nil
}
func (c *activityCursor) Assign(source gfc.ControlFocusCursor) error {
	src, ok := source.(*activityCursor)
	if !ok || src.released {
		return errActivityProfile
	}
	return c.set(src.parent, src.index)
}
func (c *activityCursor) Release() error {
	e := c.set(nil, 0)
	c.released = true
	return e
}
func (a *windowActivity) NewFocusCursor() (gfc.ControlFocusCursor, error) {
	return &activityCursor{}, nil
}
func (a *windowActivity) FillFocusChildren(parent activityRef, dst gfc.ControlFocusCursor, mode uint32) (bool, error) {
	n, e := a.lookup(parent)
	if e != nil {
		return false, e
	}
	c, ok := dst.(*activityCursor)
	if !ok || (mode != 1 && mode != 3) {
		return false, errActivityProfile
	}
	if e := c.set(n, 0); e != nil {
		return false, e
	}

	if mode == 1 {
		for {
			child, e := c.currentControl()
			if e != nil || child == nil {
				return false, e
			}
			if child.words.Primary&0x8 == 0 {
				break
			}
			more, e := c.Next()
			if e != nil || !more {
				return false, e
			}
		}
	}
	return c.index >= 0 && c.index < len(n.receiver.backing.children), nil
}
func (a *windowActivity) FillFocusPosition(parent, child activityRef, dst gfc.ControlFocusCursor, mode uint32) (bool, error) {
	n, e := a.lookup(parent)
	if e != nil {
		return false, e
	}
	p, e := a.lookup(child)
	if e != nil {
		return false, e
	}
	c, ok := dst.(*activityCursor)
	if !ok || mode != 1 {
		return false, errActivityProfile
	}
	i := slices.Index(n.receiver.backing.children, p.receiver.backing)
	if i < 0 {
		return false, errActivityProfile
	}
	return true, c.set(n, i)
}
