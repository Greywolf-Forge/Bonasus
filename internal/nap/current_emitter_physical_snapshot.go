// SPDX-License-Identifier: MIT
package nap

import "errors"

func (i *CurrentImport) BindSnapshotEmissionPlayback(occurrence int, b *EmissionPlayback) error {
	if b == nil || !b.physicalSnapshotPending {
		return nil
	}
	if i == nil || i.tree == nil || i.controls == nil || occurrence < 0 || occurrence >= len(i.occurrences) ||
		b.source == nil || len(b.ops) != len(b.source.ops) {
		return errors.New("emission snapshot lacks its copied CURRENT owner")
	}
	object := i.occurrences[occurrence]
	if !i.tree.valid(object) {
		return errors.New("emission snapshot System is absent")
	}
	head := i.tree.nodes[object].controller
	for j, op := range b.source.ops {
		var found *currentTimeController
		seen := make(map[*currentTimeController]bool)
		for c := head; c != nil && !seen[c]; c = c.next {
			seen[c] = true
			if c.record == int(op.record) {
				found = c
				break
			}
		}
		if found == nil || !found.life.snapshot || found.particle == nil {
			return unsupportedCurrent("emission snapshot controller #%d is outside the copied physical head", op.record)
		}
		state := &b.ops[j]
		if state.selectedFloat.scalar != nil {

			mapped := found.particle.selectedFloat
			if mapped.scalar == nil || mapped.file != state.selectedFloat.file || mapped.record != state.selectedFloat.record || found.particle.selectedKnown != state.selectedKnown {
				return errors.New("emission snapshot cached Float lost its physical identity")
			}
			state.selectedFloat.scalar = mapped.scalar
		}
		if state.selectedFloat.current != nil {
			if state.selectedFloat.current != b.inputs && state.selectedFloat.current != i.controls {
				return errors.New("emission snapshot cached Float belongs to another copied bank")
			}
			state.selectedFloat.current = i.controls
		}
		state.physical = found
		found.particle, found.state = state, &state.clock
		if found.life.kind == "NiPSysEmitterCtlr" || isCurrentPhysicalEmitterFloatController(found.life.kind) {
			if err := i.controls.aliasPhysicalParticleInputs(found, true); err != nil {
				return err
			}
		}
	}
	b.inputs, b.inputIssue = i.controls, nil
	b.snapshotImport, b.snapshotOccurrence = i, occurrence
	b.physicalSnapshotPending = false
	return nil
}
