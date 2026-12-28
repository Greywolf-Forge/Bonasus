//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "texture.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type privateSceneDisplayBorrow struct {
	target *privateSceneTarget
	image  *residentRenderedImage
	tree   *DialogTree
	node   nodeRef
	id     uint64
}

func (b *privateSceneDisplayBorrow) resolveDisplay(w *Window) (nodeRef, error) {
	if b == nil || b.tree == nil || b.tree.window != w || b.node == nil || b.id == 0 {
		return nil, errors.New("PrivateScene display has no physical GUI owner")
	}
	s := scene{w: w}
	node := s.objectByID(b.id)
	if s.err != nil {
		return nil, s.err
	}
	if node != nil && node != b.node {
		return nil, fmt.Errorf("PrivateScene display %d resolves to another native object", b.id)
	}
	return node, nil
}

func (b *privateSceneDisplayBorrow) sourceTarget(w *Window) (nodeRef, error) {
	if b.target == nil && b.image != nil {
		if b.image.pool == nil || b.image.pool.w != w || !b.image.ShaderTextureObjectReady() {
			return nil, errors.New("passive rendered image lost its physical reference")
		}
		return nil, nil
	}
	held := b.target
	if held == nil || held.pool == nil || held.pool.w != w || !held.ready ||
		!held.published || held.drawing || held.port == nil || held.token == 0 ||
		held.borrow.id != uint64(held.token) || !slices.Contains(w.privateSceneTargets, held) {
		return nil, errors.New("PrivateScene display requires its completed published target")
	}
	port, err := held.borrow.resolve(w)
	if err != nil {
		return nil, err
	}
	if port != held.port {
		return nil, errors.New("PrivateScene display target changed its native identity")
	}
	var frame privateSceneNativeFrame
	if held.imageGroup != nil {
		state, observeErr := w.privateImageGroupObserve(held.imageGroup.native)
		if observeErr != nil {
			return nil, observeErr
		}
		frame = state.frame
	} else {
		frame, err = w.privateSceneNativeObserve(port)
		if err != nil {
			return nil, err
		}
	}
	if b.target != held || !held.ready || !held.published || held.drawing || held.port != port ||
		frame != held.lastFrame || frame.Status != privateSceneRawFrameSubmitted ||
		frame.Reason != privateSceneRawReasonNone || !frame.RawSceneClearSubmitted || !frame.ScenePathCompleted {
		return nil, errors.New("PrivateScene display lost its actual completed target image")
	}
	return port, nil
}

func (s *scene) privateSceneDisplay(parent nodeRef, scr gfc.Screen, v gfc.ScreenWidget) (nodeRef, error) {
	return s.privateSceneDisplayForRoot(parent, scr.Handle(), v)
}

