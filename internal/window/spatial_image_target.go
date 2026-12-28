//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "scene.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

type spatialImageTarget struct {
	owner   *Window
	node    nodeRef
	nodeID  uint64
	group   uint64
	borrow  spatialTargetBorrow
	ready   bool
	draws   map[*currentUnitFigure]*currentUnitTargetDraw
	failure error
}

func (target *spatialImageTarget) empty() bool {
	return target != nil && target.owner == nil && target.node == nil && target.nodeID == 0 &&
		target.group == 0 && target.borrow == (spatialTargetBorrow{}) &&
		!target.ready && len(target.draws) == 0 && target.failure == nil
}

func (w *Window) createSpatialImageTarget(target *spatialImageTarget, group uint64, profile sourceDisplayTargetProfile) error {
	if err := w.check(); err != nil {
		return err
	}
	if !target.empty() || group == 0 {
		return errors.New("image target requires an empty node owner and actual group")
	}
	target.owner, target.group = w, group
	s := scene{w: w}
	target.node = s.make("Node3D")
	if s.err != nil || target.node == nil {
		return errors.Join(s.err, errors.New("image target node constructor returned no complete node"))
	}
	id := s.integer(target.node, "get_instance_id")
	if id > 0 {
		target.nodeID = uint64(id)
	}
	if s.err != nil || target.nodeID == 0 {
		return errors.Join(s.err, errors.New("image target node has no actual ObjectDB identity"))
	}
	var parent unsafe.Pointer
	var failure C.x5_win_error
	var accepted C.int
	unwind := w.withNativeCall(func() {
		accepted = C.x5_scene_parent(w.native, &parent, &failure)
	})
	if err := privateSceneNativeResult(accepted, &failure, unwind); err != nil {
		return err
	}
	s.set(nodeRef(parent), "add_child", target.node)
	if s.err != nil {
		return s.err
	}
	if err := w.privateImageGroupTarget(group, target.node); err != nil {
		return err
	}
	var err error
	target.borrow, err = w.borrowSpatialTarget(target.node)
	if err != nil {
		return err
	}
	if target.borrow.id != target.nodeID || target.borrow.profile != profile {
		return errors.New("image target borrow changed its actual node/profile")
	}
	if err := w.validatePrivateImageGroupTarget(group, target.node); err != nil {
		return err
	}
	target.ready = true
	return nil
}

func (target *spatialImageTarget) resolve(w *Window, group uint64) (spatialTargetBorrow, error) {
	if err := w.check(); err != nil {
		return spatialTargetBorrow{}, err
	}
	if target != nil && target.failure != nil {
		return spatialTargetBorrow{}, errors.Join(errors.New("image target retained a failed subordinate retirement"), target.failure)
	}
	if target == nil || target.owner != w || !target.ready || target.node == nil ||
		target.nodeID == 0 || target.borrow.id != target.nodeID || target.group != group || group == 0 || target.failure != nil {
		return spatialTargetBorrow{}, errors.New("image target lost its actual node/group owner")
	}
	node, err := target.borrow.resolve(w)
	if err != nil {
		return spatialTargetBorrow{}, err
	}
	if node != target.node {
		return spatialTargetBorrow{}, errors.New("image target borrow resolved another node")
	}
	if err := w.validatePrivateImageGroupTarget(group, node); err != nil {
		return spatialTargetBorrow{}, err
	}
	return target.borrow, nil
}

func (w *Window) releaseSpatialImageTarget(target *spatialImageTarget) error {
	if err := w.check(); err != nil {
		return err
	}
	if target == nil {
		return nil
	}
	if target.empty() {
		return nil
	}
	if target.owner != w {
		return errors.New("image target retirement reached another Window")
	}
	target.ready = false
	if err := target.releaseDraws(w); err != nil {
		return err
	}
	if target.node != nil && target.nodeID != 0 {
		s := scene{w: w}
		node := s.objectByID(target.nodeID)
		if s.err != nil {
			return s.err
		}
		if node == nil {

			target.node, target.nodeID = nil, 0
			target.borrow = spatialTargetBorrow{}
		} else if node != target.node {
			return errors.New("image target retirement resolved another node")
		}
	}
	if target.node != nil {
		s := scene{w: w}
		children := s.integer(target.node, "get_child_count")
		if s.err != nil {
			return s.err
		}
		if children != 0 {
			return errors.New("image target still owns subordinate spatial parts")
		}
		destroyed := false
		err := w.withNativeCall(func() {
			C.x5_scene_destroy(w.native, unsafe.Pointer(target.node))
			destroyed = true
		})
		if destroyed {
			target.node, target.nodeID = nil, 0
			target.borrow = spatialTargetBorrow{}
		}
		if err != nil {
			return err
		}
	}
	*target = spatialImageTarget{}
	return nil
}
