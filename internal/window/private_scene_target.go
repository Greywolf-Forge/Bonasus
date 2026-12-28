//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "scene.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"unsafe"

	"bonasusx5/internal/presentation"
)

type privateSceneTarget struct {
	pool                *GeometryResidency
	spec                presentation.PrivateSceneTargetSpec
	token               presentation.PrivateSceneTarget
	port                nodeRef
	borrow              spatialTargetBorrow
	camera              uint64
	figure              spatialFigure
	rawAttempted        bool
	ready               bool
	drawing             bool
	published           bool
	lastFrame           privateSceneNativeFrame
	displays            []*privateSceneDisplayBorrow
	imageGroup          *privateSceneRenderTargetGroup
	frameClear          sourceRendererClearSnapshot
	colorInit           *privateImageColorInitialization
	frameInitialization *privateSceneTargetInitialization
	terminalPhase       uint8
	terminalPending     error
}

var _ presentation.PrivateSceneRenderer = (*GeometryResidency)(nil)

func (p *GeometryResidency) CreatePrivateSceneTarget(spec presentation.PrivateSceneTargetSpec) (presentation.PrivateSceneTarget, error) {
	if err := p.check(); err != nil {
		return 0, err
	}
	if spec.Identity.Frame == nil || spec.Width <= 0 || spec.Height <= 0 {
		return 0, errors.New("PrivateScene target lacks its actual allocation and positive extent")
	}
	for _, value := range spec.Clear {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) || value < 0 || value > 1 {
			return 0, errors.New("PrivateScene raw clear requires finite source RGBA in [0,1]")
		}
	}
	w := p.w
	for _, held := range w.privateSceneTargets {
		if held.spec.Identity.Same(spec.Identity) {
			return 0, errors.New("PrivateScene allocation already owns a target or an unfinished constructor")
		}
	}
	actual, err := w.RendererIdentity()
	if err != nil {
		return 0, err
	}
	profile := sourceDisplayLegacy
	switch {
	case actual.Backend == RendererForwardPlus && actual.Method == "forward_plus" && actual.Driver == "vulkan":
		profile = sourceDisplayMIXTypedADD
	case actual.Backend == RendererCompatibility && actual.Method == "gl_compatibility" && actual.Driver == "opengl3":
	default:
		return 0, errors.New("PrivateScene target has no qualified renderer/context")
	}
	if spec.Images != nil {
		return p.createPrivateImageTarget(spec, profile)
	}
	s := scene{w: w}
	port := s.make("SubViewport")
	if port == nil {
		return 0, errors.Join(s.err, errors.New("PrivateScene viewport constructor returned NULL"))
	}
	held := &privateSceneTarget{pool: p, spec: spec, port: port,
		figure: spatialFigure{current: &currentUnitFigure{}}}
	w.privateSceneTargets = append(w.privateSceneTargets, held)
	id := s.integer(port, "get_instance_id")
	if id > 0 {
		held.token = presentation.PrivateSceneTarget(uint64(id))
	}
	fail := func(cause error) (presentation.PrivateSceneTarget, error) {
		return held.token, fmt.Errorf("PrivateScene target constructor: %w", cause)
	}
	if s.err != nil || held.token == 0 {
		return fail(errors.Join(s.err, errors.New("viewport has no actual ObjectDB identity")))
	}

	var parent unsafe.Pointer
	var failure C.x5_win_error
	var ok C.int
	callErr := w.withNativeCall(func() { ok = C.x5_scene_parent(w.native, &parent, &failure) })
	if ok == 0 {
		callErr = errors.Join(callErr, errors.New(C.GoString(&failure.text[0])))
	}
	if callErr != nil {
		return fail(callErr)
	}
	s.set(nodeRef(parent), "add_child", port)
	s.set(port, "set_update_mode", 0)
	s.set(port, "set_clear_mode", 0)
	s.set(port, "set_use_own_world_3d", true)
	s.set(port, "set_disable_3d", false)

	s.set(port, "set_transparent_background", true)
	s.set(port, "set_use_hdr_2d", profile.requiresUNORM8())
	s.set(port, "set_msaa_2d", 0)
	s.set(port, "set_msaa_3d", 0)
	s.set(port, "set_screen_space_aa", 0)
	s.set(port, "set_use_taa", false)
	s.set(port, "set_use_debanding", false)
	s.set(port, "set_use_xr", false)
	s.set(port, "set_use_occlusion_culling", false)
	s.set(port, "set_debug_draw", 0)
	s.set(port, "set_vrs_mode", 0)
	s.set(port, "set_scaling_3d_scale", float64(1))
	if s.err != nil {
		return fail(s.err)
	}
	if err := w.privateSceneNativeSize(port, spec.Width, spec.Height); err != nil {
		return fail(err)
	}
	if err := w.privateSceneNativeDisable2D(port, true); err != nil {
		return fail(err)
	}
	if _, err := w.configureSourceDisplayTarget(port, profile); err != nil {
		return fail(err)
	}
	held.borrow, err = w.borrowSpatialTarget(port)
	if err != nil {
		return fail(err)
	}
	if held.borrow.id != uint64(held.token) || held.borrow.profile != profile {
		return fail(errors.New("target borrow changed its physical identity or output profile"))
	}

	if _, err := w.privateSceneNativeObserve(port); err != nil {
		return fail(err)
	}
	held.camera, err = w.privateSceneNativeCameraCreate(port)
	if err != nil {
		return fail(err)
	}
	enabled, _, err := w.privateSceneNativeRawClearState(port)
	if err != nil || enabled {
		return fail(errors.Join(err, errors.New("new PrivateScene viewport already has a raw clear owner")))
	}
	held.rawAttempted = true
	color := rgba{spec.Clear[0], spec.Clear[1], spec.Clear[2], spec.Clear[3]}
	if err := w.privateSceneNativeRawClear(port, true, color); err != nil {
		return fail(err)
	}
	enabled, observed, err := w.privateSceneNativeRawClearState(port)
	if err != nil {
		return fail(err)
	}
	if !enabled || !privateSceneSameRGBA(observed, color) {
		return fail(errors.New("provider refused the actual PrivateScene raw clear"))
	}
	state, err := w.privateSceneNativeObserve(port)
	if err != nil {
		return fail(err)
	}
	if state.Status != privateSceneRawFrameRefused || state.Reason != privateSceneRawReasonReconfigured ||
		state.RawSceneClearSubmitted || state.ScenePathCompleted {
		return fail(errors.New("new PrivateScene clear reported an unexpected pre-DRAW state"))
	}
	held.ready = true
	return held.token, nil
}