func (s *scene) privateSceneDisplayForRoot(parent nodeRef, rootID uint64, v gfc.ScreenWidget) (nodeRef, error) {
	if !s.checkNativeGuard() {
		return nil, s.err
	}
	if s.tree == nil || s.tree.frame == nil || s.tree.window != s.w {
		return nil, errors.New("PrivateScene display has no GFC publication owner")
	}
	identity := presentation.PrivateSceneIdentity{Frame: s.tree.frame, Screen: rootID, Allocation: v.Allocation()}
	var held *privateSceneTarget
	for _, candidate := range s.w.privateSceneTargets {
		if candidate.spec.Identity.Same(identity) {
			if held != nil {
				return nil, errors.New("PrivateScene allocation has multiple native targets")
			}
			held = candidate
		}
	}
	if held == nil {
		return nil, fmt.Errorf("SDK PrivateScene %d/%d has no native target", identity.Screen, identity.Allocation)
	}
	if held.imageGroup != nil && (held.spec.Width != held.spec.AllocationWidth || held.spec.Height != held.spec.AllocationHeight) {
		return nil, &nap.UnsupportedCurrent{Operation: "PrivateScene GUI requested/allocation extent differs; source UV/crop carrier is not bound"}
	}
	b := &privateSceneDisplayBorrow{target: held, tree: s.tree}
	port, err := b.sourceTarget(s.w)
	if err != nil {
		return nil, err
	}

	display := s.make("TextureRect")
	if s.err != nil {
		return nil, errors.Join(s.err, s.w.destroySceneNode(display))
	}
	read := scene{w: s.w}
	b.node, b.id = display, uint64(read.integer(display, "get_instance_id"))
	if read.err != nil || b.id == 0 {
		return nil, errors.Join(read.err, errors.New("PrivateScene display has no native instance ID"), s.w.destroySceneNode(display))
	}
	held.displays = append(held.displays, b)
	s.tree.privateSceneDisplays = append(s.tree.privateSceneDisplays, b)

	view := *s
	outer := s.nativeGuard
	view.nativeGuard = func() error {
		if outer != nil {
			if err := outer(); err != nil {
				return err
			}
		}
		if _, err := b.sourceTarget(s.w); err != nil {
			return err
		}
		node, err := b.resolveDisplay(s.w)
		if err == nil && node == nil {
			err = errors.New("PrivateScene display retired during publication")
		}
		return err
	}
	view.set(parent, "add_child", display)
	view.compositeViewport(display)
	view.set(display, "set_mouse_filter", 2)
	view.set(display, "set_focus_mode", 0)
	view.set(display, "set_expand_mode", 1)
	view.set(display, "set_stretch_mode", 0)
	if view.checkNativeGuard() {

		if held.imageGroup != nil {
			image := held.imageGroup.image
			if err := image.retainGPU(); err != nil {
				view.err = err
			} else {
				b.image = image
				var failure C.x5_win_error
				var ok C.int
				callErr := s.w.withNativeCall(func() { ok = C.x5_texture_bind(s.w.native, unsafe.Pointer(display), image.native, &failure) })
				view.err = privateSceneNativeResult(ok, &failure, callErr)
			}
		} else {
			view.copyProperty(port, "get_texture", display, "set_texture")
		}
		view.checkNativeGuard()
	}
	s.err = view.err
	return display, s.err
}

func (b *privateSceneDisplayBorrow) forgetTarget() {
	if b.target != nil {
		b.target.displays = slices.DeleteFunc(b.target.displays, func(other *privateSceneDisplayBorrow) bool { return other == b })
		b.target = nil
	}
}

func (w *Window) detachPrivateSceneDisplays(held *privateSceneTarget) error {
	if err := w.check(); err != nil {
		return err
	}
	if held == nil || held.pool == nil || held.pool.w != w {
		return errors.New("PrivateScene display detach has a foreign target owner")
	}
	var result error
	for _, b := range slices.Clone(held.displays) {

		if !slices.Contains(held.displays, b) {
			continue
		}
		if b == nil || b.target != held {
			result = errors.Join(result, errors.New("PrivateScene target has a foreign display receipt"))
			continue
		}
		if b.image != nil {
			b.forgetTarget()
			continue
		}
		node, err := b.resolveDisplay(w)
		if err == nil && node != nil {
			s := scene{w: w}
			s.set(node, "set_texture", nodeRef(nil))
			err = s.err
		}
		if err != nil {
			result = errors.Join(result, err)
			continue
		}
		b.forgetTarget()
	}
	return result
}

func (t *DialogTree) closePrivateSceneDisplays() error {
	var result error
	for _, b := range slices.Clone(t.privateSceneDisplays) {
		if b == nil || b.tree != t {
			result = errors.Join(result, errors.New("GUI has a foreign PrivateScene display receipt"))
			continue
		}
		node, err := b.resolveDisplay(t.window)
		if err == nil && node != nil {
			s := scene{w: t.window}
			s.set(node, "set_texture", nodeRef(nil))
			err = s.err
		}
		if err != nil {
			result = errors.Join(result, err)
			continue
		}
		if b.image != nil {
			b.image.releaseGPUTextureOnOwner()
			b.image = nil
		}
		b.forgetTarget()

		if node != nil {
			result = errors.Join(result, t.window.destroySceneNode(node))
		}
		t.privateSceneDisplays = slices.DeleteFunc(t.privateSceneDisplays, func(other *privateSceneDisplayBorrow) bool { return other == b })
		b.node, b.tree = nil, nil
	}
	return result
}
