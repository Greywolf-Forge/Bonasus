package gfc

import "errors"

var (
	ErrManagerLayoutBorrow = errors.New("manager layout set mutation during an owned tree borrow")
	ErrManagerLayoutActive = errors.New("manager layout set teardown before owner call-stack unwind")
	ErrManagerLayoutValue  = errors.New("manager layout adapter returned no matching owned value")
)

type ManagerLayoutControl interface {
	OrderKey() uint64
	RetainLayoutControl() (ManagerLayoutControl, error)
	ReleaseLayoutControl() error
	HasControlManager() (bool, error)
}

type ManagerLayoutMessage interface {
	Send(ManagerLayoutControl) (uint32, error)
	Release() error
}

type ManagerLayoutHooks struct {
	Current       func() (bool, error)
	LayoutEnabled func() (bool, error)
	PropertyID    func() (uint16, error)
	NewMessage    func(uint16) (ManagerLayoutMessage, error)
}

type ManagerLayoutSet struct {
	hooks    ManagerLayoutHooks
	root     *managerLayoutNode
	count    int
	borrowed bool
	active   int
}

type managerLayoutNode struct {
	left, right, parent *managerLayoutNode
	control             ManagerLayoutControl
	key                 uint64
	red                 bool
}

func NewManagerLayoutSet(hooks ManagerLayoutHooks) *ManagerLayoutSet {
	return &ManagerLayoutSet{hooks: hooks}
}
func (s *ManagerLayoutSet) Pending() int { return s.count }
func (s *ManagerLayoutSet) Active() bool { return s.active != 0 }
func (s *ManagerLayoutSet) current() (bool, error) {
	if s.hooks.Current == nil {
		return true, nil
	}
	return s.hooks.Current()
}

func (s *ManagerLayoutSet) Insert(control ManagerLayoutControl) (inserted bool, err error) {
	if s.borrowed {
		return false, ErrManagerLayoutBorrow
	}
	if control == nil {
		return false, ErrManagerLayoutValue
	}
	live, err := s.current()
	if err != nil || !live {
		return false, err
	}
	key := control.OrderKey()
	if key == 0 {
		return false, ErrManagerLayoutValue
	}
	var parent *managerLayoutNode
	for n := s.root; n != nil; {
		parent = n
		if key == n.key {
			return false, nil
		}
		if key < n.key {
			n = n.left
		} else {
			n = n.right
		}
	}
	s.active++
	s.borrowed = true
	defer func() { s.borrowed = false; s.active-- }()
	owned, err := control.RetainLayoutControl()
	live, after := s.current()
	err = errors.Join(err, after)
	if owned == nil {
		if err == nil {
			err = ErrManagerLayoutValue
		}
		return false, err
	}
	if owned.OrderKey() != key {
		err = errors.Join(err, ErrManagerLayoutValue)
	}
	if err != nil || !live {
		return false, errors.Join(err, owned.ReleaseLayoutControl())
	}
	n := &managerLayoutNode{control: owned, key: key, parent: parent, red: true}
	s.count++
	if parent == nil {
		s.root = n
	} else if key < parent.key {
		parent.left = n
	} else {
		parent.right = n
	}
	s.balanceInsert(n)
	return true, nil
}

func layoutRed(n *managerLayoutNode) bool { return n != nil && n.red }
func (s *ManagerLayoutSet) rotateLeft(n *managerLayoutNode) {
	r := n.right
	n.right = r.left
	if r.left != nil {
		r.left.parent = n
	}
	r.parent = n.parent
	if n.parent == nil {
		s.root = r
	} else if n == n.parent.left {
		n.parent.left = r
	} else {
		n.parent.right = r
	}
	r.left, n.parent = n, r
}
func (s *ManagerLayoutSet) rotateRight(n *managerLayoutNode) {
	l := n.left
	n.left = l.right
	if l.right != nil {
		l.right.parent = n
	}
	l.parent = n.parent
	if n.parent == nil {
		s.root = l
	} else if n == n.parent.right {
		n.parent.right = l
	} else {
		n.parent.left = l
	}
	l.right, n.parent = n, l
}
func (s *ManagerLayoutSet) balanceInsert(n *managerLayoutNode) {
	for layoutRed(n.parent) {
		p, g := n.parent, n.parent.parent
		if p == g.left {
			u := g.right
			if layoutRed(u) {
				p.red, u.red, g.red = false, false, true
				n = g
				continue
			}
			if n == p.right {
				n = p
				s.rotateLeft(n)
			}
			n.parent.red = false
			n.parent.parent.red = true
			s.rotateRight(n.parent.parent)
		} else {
			u := g.left
			if layoutRed(u) {
				p.red, u.red, g.red = false, false, true
				n = g
				continue
			}
			if n == p.left {
				n = p
				s.rotateRight(n)
			}
			n.parent.red = false
			n.parent.parent.red = true
			s.rotateLeft(n.parent.parent)
		}
	}
	s.root.red = false
}

