// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"errors"
)

const signRenderClass int32 = 27

type signDrawCalls struct {
	sign       *signEntity
	visibility func() (bool, error)
	publish    func(*nap.CurrentTree, int, int32, int32, bool) error
	debugMask  func() bool
}

func (c signDrawCalls) visible() (bool, error) {
	if c.visibility == nil {
		return false, errors.New("Sign DRAW lost its actual visibility receiver")
	}
	return c.visibility()
}
func (c signDrawCalls) flags() uint32                { return c.sign.fields.Flags }
func (c signDrawCalls) rootPresent() bool            { return !c.sign.model.owner.Borrow().IsNull() }
func (c signDrawCalls) beforeDraw() error            { return nil }
func (c signDrawCalls) priority() (int32, error)     { return 0, nil }
func (c signDrawCalls) class() int32                 { return signRenderClass }
func (c signDrawCalls) root() nap.CurrentAVReference { return c.sign.model.owner.Borrow() }
func (c signDrawCalls) drawFlag() (bool, error)      { return true, nil }
func (c signDrawCalls) emit(root nap.CurrentAVReference, class, key int32, flag bool) error {
	tree, object, err := root.Resolve()
	if err != nil {
		return err
	}
	if tree != c.sign.model.tree {
		return errors.New("Sign DRAW root left its actual namespace")
	}
	if c.publish == nil {
		return &nap.UnsupportedCurrent{Operation: "map sign: draw publication handler is missing"}
	}
	return c.publish(tree, object, class, key, flag)
}
func (c signDrawCalls) debugEnabled() bool { return c.debugMask == nil || c.debugMask() }
func (c signDrawCalls) debug() error {
	if c.debugMask == nil {
		return &nap.UnsupportedCurrent{Operation: "Sign DRAW reached absent actual debug render-mask read"}
	}
	return nil
}
func (s *signEntity) draw(visibility func() (bool, error), publish func(*nap.CurrentTree, int, int32, int32, bool) error, debugMask func() bool) error {
	if s == nil || s.retiring || s.retired {
		return errors.New("Sign DRAW lost its physical allocation")
	}
	if s.failure != nil {
		return s.failure
	}
	return s.failed(drawEntityModel[nap.CurrentAVReference](signDrawCalls{sign: s, visibility: visibility, publish: publish, debugMask: debugMask}))
}
