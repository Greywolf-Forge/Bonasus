//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func (runtime *unitBodyRuntime) initializeParentRoot() error {
	if runtime == nil || runtime.tree == nil || runtime.parentRoot >= 0 || !runtime.parentOwner.Borrow().IsNull() {
		return errors.New("Unit Parent root constructor lacks its empty physical slot")
	}
	runtime.parentRoot = runtime.tree.NewNode("")
	root, err := runtime.tree.AVReference(runtime.parentRoot)
	if err != nil {
		return err
	}
	return runtime.parentOwner.Set(root)
}

func (runtime *unitBodyRuntime) retireParent() error {
	if runtime.healthModel != nil {
		if err := runtime.healthModel.Close(); err != nil {
			return err
		}
		runtime.healthModel = nil
	}
	h, binding := runtime.host, runtime.binding
	if h == nil || binding == nil || binding.UnitBody == nil || binding.UnitBody.runtime != runtime ||
		runtime.parent != &binding.unitFields || runtime.serial != binding.Serial ||
		runtime.generation != binding.UnitBody.Generation {
		return errors.New("Unit Parent terminal lost its physical BODY allocation")
	}

	if err := h.retireUnitSelection(gamecore.Provider{}, binding, true); err != nil {
		return err
	}
	if runtime.parentRoot >= 0 {
		if runtime.tree == nil || runtime.parentOwner.Borrow().IsNull() {
			return errors.New("Unit Parent projection has no actual +0C owner")
		}
	} else if !runtime.parentOwner.Borrow().IsNull() {
		return errors.New("Unit Parent +0C owner lost its physical root locator")
	}

	if err := runtime.parentOwner.Clear(); err != nil {
		return err
	}
	runtime.parentRoot = -1
	if !h.done {
		if err := h.clearHoveredEntityIf(interfaceEntityIdentity{entity: binding}); err != nil {
			return err
		}
	}
	return nil
}
