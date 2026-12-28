//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"errors"
)

func (runtime *unitBodyRuntime) checkParentCall(call unitSubCall) error {
	if runtime == nil || runtime.retired || runtime.retiring {
		return errors.New("Parent callback reached a retired physical UnitBody")
	}
	q := call.queries
	if !q.parent || q.binding == nil || q.binding != runtime.binding || q.body == nil || q.body.runtime != runtime ||
		runtime.parent != &q.binding.unitFields || runtime.host != q.host {
		return errors.New("Parent callback belongs to another physical entity")
	}
	return q.check()
}

func (runtime *unitBodyRuntime) poseParent(call unitSubCall) error {
	if err := runtime.checkParentCall(call); err != nil {
		return err
	}
	return updateUnitParentPose(runtime.tree, runtime.parentRoot, runtime.parent, func(root int, op nap.CurrentUpdate) error {

		if runtime.healthModel == nil {
			return &nap.UnsupportedCurrent{Operation: "Parent World reached before physical health construction"}
		}
		parent, err := runtime.tree.Parent(runtime.healthModel.Root())
		if err != nil {
			return err
		}
		if parent != root {
			return errors.New("Parent World lost its actual health child")
		}
		return runtime.tree.Update(root, op)
	}, runtime.poseParentOverlay)
}

func (runtime *unitBodyRuntime) drawParent(call unitSubCall) error {
	if err := runtime.checkParentCall(call); err != nil {
		return err
	}
	return drawUnitParentModel(currentUnitParentDraw{runtime: runtime, call: call})
}
