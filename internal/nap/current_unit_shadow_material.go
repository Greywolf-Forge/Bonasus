// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentUnitShadowMaterial struct {
	tree     *CurrentTree
	selected currentUnitPropertyRef
	vector   []*plotCurrentAV
	lists    []*currentUnitProperties
	cursor   int
	state    *currentUnitProperties
	old      currentUnitPropertyRef
	mutation *currentPropertyListMutation
	phase    uint8
	done     bool
}

type CurrentUnitShadowMaterialCleanupError struct {
	cause     error
	latest    error
	operation *currentUnitShadowMaterial
}

func (e *CurrentUnitShadowMaterialCleanupError) Error() string {
	if e == nil {
		return "CURRENT Unit shadow material cleanup pending"
	}
	return fmt.Sprintf("CURRENT Unit shadow material cleanup pending: %v", e.Unwrap())
}
func (e *CurrentUnitShadowMaterialCleanupError) Unwrap() error {
	if e == nil {
		return nil
	}
	if e.latest == nil {
		return e.cause
	}

	return errors.Join(e.latest, e.cause)
}
func (e *CurrentUnitShadowMaterialCleanupError) CleanupComplete() bool {
	return e != nil && e.operation != nil && e.operation.done
}
func (e *CurrentUnitShadowMaterialCleanupError) FinishCleanup() error {
	if e == nil || e.operation == nil || e.operation.done {
		return nil
	}
	if err := e.operation.finish(); err != nil {
		return &CurrentUnitShadowMaterialCleanupError{cause: e.cause, latest: err, operation: e.operation}
	}
	return nil
}

func currentAVShadowMaterialPending(node *plotCurrentAV) bool {
	if node == nil {
		return false
	}
	tree := currentAVNamespace(node)
	return tree != nil && tree.shadowMaterialPending != nil
}

func (s *CurrentTree) sharePhysicalUnitShadowMaterial(shadow int, selected currentUnitPropertyRef, source *currentUnitProperties) (bool, error) {
	op := &currentUnitShadowMaterial{tree: s, selected: selected}

	if err := s.walkUnitAV(shadow, func(_ int, node *plotCurrentAV) error {
		op.vector = append(op.vector, node)
		return nil
	}); err != nil {
		return true, err
	}

	seen := make(map[*currentUnitProperties]bool)
	remember := func(state *currentUnitProperties) error {
		if state == nil || seen[state] {
			return nil
		}
		if state.mutation != nil || state.copyPending != nil || state.shadowPending != nil {
			return unsupportedCurrent("Unit shadow material sharing must finish the existing list call")
		}
		seen[state] = true
		op.lists = append(op.lists, state)
		return nil
	}
	if err := remember(source); err != nil {
		return true, err
	}
	for _, node := range op.vector {
		if err := remember(node.unitProperties); err != nil {
			return true, err
		}
	}
	for _, state := range op.lists {
		state.shadowPending = op
	}
	s.shadowMaterialPending = op
	if err := op.finish(); err != nil {
		return true, &CurrentUnitShadowMaterialCleanupError{cause: err, operation: op}
	}
	return true, nil
}

func (op *currentUnitShadowMaterial) next() {
	op.cursor++
	op.state, op.mutation = nil, nil
	op.old = currentUnitPropertyRef{}
	op.phase = 0
}

func (op *currentUnitShadowMaterial) finish() error {
	if op == nil || op.done {
		return nil
	}
	if op.tree == nil || op.tree.shadowMaterialPending != op {
		return unsupportedCurrent("Unit shadow material sharing lost its exact outer call")
	}
	for _, state := range op.lists {
		if state.shadowPending != op {
			return unsupportedCurrent("Unit shadow material sharing lost its borrowed list exclusion")
		}
	}
	for op.cursor < len(op.vector) {
		if op.mutation != nil {
			if !op.mutation.done {
				if op.state == nil || op.state.mutation != op.mutation {
					return unsupportedCurrent("Unit shadow material sharing lost its exact list temporary")
				}
				if err := op.state.finishPropertyMutation(); err != nil {
					return &CurrentPropertyListCleanupError{cause: err, state: op.state, operation: op.mutation}
				}
			} else if op.state == nil || op.state.mutation != nil {
				return unsupportedCurrent("Unit shadow material sharing overlapped a completed list temporary")
			}
			op.mutation = nil
			if op.phase == 1 {
				op.phase = 2
			} else if op.phase == 2 {
				op.next()
				continue
			} else {
				return unsupportedCurrent("Unit shadow material sharing has an invalid inner phase")
			}
		}
		if op.phase == 0 {
			node := op.vector[op.cursor]
			life, err := currentAVLifetimeOf(node)
			if err != nil {
				return err
			}
			if life.terminal {
				return unsupportedCurrent("Unit shadow material sharing reached a terminal AV")
			}
			state, err := node.unitLocalProperties()
			if err != nil {
				return err
			}
			if !state.physical || state.retired || state.shadowPending != op {
				return unsupportedCurrent("Unit shadow material sharing requires its borrowed physical list")
			}
			index, ref, err := state.first("NiMaterialProperty")
			if err != nil {
				return err
			}
			if index < 0 {
				op.next()
				continue
			}
			op.state, op.old, op.phase = state, ref, 1
		}
		if op.phase == 1 {
			if err := op.state.beginPropertyMutationForShadow(op.old, false, op); err != nil {
				op.mutation = op.state.mutation
				return err
			}
			op.phase = 2
		}
		if op.phase == 2 {
			if err := op.state.beginPropertyMutationForShadow(op.selected, true, op); err != nil {
				op.mutation = op.state.mutation
				return err
			}
			op.next()
		}
	}

	for _, state := range op.lists {
		state.shadowPending = nil
	}
	op.tree.shadowMaterialPending = nil
	op.selected, op.old = currentUnitPropertyRef{}, currentUnitPropertyRef{}
	op.vector, op.lists, op.state, op.mutation = nil, nil, nil, nil
	op.done = true
	return nil
}