func (s *ManagerLayoutSet) clone(n *managerLayoutNode) (copy *managerLayoutNode, complete bool, err error) {
	if n == nil {
		return nil, true, nil
	}
	live, err := s.current()
	if err != nil || !live {
		return nil, false, err
	}
	owned, err := n.control.RetainLayoutControl()
	live, after := s.current()
	err = errors.Join(err, after)
	if owned == nil {
		if err == nil {
			err = ErrManagerLayoutValue
		}
		return nil, false, err
	}
	copy = &managerLayoutNode{control: owned, key: n.key, red: n.red}
	if owned.OrderKey() != n.key {
		err = errors.Join(err, ErrManagerLayoutValue)
	}
	if err != nil || !live {
		return copy, false, err
	}
	copy.left, complete, err = s.clone(n.left)
	if err != nil || !complete {
		return copy, false, err
	}
	copy.right, complete, err = s.clone(n.right)
	return copy, complete, err
}

func releaseLayoutTree(n *managerLayoutNode) error {
	if n == nil {
		return nil
	}
	a := releaseLayoutTree(n.right)
	b := n.control.ReleaseLayoutControl()
	c := releaseLayoutTree(n.left)
	return errors.Join(a, b, c)
}
func (s *ManagerLayoutSet) clearBorrowed() error {
	err := releaseLayoutTree(s.root)

	s.root, s.count = nil, 0
	return err
}

func (s *ManagerLayoutSet) snapshotAndClear() (snapshot *managerLayoutNode, complete bool, err error) {
	s.borrowed = true
	defer func() { s.borrowed = false }()
	snapshot, complete, err = s.clone(s.root)
	if err != nil || !complete {

		err = errors.Join(err, releaseLayoutTree(snapshot))
		return nil, false, err
	}
	err = s.clearBorrowed()
	return snapshot, err == nil, err
}

func (s *ManagerLayoutSet) dispatch(control ManagerLayoutControl) (err error) {
	attached, err := control.HasControlManager()
	if err != nil || !attached {
		return err
	}
	if s.hooks.PropertyID == nil || s.hooks.NewMessage == nil {
		return ErrManagerLayoutValue
	}
	property, err := s.hooks.PropertyID()
	if err != nil {
		return err
	}
	message, err := s.hooks.NewMessage(property)
	if message == nil {
		if err == nil {
			err = ErrManagerLayoutValue
		}
		return err
	}
	defer func() { err = errors.Join(err, message.Release()) }()
	live, after := s.current()
	err = errors.Join(err, after)
	if err != nil || !live {
		return err
	}
	_, err = message.Send(control)
	return err
}
func (s *ManagerLayoutSet) visitSnapshot(n *managerLayoutNode) (bool, error) {
	live, err := s.current()
	if err != nil || !live {
		return false, err
	}
	if n == nil {
		return true, nil
	}
	if live, err = s.visitSnapshot(n.left); err != nil || !live {
		return false, err
	}
	err = s.dispatch(n.control)
	live, after := s.current()
	err = errors.Join(err, after)
	if err != nil || !live {
		return false, err
	}
	return s.visitSnapshot(n.right)
}

func (s *ManagerLayoutSet) Visit() (complete bool, err error) {
	if s.borrowed {
		return false, ErrManagerLayoutBorrow
	}
	if s.hooks.LayoutEnabled == nil {
		return false, ErrManagerLayoutValue
	}
	live, err := s.current()
	if err != nil || !live {
		return false, err
	}
	enabled, err := s.hooks.LayoutEnabled()
	if err != nil || !enabled {
		return err == nil, err
	}
	s.active++
	defer func() { s.active-- }()
	snapshot, copied, err := s.snapshotAndClear()
	defer func() {
		err = errors.Join(err, releaseLayoutTree(snapshot))
		live, after := s.current()
		err = errors.Join(err, after)
		complete = complete && live && err == nil
	}()
	if err != nil || !copied {
		return false, err
	}
	return s.visitSnapshot(snapshot)
}

func (s *ManagerLayoutSet) DiscardPending() error {
	if s.borrowed {
		return ErrManagerLayoutBorrow
	}
	if s.active != 0 {
		return ErrManagerLayoutActive
	}
	s.active++
	s.borrowed = true
	defer func() { s.borrowed = false; s.active-- }()
	return s.clearBorrowed()
}
