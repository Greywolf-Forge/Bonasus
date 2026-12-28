//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "spatial_domain.h"
#include "unit_mesh.h"
#include "private_image_native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

type spatialTargetBorrow struct {
	owner   *Window
	id      uint64
	domain  bool
	profile sourceDisplayTargetProfile
}

func (w *Window) borrowSpatialTarget(target nodeRef) (spatialTargetBorrow, error) {
	access, err := w.drawAccess()
	if err != nil {
		return spatialTargetBorrow{}, err
	}
	return access.borrowSpatialTarget(target)
}

func (a drawAccess) borrowSpatialTarget(target nodeRef) (spatialTargetBorrow, error) {
	w := a.window
	if target == nil {
		return spatialTargetBorrow{}, errors.New("missing staged spatial target")
	}

	buf := w.borrowSceneCall("", 0)
	defer w.releaseSceneCall(buf)
	if C.x5_source_display_target_borrow_profile(w.native, unsafe.Pointer(target), &buf.targetID, &buf.targetProfile, &buf.failure) == 0 {
		return spatialTargetBorrow{}, errors.New(C.GoString(&buf.failure.text[0]))
	}
	id, profile := buf.targetID, buf.targetProfile
	if profile < 0 || profile > C.int(sourceDisplayMIXTypedADD) {
		return spatialTargetBorrow{}, errors.New("staged spatial target has an unknown profile")
	}
	return spatialTargetBorrow{owner: w, id: uint64(id), domain: profile != 0, profile: sourceDisplayTargetProfile(profile)}, nil
}

func (b spatialTargetBorrow) resolve(w *Window) (nodeRef, error) {
	target, err := b.resolveNode(w)
	if err != nil {
		return nil, err
	}

	if b.profile.requiresUNORM8() {
		upload := w.borrowSceneCall("", 0)
		defer w.releaseSceneCall(upload)
		if C.x5_source_display_target_validate_profile(w.native, unsafe.Pointer(target), C.int(b.profile), &upload.failure) == 0 {
			return nil, errors.New(C.GoString(&upload.failure.text[0]))
		}
	}
	return target, nil
}

func (b spatialTargetBorrow) resolveNode(w *Window) (nodeRef, error) {
	if b.owner != w || b.id == 0 {
		return nil, errors.New("staged spatial target has no matching Window borrow")
	}
	if err := w.check(); err != nil {
		return nil, err
	}
	s := scene{w: w}
	target := s.objectByID(b.id)
	if s.err != nil {
		return nil, s.err
	}
	if target == nil {
		return nil, fmt.Errorf("staged spatial target %d was retired", b.id)
	}
	if b.domain != (b.profile != sourceDisplayLegacy) {
		return nil, errors.New("staged spatial target borrow changed its profile/domain pair")
	}
	return target, nil
}

func (w *Window) prepareSpatialPartTarget(part *spatialPart, target spatialTargetBorrow) (nodeRef, error) {
	if target.id == 0 && target.owner == nil {
		return nil, nil
	}
	if _, err := target.resolve(w); err != nil {
		return nil, err
	}
	s := scene{w: w}
	id := s.integer(part.node, "get_instance_id")
	if s.err != nil {
		return nil, s.err
	}
	if id <= 0 {
		return nil, errors.New("staged spatial instance has no ObjectDB identity")
	}
	part.displayTarget, part.displayInstance, part.displayPending = target, uint64(id), true
	return w.spatialPartBindTarget(part)
}

func (w *Window) spatialPartTargetNodes(part *spatialPart) (nodeRef, nodeRef, error) {
	target, err := part.displayTarget.resolveNode(w)
	if err != nil {
		return nil, nil, err
	}
	if part.displayInstance == 0 {
		return nil, nil, errors.New("staged spatial instance lost its identity")
	}
	s := scene{w: w}
	instance := s.objectByID(part.displayInstance)
	if s.err != nil {
		return nil, nil, s.err
	}
	if instance == nil || instance != part.node {
		return nil, nil, fmt.Errorf("staged spatial instance %d was retired or replaced", part.displayInstance)
	}
	return instance, target, nil
}

