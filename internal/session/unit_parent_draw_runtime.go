//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type currentUnitParentDraw struct {
	runtime *unitBodyRuntime
	call    unitSubCall
}

func (c currentUnitParentDraw) billboard() error { return c.runtime.updateParentBillboard(c.call) }
func (c currentUnitParentDraw) visible() (bool, error) {
	return c.call.queries.binding.SpatialVisible()
}
func (c currentUnitParentDraw) flags() uint32 { return c.runtime.parent.Flags }
func (c currentUnitParentDraw) root(role presentation.UnitCurrentParentRole) int {
	switch role {
	case presentation.UnitCurrentParentModel:
		return c.runtime.parentRoot
	case presentation.UnitCurrentParentOverlay8C:
		if c.runtime.promotion != nil {
			return c.runtime.promotion.root
		}
	case presentation.UnitCurrentParentOverlay90:
		if c.runtime.enemy != nil {
			return c.runtime.enemy.root
		}
	}
	return -1
}
func (c currentUnitParentDraw) priority() (int32, error) {
	reader, ok := any(c.call.queries.binding).(interface {
		SpatialRenderPriority(gamecore.Provider) (int32, error)
	})
	if !ok {
		return 0, &nap.UnsupportedCurrent{Operation: "Parent draw reached absent shared vA4 receiver"}
	}
	return reader.SpatialRenderPriority(c.call.queries.provider)
}
func (c currentUnitParentDraw) class() (int32, error) {
	reader, ok := any(c.call.queries.binding).(interface{ SpatialRenderClass() int32 })
	if !ok {
		return 0, &nap.UnsupportedCurrent{Operation: "Parent draw reached absent shared mutable v04 class word"}
	}
	return reader.SpatialRenderClass(), nil
}
func (c currentUnitParentDraw) debugEnabled() bool { return c.runtime.host.render.mask&0x10 != 0 }
func (c currentUnitParentDraw) debug() error       { return nil }

func (c currentUnitParentDraw) emit(role presentation.UnitCurrentParentRole, root int, class, key int32) error {
	if root < 0 || c.call.drawParent == nil || c.call.drawCamera == nil || c.call.drawView < 0 {
		return errors.New("unit draw lost its root, view or output")
	}
	if err := c.call.queries.check(); err != nil {
		return err
	}
	runtime := c.runtime
	if err := runtime.tree.PrepareDrawFor(root, nap.OrdinaryCurrentCullCamera(c.call.drawCamera.CurrentShaderDrawCamera())); err != nil {
		return err
	}
	payload := presentation.UnitCurrentParentDraw{Role: role, RenderClass: class, Root: root}
	switch role {
	case presentation.UnitCurrentParentModel:
		if runtime.healthModel == nil {
			return errors.New("Parent draw lost physical health child after billboard")
		}
		packet, err := presentation.CapturePreparedUnitParentRenderPacket(
			runtime.tree, root, runtime.healthModel.Geometry(), *c.call.drawCamera)
		if err != nil {
			return err
		}
		payload.Packet = packet
	case presentation.UnitCurrentParentOverlay8C, presentation.UnitCurrentParentOverlay90:
		overlay := runtime.promotion
		if role == presentation.UnitCurrentParentOverlay90 {
			overlay = runtime.enemy
		}
		if overlay == nil || overlay.root != root || overlay.origin == nil || overlay.origin.Tree() != runtime.tree {
			return errors.New("Parent overlay changed before its reached snapshot")
		}
		view, err := overlay.origin.View(root, -1)
		if err != nil {
			return err
		}
		snapshot, err := presentation.CloneCurrentDraw(runtime.tree, root, runtime.host.particleProcess)
		if err != nil {
			return err
		}
		payload.Tree = snapshot
		payload.Views = []presentation.UnitCurrentView{{Tree: snapshot, View: view, Source: overlay.source}}
	default:
		return errors.New("unknown physical Parent role")
	}
	return c.call.drawParent(payload, key)
}
