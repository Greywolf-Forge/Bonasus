//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import "errors"

func newUnitParentRuntime(binding *entityBinding) *unitBodyRuntime {
	return &unitBodyRuntime{
		binding:    binding,
		serial:     binding.Serial,
		parent:     &binding.unitFields,
		parentRoot: -1,
	}
}

func (runtime *unitBodyRuntime) checkParentBinding(binding *entityBinding) error {
	if runtime == nil || binding == nil || binding.Kind != UnitEntity ||
		binding.unitRuntime != runtime || runtime.binding != binding ||
		runtime.serial != binding.Serial || runtime.parent != &binding.unitFields {
		return errors.New("Unit Parent lost its constructor-owned runtime")
	}
	if binding.UnitBody != nil && binding.UnitBody.runtime != nil && binding.UnitBody.runtime != runtime {
		return errors.New("Unit Parent BODY aliases a foreign physical runtime")
	}
	return nil
}

func (runtime *unitBodyRuntime) checkBeforeSetup() error {
	if runtime.binding.UnitBody != nil && runtime.binding.UnitBody.runtime != nil {
		return errors.New("Unit Parent pre-Setup state already has a physical BODY alias")
	}
	if runtime.generation != 0 || runtime.incarnation != 0 || runtime.host != nil || runtime.tree != nil || runtime.parentRoot != -1 ||
		!runtime.parentOwner.Borrow().IsNull() || runtime.subs != nil || runtime.pending != nil ||
		runtime.healthModel != nil || runtime.promotion != nil || runtime.enemy != nil ||
		runtime.overlayCall.pending() || runtime.publication != nil || runtime.failed != nil {
		return errors.New("Unit Parent pre-Setup vector contains a reached graphical prefix")
	}
	return nil
}

func (binding *entityBinding) unitSubOwner() (*unitBodyRuntime, error) {
	runtime := binding.unitRuntime
	if err := runtime.checkParentBinding(binding); err != nil {
		return nil, err
	}
	if runtime.retired || runtime.retiring {
		return nil, errors.New("Sub vector belongs to a retired Unit Parent")
	}
	if runtime.generation == 0 {
		if err := runtime.checkBeforeSetup(); err != nil {
			return nil, err
		}
	} else if binding.UnitBody == nil || binding.UnitBody.runtime != runtime {
		return nil, errors.New("Unit Parent lost its Setup BODY alias")
	}
	if runtime.failed != nil {
		return nil, runtime.failed
	}
	return runtime, nil
}

func (binding *entityBinding) retireUnitRuntime() error {
	runtime := binding.unitRuntime
	if err := runtime.checkParentBinding(binding); err != nil {
		return err
	}
	if runtime.retired {
		return nil
	}
	if runtime.generation != 0 {
		if binding.UnitBody == nil || binding.UnitBody.runtime != runtime {
			return errors.New("Unit Parent terminal lost its Setup BODY alias")
		}
		return runtime.retire()
	}
	if err := runtime.checkBeforeSetup(); err != nil {
		return err
	}
	runtime.retiring = true
	runtime.retired = true
	return nil
}