func (w *Window) checkSpatialPartTarget(part *spatialPart, pending bool) (nodeRef, error) {
	if part == nil {
		return nil, errors.New("missing spatial material borrower")
	}
	if part.displayTarget.id == 0 && part.displayTarget.owner == nil {
		return nil, nil
	}
	instance, target, err := w.spatialPartTargetNodes(part)
	if err != nil {
		return nil, err
	}
	expected := C.int(part.displayTarget.profile)
	var staged C.int
	if pending {
		staged = 1
	}
	buf := w.borrowSceneCall("", 0)
	defer w.releaseSceneCall(buf)
	var ok C.int
	if part.mesh != nil {
		ok = C.x5_unit_mesh_target_validate_profile(part.mesh, unsafe.Pointer(instance), unsafe.Pointer(target), expected, staged, &buf.failure)
	} else {

		ok = C.x5_source_display_instance_validate_profile(w.native, unsafe.Pointer(instance), unsafe.Pointer(target), expected, staged, &buf.failure)
	}
	if ok == 0 {
		return nil, errors.New(C.GoString(&buf.failure.text[0]))
	}
	return target, nil
}

func (w *Window) spatialPartBindTarget(part *spatialPart) (nodeRef, error) {
	if part == nil {
		return nil, errors.New("missing spatial material borrower")
	}
	target, err := w.checkSpatialPartTarget(part, part.displayPending)
	if err != nil || !part.displayPending {
		return nil, err
	}
	return target, nil
}

func (w *Window) validateSpatialPartTarget(part *spatialPart) error {
	_, err := w.checkSpatialPartTarget(part, false)
	return err
}

func (w *Window) checkCompanionTarget(part *spatialPart, target spatialTargetBorrow, clipped bool) error {
	if target.id == 0 || part.displayTarget != target {
		return errors.New("secondary material changed its mesh target")
	}
	scope := w.privateSceneScope
	private := scope != nil && scope.target != nil && scope.target.drawing &&
		scope.target.imageGroup != nil && scope.target.borrow == target
	_, err := w.checkSpatialPartTarget(part, (clipped || private) && part.displayPending)
	return err
}

func (w *Window) commitSpatialPartTarget(part *spatialPart) error {
	if part != nil && part.displayTarget.id != 0 {
		if _, err := part.displayTarget.resolve(w); err != nil {
			return err
		}
		instance, target, err := w.spatialPartTargetNodes(part)
		if err != nil {
			return err
		}
		var failure C.x5_win_error
		if C.x5_private_image_group_commit_v1(w.native, unsafe.Pointer(target), unsafe.Pointer(instance), &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
	}
	if err := w.validateSpatialPartTarget(part); err != nil {
		return err
	}
	part.displayPending = false
	return nil
}

func (t *DialogTree) eachSpatialPart(visit func(*spatialPart) error) error {
	figure := func(f *spatialFigure) error {
		for i := range f.parts {
			if err := visit(&f.parts[i]); err != nil {
				return err
			}
		}
		return nil
	}
	for _, model := range t.models {
		if err := figure(&model.figures); err != nil {
			return err
		}
	}
	for _, portrait := range t.portraits {
		if err := figure(&portrait.meshes); err != nil {
			return err
		}
	}
	for _, p := range t.speakers {
		if err := figure(&p.meshes); err != nil {
			return err
		}
	}
	for _, flag := range t.flags {
		if err := figure(&flag.meshes); err != nil {
			return err
		}
	}
	for _, movie := range t.movies {
		if err := figure(&movie.meshes); err != nil {
			return err
		}
	}
	if t.popup != nil {
		return t.popup.eachSpatialPart(visit)
	}
	return nil
}

func (t *DialogTree) commitSpatialTargets() error {
	if err := t.eachSpatialPart(t.window.validateSpatialPartTarget); err != nil {
		return err
	}
	return t.eachSpatialPart(func(part *spatialPart) error { part.displayPending = false; return nil })
}

func (t *DialogTree) validateSpatialTargets() error {
	return t.eachSpatialPart(func(part *spatialPart) error {
		if part.displayPending {
			return errors.New("uncommitted spatial target reached GUI publication")
		}
		return t.window.validateSpatialPartTarget(part)
	})
}