func privateSceneSameRGBA(a, b rgba) bool {
	return math.Float32bits(a.R) == math.Float32bits(b.R) &&
		math.Float32bits(a.G) == math.Float32bits(b.G) &&
		math.Float32bits(a.B) == math.Float32bits(b.B) &&
		math.Float32bits(a.A) == math.Float32bits(b.A)
}

func (p *GeometryResidency) privateSceneTarget(token presentation.PrivateSceneTarget) (*privateSceneTarget, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if token != 0 {
		for _, held := range p.w.privateSceneTargets {
			if held.token == token {
				if held.pool != p {
					return nil, errors.New("PrivateScene target belongs to another geometry owner")
				}
				return held, nil
			}
		}
	}
	return nil, errors.New("PrivateScene target is NULL, foreign or retired")
}

func (p *GeometryResidency) SetPrivateSceneTargetClear(token presentation.PrivateSceneTarget, color [4]float32) error {
	held, err := p.privateSceneTarget(token)
	if err != nil {
		return err
	}
	if !held.ready || held.port == nil {
		return errors.New("PrivateScene clear store requires a live completed target")
	}
	if held.drawing || p.w.privateSceneScope != nil && p.w.privateSceneScope.target == held {
		return errors.New("PrivateScene clear cannot change inside its active DRAW")
	}

	held.spec.Clear = color
	return nil
}

