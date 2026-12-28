//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "water_native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
)

type waterTargetState struct {
	window, image, group, camera uint64
	width, height                uint32
	ready, selected              bool
}
type waterTarget struct {
	native      *C.x5_water_target
	initial     waterTargetState
	scene       spatialImageTarget
	group       privateImageGroupState
	ground      []spatialPart
	sourceHolds uint32
}

func (w *Window) createWaterTarget(target *waterTarget, side uint32) error {
	if err := w.check(); err != nil {
		return err
	}
	if target == nil || target.native != nil || target.initial != (waterTargetState{}) || len(target.ground) != 0 || !target.scene.empty() {
		return errors.New("Water target constructor requires an empty owning slot")
	}
	var failure C.x5_win_error
	var ok C.int
	err := w.withNativeCall(func() {
		ok = C.x5_water_target_create(w.native, C.uint32_t(side), &target.native, &failure)
	})
	if ok == 0 {
		err = errors.Join(errors.New(C.GoString(&failure.text[0])), err)
	}
	if err != nil {
		return err
	}
	target.initial, err = w.observeWaterTarget(target)
	if err != nil {
		return err
	}
	if !target.initial.ready || target.initial.selected || target.initial.width != side || target.initial.height != side {
		return errors.New("Water target constructor did not leave the actual image ready and idle")
	}
	group, err := w.privateImageGroupObserve(target.initial.group)
	if err != nil {
		return err
	}
	if !waterGroupMatchesTarget(target.initial, group) || group.selected || group.normalMode != 0 {
		return errors.New("Water constructor lost its actual render-target/scenario binding")
	}
	target.group = group

	return w.createSpatialImageTarget(&target.scene, target.initial.group, sourceDisplayMIXTypedADD)
}

func (w *Window) observeWaterTarget(target *waterTarget) (waterTargetState, error) {
	if err := w.check(); err != nil {
		return waterTargetState{}, err
	}
	if target == nil || target.native == nil {
		return waterTargetState{}, errors.New("Water target is absent or retired")
	}
	var native C.x5_water_target_state_v1
	var failure C.x5_win_error
	var ok C.int
	err := w.withNativeCall(func() {
		ok = C.x5_water_target_observe(w.native, target.native, &native, &failure)
	})
	if ok == 0 {
		err = errors.Join(errors.New(C.GoString(&failure.text[0])), err)
	}
	if err != nil {
		return waterTargetState{}, err
	}
	return waterTargetState{
		window: uint64(native.window), image: uint64(native.image),
		group: uint64(native.group), camera: uint64(native.camera),
		width: uint32(native.width), height: uint32(native.height),
		ready: native.ready != 0, selected: native.selected != 0,
	}, nil
}

func (w *Window) releaseWaterTarget(target *waterTarget) error {
	if err := w.check(); err != nil {
		return err
	}
	if target == nil {
		return nil
	}
	if err := target.requireUnheld(); err != nil {
		return err
	}
	if target.scene.node != nil {
		state, err := w.observeWaterTarget(target)
		if err != nil {
			return err
		}
		if state.selected {
			return errors.New("Water target cannot retire its node while the group is selected")
		}
	}

	if err := target.trimGround(w, 0); err != nil {
		return err
	}
	if err := w.releaseSpatialImageTarget(&target.scene); err != nil {
		return err
	}
	if target.native == nil {
		return nil
	}
	var failure C.x5_win_error
	var ok, freed C.int
	err := w.withNativeCall(func() {
		ok = C.x5_water_target_drop(w.native, target.native, &freed, &failure)
	})
	if freed != 0 {
		target.native = nil
		target.initial = waterTargetState{}
		target.group = privateImageGroupState{}
	}
	if ok == 0 {
		err = errors.Join(errors.New(C.GoString(&failure.text[0])), err)
	} else if freed == 0 {
		err = errors.Join(errors.New("Water target retirement did not release its actual owner"), err)
	}
	return err
}

func (target *waterTarget) samplerReady() bool {
	return target != nil && target.native != nil && target.initial.ready && target.scene.ready
}

func (target *waterTarget) texture() (cachedTexture, error) {
	if !target.samplerReady() {
		return cachedTexture{}, errors.New("Water sampler has no completed target constructor")
	}
	ref := C.x5_water_target_texture(target.native)
	if ref == nil {
		return cachedTexture{}, errors.New("Water sampler lost its independently owned native image")
	}
	return cachedTexture{ref: ref, mipCount: 1, info: SceneTexture{
		Path:  fmt.Sprintf("render-target:%x", target.initial.image),
		Width: target.initial.width, Height: target.initial.height,
	}}, nil
}

func (w *Window) currentWaterDrawContext(target *waterTarget) (currentDrawContext, error) {
	state, err := w.observeWaterTarget(target)
	if err != nil {
		return currentDrawContext{}, err
	}
	initial := target.initial
	if !state.ready || state.selected || state != initial {
		return currentDrawContext{}, errors.New("Water draw changed its idle image/group/camera binding")
	}
	if _, err := w.observeWaterGroup(target); err != nil {
		return currentDrawContext{}, err
	}
	borrow, err := target.scene.resolve(w, state.group)
	if err != nil {
		return currentDrawContext{}, err
	}
	return w.currentObjectDrawContext(borrow)
}

func waterGroupMatchesTarget(target waterTargetState, group privateImageGroupState) bool {
	return group.ready && group.unorm8 && group.target != 0 && group.scenario != 0 &&
		group.window == target.window && group.image == target.image &&
		group.camera == target.camera && group.width == target.width && group.height == target.height
}

func (w *Window) observeWaterGroup(target *waterTarget) (privateImageGroupState, error) {
	if err := w.check(); err != nil {
		return privateImageGroupState{}, err
	}
	if target == nil || target.native == nil || target.group.target == 0 {
		return privateImageGroupState{}, errors.New("Water has no reached native group identity")
	}
	group, err := w.privateImageGroupObserve(target.initial.group)
	if err != nil {
		return privateImageGroupState{}, err
	}
	if !waterGroupMatchesTarget(target.initial, group) ||
		group.target != target.group.target || group.scenario != target.group.scenario {
		return privateImageGroupState{}, errors.New("Water image changed its actual render-target/scenario")
	}
	return group, nil
}

func (target *waterTarget) RetainCurrentRenderTargetGroup() error {
	if target == nil || target.scene.owner == nil || !target.scene.ready || target.scene.failure != nil || target.native == nil {
		return errors.New("Water group hold has no completed owning target")
	}
	w := target.scene.owner
	if err := w.check(); err != nil {
		return err
	}
	if target.sourceHolds == math.MaxUint32 {
		return errors.New("Water group hold overflow")
	}
	if _, err := w.observeWaterGroup(target); err != nil {
		return err
	}
	target.sourceHolds++
	return nil
}

func (target *waterTarget) ReleaseCurrentRenderTargetGroup() error {
	if target == nil || target.scene.owner == nil || target.native == nil || target.sourceHolds == 0 {
		return errors.New("Water group release lost its actual retained owner")
	}
	if err := target.scene.owner.check(); err != nil {
		return &privateImageError{err, target.ReleaseCurrentRenderTargetGroup}
	}
	target.sourceHolds--
	return nil
}

func (target *waterTarget) requireUnheld() error {
	if target != nil && target.sourceHolds != 0 {
		return errors.New("Water target is retained by the shared SOURCE renderer or its reached capture")
	}
	return nil
}
