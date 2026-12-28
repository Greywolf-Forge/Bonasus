// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type particleMeshUpdateFrame struct {
	owner                                    *ParticleInstance
	record                                   int32
	capturedData                             nap.CurrentParticleDataReference
	slot, index                              uint16
	phase                                    string
	pool                                     *particleMeshPool
	clone                                    *nap.CurrentImport
	selected                                 nap.CurrentAVReference
	selectedHeld, selectedReleaseEntered     bool
	adopted                                  bool
	oldOutput                                nap.CurrentAVReference
	oldOutputHeld, oldOutputReleaseEntered   bool
	properties                               nap.CurrentPropertyStateReference
	propertiesHeld, propertiesReleaseEntered bool
	effects                                  nap.CurrentEffectStateReference
	effectsHeld, effectsReleaseEntered       bool
}

type particleMeshUpdatePrefixError struct {
	cause error
	frame *particleMeshUpdateFrame
}

func (e *particleMeshUpdatePrefixError) Error() string { return e.cause.Error() }
func (e *particleMeshUpdatePrefixError) Unwrap() error { return e.cause }

func (e *ParticleInstance) requireCurrentMeshUpdateHeader(record int32, phase string) error {
	if e == nil {
		return fmt.Errorf("NiPSysMeshUpdateModifier %s lacks its current owner", phase)
	}
	ref := e.modifierLinks.physical[record]
	payload := e.modifierLinks.payloads[record]
	if ref.IsNull() || ref.Type() != "NiPSysMeshUpdateModifier" || payload == nil ||
		payload.instance != e || payload.record != record || payload.nameFreed {
		return fmt.Errorf("NiPSysMeshUpdateModifier %s lacks its live physical this", phase)
	}
	count, err := ref.ReferenceCount()
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("NiPSysMeshUpdateModifier %s reaches a terminal this", phase)
	}
	return nil
}

func (e *ParticleInstance) currentMeshUpdateTargetAV(record int32, phase string) (nap.CurrentAVReference, error) {
	if err := e.requireCurrentMeshUpdateHeader(record, phase); err != nil {
		return nap.CurrentAVReference{}, err
	}
	target, err := e.currentModifierTarget(record)
	if err != nil {
		return nap.CurrentAVReference{}, err
	}
	if !target.present || e.currentImport == nil {
		return nap.CurrentAVReference{}, fmt.Errorf("NiPSysMeshUpdateModifier %s has NULL/unbound current Target", phase)
	}
	return e.currentImport.AVReference(target.occurrence)
}