func (p *GeometryResidency) DestroyPrivateSceneTarget(token presentation.PrivateSceneTarget) error {
	held, err := p.privateSceneTarget(token)
	if err != nil {
		return err
	}
	return p.w.destroyPrivateSceneTarget(held)
}

func (w *Window) destroyPrivateSceneTarget(held *privateSceneTarget) error {
	if err := w.check(); err != nil {
		return err
	}
	if held == nil || held.pool == nil || held.pool.w != w || !slices.Contains(w.privateSceneTargets, held) {
		return errors.New("PrivateScene teardown lost its actual Window target")
	}
	if held.drawing {
		return errors.New("PrivateScene target cannot retire inside its active DRAW")
	}
	if held.colorInit != nil {
		return errors.New("PrivateScene target cannot retire before its color-only native prefix is released")
	}
	held.ready, held.published = false, false
	if err := w.detachPrivateSceneDisplays(held); err != nil {
		return err
	}

	if g := held.imageGroup; g != nil && g.selected {
		accepted, err := w.privateImageGroupScope(g.native, false, held.spec.Clear)
		if accepted {
			g.selected = false
		}
		if err != nil {
			return err
		}
		if !accepted {
			return errors.New("private target terminal could not end its native group selection")
		}
	}
	if err := w.withNativeCall(func() { held.figure.release(w, true) }); err != nil {
		return err
	}
	if err := held.releaseSourceSlots(); err != nil {
		return err
	}
	if held.port != nil && held.rawAttempted {
		if err := w.privateSceneNativeRawClear(held.port, false, rgba{}); err != nil {
			return err
		}
		enabled, _, err := w.privateSceneNativeRawClearState(held.port)
		if err != nil {
			return err
		}
		if enabled {
			return errors.New("PrivateScene raw clear remains live during target retirement")
		}
		held.rawAttempted = false
	}
	if held.imageGroup != nil {
		held.camera = 0
	}
	if held.camera != 0 {
		freed, err := w.privateSceneNativeCameraFree(held.port, held.camera)
		if freed {
			held.camera = 0
		}
		if err != nil {
			return err
		}
		if !freed {
			return errors.New("PrivateScene camera RID was not released")
		}
	}
	if held.port != nil {

		destroyed := false
		err := w.withNativeCall(func() {
			C.x5_scene_destroy(w.native, unsafe.Pointer(held.port))
			destroyed = true
		})
		if destroyed {
			held.port = nil
			held.borrow = spatialTargetBorrow{}
		}
		if err != nil {
			return err
		}
	}
	held.borrow = spatialTargetBorrow{}
	w.privateSceneTargets = slices.DeleteFunc(w.privateSceneTargets, func(value *privateSceneTarget) bool { return value == held })
	return nil
}

func (w *Window) closePrivateSceneTargets(pool *GeometryResidency) error {
	var result error
	for _, held := range slices.Clone(w.privateSceneTargets) {
		if pool == nil || held.pool == pool {
			result = errors.Join(result, w.destroyPrivateSceneTarget(held))
		}
	}
	return result
}

func (held *privateSceneTarget) releaseSourceSlots() error {
	for held.terminalPhase < 3 {
		var call func() error
		switch held.terminalPhase {
		case 0:
			if held.spec.Alpha != nil {
				call = held.spec.Alpha.ReleaseAccumulator
			}
		case 1:
			if held.spec.Images != nil {
				call = held.spec.Images.Release
			}
		case 2:
			if held.spec.Alpha != nil {
				call = held.spec.Alpha.ReleaseSaved
			}
		}
		if call != nil {
			if err := resumePrivateImageCall(&held.terminalPending, call); err != nil {
				return err
			}
		}
		held.terminalPending = nil
		held.terminalPhase++
	}
	return nil
}
