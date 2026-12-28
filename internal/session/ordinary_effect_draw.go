// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"errors"
)

type ordinaryEffectDrawCalls struct {
	model     *ordinaryEffectModel
	publish   func(*nap.CurrentTree, int, int32, int32, bool) error
	debugMask func() bool
}

func (c ordinaryEffectDrawCalls) visible() (bool, error)   { return c.model.SpatialVisible() }
func (c ordinaryEffectDrawCalls) flags() uint32            { return c.model.fields.Flags }
func (c ordinaryEffectDrawCalls) rootPresent() bool        { return c.model.SpatialRootPresent() }
func (c ordinaryEffectDrawCalls) beforeDraw() error        { return nil }
func (c ordinaryEffectDrawCalls) priority() (int32, error) { return 0, nil }
func (c ordinaryEffectDrawCalls) class() int32             { return c.model.renderClass }
func (c ordinaryEffectDrawCalls) root() int                { return c.model.root }
func (c ordinaryEffectDrawCalls) drawFlag() (bool, error)  { return false, nil }
func (c ordinaryEffectDrawCalls) emit(root int, class, key int32, flag bool) error {
	if c.publish == nil {
		return &nap.UnsupportedCurrent{Operation: "effect: no handler to publish the model for drawing"}
	}
	return c.publish(c.model.tree, root, class, key, flag)
}
func (c ordinaryEffectDrawCalls) debugEnabled() bool { return c.debugMask == nil || c.debugMask() }
func (c ordinaryEffectDrawCalls) debug() error {
	if c.debugMask == nil {
		return &nap.UnsupportedCurrent{Operation: "ordinary DRAW reached missing live debug render-mask read"}
	}
	return nil
}
func (m *ordinaryEffectModel) draw(publish func(*nap.CurrentTree, int, int32, int32, bool) error, debugMask func() bool) error {
	if m == nil {
		return errors.New("ordinary DRAW has no physical model")
	}
	return drawEntityModel[int](ordinaryEffectDrawCalls{m, publish, debugMask})
}