func (e *ParticleInstance) initializeCurrentMeshUpdate(record int32, capturedData nap.CurrentParticleDataReference, slot uint16, activeProcess *ParticleProcess) (returned error) {
	frame := &particleMeshUpdateFrame{owner: e, record: record, capturedData: capturedData, slot: slot, phase: "mesh setup get data"}
	defer func() {
		if returned != nil {
			returned = &particleMeshUpdatePrefixError{cause: returned, frame: frame}
		}
	}()
	data, err := borrowCurrentParticleData(capturedData)
	if err != nil {
		return fmt.Errorf("mesh setup: descriptions: %w", err)
	}
	frame.phase = "mesh setup get slot"
	if int(slot) >= len(data.Descriptions) {
		return errors.New("mesh setup: missing generation description")
	}
	generation := data.Descriptions[slot].Generation
	frame.phase = "mesh setup check header"
	if err := e.requireCurrentMeshUpdateHeader(record, frame.phase); err != nil {
		return err
	}
	update := e.meshUpdates[record]
	if update == nil {
		return errors.New("mesh setup: template array is missing")
	}
	size := update.nodes.size
	frame.index = generation
	if generation >= size {
		frame.index = size - 1
	}
	frame.phase = "mesh setup get pools"
	if data.mesh == nil {
		return errors.New("mesh setup: mesh pools are missing")
	}
	if frame.index < data.mesh.pools.size {
		frame.phase = "mesh setup check pool index"
		if int(frame.index) >= len(data.mesh.pools.slots) {
			return errors.New("mesh setup: pool slot is missing")
		}
		frame.pool = data.mesh.pools.slots[frame.index]
		if frame.pool != nil {
			frame.phase = "mesh setup pop node"
			frame.selected, err = frame.pool.popCurrentMeshPool()
			if err != nil {
				return err
			}
			frame.selectedHeld = !frame.selected.IsNull()
		}
	}
	if frame.selected.IsNull() {
		frame.phase = "mesh setup refresh header"
		if err := e.requireCurrentMeshUpdateHeader(record, frame.phase); err != nil {
			return err
		}
		update = e.meshUpdates[record]
		if update == nil {
			return errors.New("mesh setup: template storage was lost")
		}
		frame.phase = "mesh setup get template"
		if int(frame.index) >= len(update.nodes.slots) {
			return fmt.Errorf("mesh setup: template index %d is unavailable", frame.index)
		}
		template := update.nodes.slots[frame.index]
		frame.phase = "mesh setup clone"
		frame.clone, frame.selected, err = NativeCloneSelectedParticleMesh(template, activeProcess)
		if err != nil {
			return err
		}

		if !frame.selected.IsNull() {
			frame.phase = "mesh setup retain"
			if err := frame.selected.Retain(); err != nil {
				return err
			}
			frame.selectedHeld = true
		}
	}
	frame.phase = "mesh setup resolve"
	selectedTree, selectedID, err := frame.selected.Resolve()
	if err != nil {
		return err
	}
	if err := selectedTree.Hide(selectedID, true); err != nil {
		return err
	}
	frame.phase = "mesh setup start controllers"
	if err := frame.selected.StartControllers(0); err != nil {
		return err
	}

	frame.phase = "mesh setup reload data"
	data, err = borrowCurrentParticleData(capturedData)
	if err != nil {
		return fmt.Errorf("mesh setup: captured data: %w", err)
	}
	if data.mesh == nil {
		return errors.New("mesh setup: mesh node was lost")
	}
	node := data.mesh.node.Borrow()
	nodeTree, _, err := node.Resolve()
	if err != nil {
		return fmt.Errorf("mesh setup: node: %w", err)
	}
	if frame.clone != nil {

		frame.phase = "mesh setup: prepare child attachment"
		if _, err := nodeTree.AdoptCurrent(frame.clone); err != nil {
			return err
		}
		frame.adopted = true
	}
	frame.phase = "mesh setup install child"
	frame.oldOutput, err = node.SetChildAt(slot, frame.selected)
	if err != nil {
		return err
	}
	frame.oldOutputHeld = !frame.oldOutput.IsNull()
	if frame.oldOutputHeld {
		frame.phase = "mesh setup release previous"
		frame.oldOutputReleaseEntered = true
		if err := frame.oldOutput.Release(); err != nil {
			return err
		}
		frame.oldOutputHeld = false
	}
	frame.phase = "mesh setup get property target"
	target, err := e.currentMeshUpdateTargetAV(record, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "mesh setup get properties"
	frame.properties, err = target.PhysicalGeometryPropertyState()
	if err != nil {
		return err
	}
	if !frame.properties.IsNull() {
		frame.phase = "mesh setup retain properties"
		if err := frame.properties.Retain(); err != nil {
			return err
		}
		frame.propertiesHeld = true
	}
	frame.phase = "mesh setup apply properties"
	if err := frame.selected.UpdatePropertiesFromState(frame.properties); err != nil {
		return err
	}
	if frame.propertiesHeld {
		frame.phase = "mesh setup release properties"
		frame.propertiesReleaseEntered = true
		if err := frame.properties.Release(); err != nil {
			return err
		}
		frame.propertiesHeld = false
	}

	frame.phase = "mesh setup get effect target"
	target, err = e.currentMeshUpdateTargetAV(record, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "mesh setup get effects"
	frame.effects, err = target.PhysicalGeometryEffectState()
	if err != nil {
		return err
	}
	if !frame.effects.IsNull() {
		frame.phase = "mesh setup retain effects"
		if err := frame.effects.Retain(); err != nil {
			return err
		}
		frame.effectsHeld = true
	}
	frame.phase = "mesh setup apply effects"
	if err := frame.selected.UpdateEffectsFromState(frame.effects); err != nil {
		return err
	}
	if frame.effectsHeld {
		frame.phase = "mesh setup release effects"
		frame.effectsReleaseEntered = true
		if err := frame.effects.Release(); err != nil {
			return err
		}
		frame.effectsHeld = false
	}
	frame.phase = "mesh setup release node"
	frame.selectedReleaseEntered = true
	if err := frame.selected.Release(); err != nil {
		return err
	}
	frame.selectedHeld = false
	return nil
}
