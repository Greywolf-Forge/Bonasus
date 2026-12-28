//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "scene.h"
*/
import "C"

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"fmt"
	"unsafe"
)

func (p *GeometryResidency) createPrivateImageTarget(spec presentation.PrivateSceneTargetSpec, profile sourceDisplayTargetProfile) (presentation.PrivateSceneTarget, error) {
	if spec.AllocationWidth <= 0 || spec.AllocationHeight <= 0 {
		return 0, errors.New("PrivateScene image target lacks its actual allocation dimensions")
	}
	ref, err := spec.Images.Texture()
	if err != nil {
		return 0, err
	}
	value, err := spec.Images.Group()
	if err != nil {
		return 0, err
	}
	if ref.IsNull() || value == nil {
		return 0, &nap.UnsupportedCurrent{Operation: "PrivateScene Images requires the actual pool/factory caller to populate +40/+44 before target creation"}
	}
	group, ok := value.(*privateSceneRenderTargetGroup)
	if !ok || group == nil || group.pool != p || !group.ready || group.retiring || group.native == 0 || group.references == 0 {
		return 0, errors.New("PrivateScene image target has no owned physical group in this Window")
	}
	rendered, err := ref.RenderedTexture()
	if err != nil {
		return 0, err
	}
	data, err := rendered.RendererData()
	if err != nil {
		return 0, err
	}
	payload, ok := data.(*renderedImagePayload)
	if !ok || payload == nil || payload.image != group.image || payload.phase != 0 || group.image.texture != rendered ||
		group.state.width != uint32(spec.AllocationWidth) || group.state.height != uint32(spec.AllocationHeight) || group.state.unorm8 != profile.requiresUNORM8() {
		return 0, errors.New("PrivateScene image/group changed its actual logical identity, extent or output profile")
	}

	w := p.w
	s := scene{w: w}
	node := s.make("Node3D")
	if node == nil {
		return 0, errors.Join(s.err, errors.New("PrivateScene image target node returned NULL"))
	}
	held := &privateSceneTarget{pool: p, spec: spec, port: node, imageGroup: group, camera: group.state.camera,
		figure: spatialFigure{current: &currentUnitFigure{}}}
	w.privateSceneTargets = append(w.privateSceneTargets, held)
	id := s.integer(node, "get_instance_id")
	if id > 0 {
		held.token = presentation.PrivateSceneTarget(uint64(id))
	}
	fail := func(err error) (presentation.PrivateSceneTarget, error) {
		return held.token, fmt.Errorf("private image target: %w", err)
	}
	if s.err != nil || held.token == 0 {
		return fail(errors.Join(s.err, errors.New("image target has no physical node identity")))
	}
	var parent unsafe.Pointer
	var failure C.x5_win_error
	var accepted C.int
	err = w.withNativeCall(func() { accepted = C.x5_scene_parent(w.native, &parent, &failure) })
	if accepted == 0 {
		err = errors.Join(err, errors.New(C.GoString(&failure.text[0])))
	}
	if err != nil {
		return fail(err)
	}
	s.set(nodeRef(parent), "add_child", node)
	if s.err != nil {
		return fail(s.err)
	}
	if err = w.privateImageGroupTarget(group.native, node); err != nil {
		return fail(err)
	}
	held.borrow, err = w.borrowSpatialTarget(node)
	if err != nil {
		return fail(err)
	}
	if held.borrow.id != uint64(held.token) || held.borrow.profile != profile {
		return fail(errors.New("image target borrow changed physical identity/profile"))
	}
	held.ready = true
	return held.token, nil
}

func (p *GeometryResidency) beginPrivateSceneTargetFrame(held *privateSceneTarget) error {
	if err := p.check(); err != nil {
		return err
	}
	if held == nil || held.pool != p || !held.ready || held.drawing || held.colorInit != nil || held.imageGroup == nil {
		return &nap.UnsupportedCurrent{Operation: "PrivateScene frame requires the actual ready independent image group"}
	}
	g := held.imageGroup
	if !g.ready || g.retiring || g.references == 0 || g.selected || g.native == 0 {
		return errors.New("private image group cannot admit another frame")
	}
	if err := p.w.checkSynchronousRenderer(); err != nil {
		return err
	}
	w := p.w
	if w.drawFailure != nil {
		return w.drawFailure
	}
	if w.privateSceneScope != nil {
		return errors.New("private frame overlaps an active source DRAW")
	}
	progress, err := w.DrawProgress()
	if err != nil {
		return err
	}
	if !w.drawRunning {
		if progress.Begun != progress.Completed || w.nativeIterating || w.nativeDraining {
			return errors.New("private frame overlaps an unfinished native iteration")
		}
	} else if progress != w.drawFrame || progress.Begun != progress.Completed+1 {
		return errors.New("private frame lost its actual outer DRAW scope")
	}
	state, err := p.w.privateImageGroupObserve(g.native)
	if err != nil {
		return err
	}
	if !state.ready || state.camera != held.camera || state.target != g.state.target || state.image != g.state.image {
		return errors.New("private frame lost its actual native group resources")
	}

	return w.publishPrivateImageGroupSequence(g.native, nil)
}

func (p *GeometryResidency) selectPrivateSceneTargetFrame(held *privateSceneTarget) error {
	if err := p.check(); err != nil {
		return err
	}
	if held == nil || held.pool != p || !held.ready {
		return errors.New("private frame selection lost its actual ready target")
	}

	g := held.imageGroup
	clear, accepted, err := p.w.sourceRendererClear.beginNormal7(held.spec.Clear, func(rgba [4]float32) (bool, error) {
		if g == nil || g.selected || g.retiring || held.colorInit != nil {
			return false, errors.New("private frame group is unavailable for selection")
		}
		return p.w.beginSourceRendererNormal7Group(g, rgba)
	})
	if accepted {
		g.selected = true
		held.frameClear = clear
	}
	if err != nil {
		return err
	}
	if !accepted {
		return errors.New("provider refused actual group begin7")
	}
	return nil
}
func (p *GeometryResidency) endPrivateSceneTargetFrame(held *privateSceneTarget) error {
	if err := p.check(); err != nil {
		return err
	}
	g := held.imageGroup
	if g == nil || !g.selected || held.drawing || !held.published {
		return errors.New("private group end requires its completed physical DRAW")
	}
	accepted, err := p.w.privateImageGroupScope(g.native, false, held.spec.Clear)
	if accepted {
		g.selected = false
	}
	if err != nil {
		return err
	}
	if !accepted {
		return errors.New("provider refused actual group end")
	}
	return nil
}
