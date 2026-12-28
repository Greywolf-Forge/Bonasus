// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (s *CurrentTree) CopyOnlyProperties(receiver int, prototype CurrentAVReference) error {
	state, err := s.mutablePropertyList(receiver)
	if err != nil {
		return err
	}
	if state.mutation != nil || state.copyPending != nil {
		return unsupportedCurrent("CopyOnlyProperties must finish the existing list operation")
	}

	if currentAVShadowMaterialPending(prototype.node) {
		return unsupportedCurrent("CopyOnlyProperties prototype participates in a pending Unit shadow material call")
	}
	if n := prototype.node; n != nil && n.unitProperties != nil && n.unitProperties.copyPending != nil {
		return unsupportedCurrent("CopyOnlyProperties prototype participates in a pending call")
	}
	op := &currentPropertyListCopy{target: state, prototype: prototype}
	state.copyPending = op
	if err := op.finish(); err != nil {
		return &CurrentPropertyCopyCleanupError{cause: err, operation: op}
	}
	return nil
}

type currentPropertyListCopy struct {
	target, source *currentUnitProperties
	prototype      CurrentAVReference
	remaining      []currentUnitPropertyRef
	entry          currentUnitPropertyRef
	entryReady     bool
	entryMutation  *currentPropertyListMutation
	phase          uint8
	done           bool
}

type CurrentPropertyCopyCleanupError struct {
	cause     error
	operation *currentPropertyListCopy
}

func (e *CurrentPropertyCopyCleanupError) Error() string {
	return fmt.Sprintf("CURRENT CopyOnlyProperties cleanup pending: %v", e.cause)
}
func (e *CurrentPropertyCopyCleanupError) Unwrap() error { return e.cause }
func (e *CurrentPropertyCopyCleanupError) FinishCleanup() error {
	if e == nil || e.operation == nil || e.operation.done {
		return nil
	}
	if err := e.operation.finish(); err != nil {
		e.cause = err
		return e
	}
	return nil
}

func (op *currentPropertyListCopy) finish() error {
	if op == nil || op.done {
		return nil
	}
	if op.target != nil && op.target.shadowPending != nil || currentAVShadowMaterialPending(op.prototype.node) {
		return unsupportedCurrent("CopyOnlyProperties must finish the pending Unit shadow material call")
	}
	if op.target == nil || op.target.copyPending != op {
		return unsupportedCurrent("CopyOnlyProperties lost its exact pending target")
	}
	if op.phase == 0 {
		if err := clearCurrentAVPropertyCells(op.target); err != nil {
			return err
		}

		op.target.releaseIndex = 0
		op.phase = 1
	}
	if op.phase == 1 {

		life, err := currentAVLifetimeOf(op.prototype.node)
		if err != nil {
			return err
		}
		if life.terminal {
			return unsupportedCurrent("CopyOnlyProperties prototype is terminal")
		}
		source := op.prototype.node.unitProperties
		if source == nil || !source.physical || source.retired {
			return unsupportedCurrent("CopyOnlyProperties prototype has no physical property list")
		}
		if source.mutation != nil || source.shadowPending != nil || source.copyPending != nil && source.copyPending != op {
			return unsupportedCurrent("CopyOnlyProperties prototype must finish its existing list operation")
		}
		source.copyPending = op
		op.source, op.remaining = source, source.local
		op.phase = 2
	}
	for {
		if op.source == nil || op.source.copyPending != op {
			return unsupportedCurrent("CopyOnlyProperties lost its borrowed source list")
		}
		if op.entryMutation != nil {
			if op.target.mutation != op.entryMutation {
				return unsupportedCurrent("property copy lost the temporary state")
			}
			if err := op.target.finishPropertyMutation(); err != nil {
				return err
			}
			op.entryMutation, op.entryReady = nil, false
			op.entry = currentUnitPropertyRef{}
		}
		if !op.entryReady {
			if len(op.remaining) == 0 {
				op.done = true
				op.target.copyPending = nil
				if op.source != op.target {
					op.source.copyPending = nil
				}
				op.remaining, op.prototype = nil, CurrentAVReference{}
				return nil
			}
			op.entry = op.remaining[0]
			op.remaining = op.remaining[1:]
			op.entryReady = true
		}
		ref := op.entry
		if ref.physicalProperty() == nil && ref.generated == nil && ref.origin == nil && ref.observation == nil && ref.texturingPointer == nil {

			op.entryReady = false
			op.entry = currentUnitPropertyRef{}
			continue
		}
		if err := op.target.beginPropertyMutationForCopy(ref, op); err != nil {
			op.entryMutation = op.target.mutation
			return err
		}
		op.entryReady = false
		op.entry = currentUnitPropertyRef{}
	}
}
