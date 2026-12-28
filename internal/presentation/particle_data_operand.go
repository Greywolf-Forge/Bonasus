// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"fmt"
)

type particleDataSnapshotHeader struct {
	known                bool
	kind                 string
	maximum, consistency uint16
}

type particleDataOperand struct {
	physical nap.CurrentParticleDataReference
	values   *ParticleData
	owner    *ParticleInstance
	plot     nap.CurrentPlotParticleSystem
}

func (r particleDataOperand) borrow() (*ParticleData, error) {
	if r.values == nil {
		return borrowCurrentParticleData(r.physical)
	}
	if r.owner == nil || r.owner.currentImport == nil || r.owner.currentImport.Runtime() != r.owner {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Data lacks its copied runtime"}
	}
	occurrence, _, err := r.plot.Borrow(r.owner.currentImport)
	if err != nil {
		return nil, err
	}
	index, ok := r.owner.byOccurrence[occurrence]
	if !ok || index < 0 || index >= len(r.owner.systems) || index >= len(r.owner.systemStates) ||
		&r.owner.systems[index] != r.values || !r.owner.systemStates[index].data.Borrow().IsNull() ||
		!r.values.current.IsNull() || r.values.physicalPayload != nil || r.values.retired ||
		r.values.mesh != nil || !r.values.snapshot.known || r.values.snapshot.kind != "NiPSysData" {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Data lacks its exact copied plain PSys values/header"}
	}
	return r.values, nil
}

func (r particleDataOperand) kind() string {
	if r.values != nil {
		return r.values.snapshot.kind
	}
	return r.physical.Type()
}
func (r particleDataOperand) maximum() (uint16, error) {
	if r.values == nil {
		return r.physical.Maximum()
	}
	data, err := r.borrow()
	if err != nil {
		return 0, err
	}
	return data.snapshot.maximum, nil
}
func (r particleDataOperand) maskConsistency(keep, set uint16) error {
	if r.values == nil {
		return r.physical.MaskConsistency(keep, set)
	}
	data, err := r.borrow()
	if err != nil {
		return err
	}
	data.snapshot.consistency = (data.snapshot.consistency & keep) | set
	return nil
}
func (r particleDataOperand) ageDeath(e *ParticleInstance, record int32) (particleAgeDeathCurrent, error) {
	if r.values == nil {
		return e.currentAgeDeath(record)
	}
	if _, err := r.borrow(); err != nil {
		return particleAgeDeathCurrent{}, err
	}
	input, ok := e.modifierLinks.inputs[record]
	if e != r.owner || !ok || input.kind != "NiPSysAgeDeathModifier" {
		return particleAgeDeathCurrent{}, &nap.UnsupportedCurrent{Operation: "Plot AgeDeath lacks its copied current suffix"}
	}
	return input.ageDeath, nil
}

func (r particleDataOperand) growFade(e *ParticleInstance, record int32) (particleGrowFadeCurrent, error) {
	if r.values == nil {
		return e.currentGrowFade(record)
	}
	if _, err := r.borrow(); err != nil {
		return particleGrowFadeCurrent{}, err
	}
	if e != r.owner || !e.snapshotValues || !e.modifierLinks.started ||
		e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil {
		return particleGrowFadeCurrent{}, &nap.UnsupportedCurrent{Operation: "Plot GrowFade lacks its exact copied current bank"}
	}
	input, ok := e.modifierLinks.inputs[record]
	if !ok || input.kind != "NiPSysGrowFadeModifier" {
		return particleGrowFadeCurrent{}, &nap.UnsupportedCurrent{Operation: "Plot GrowFade lacks its copied current suffix"}
	}
	return input.growFade, nil
}

func (e *ParticleInstance) cloneParticleDataValues(index int) (ParticleData, error) {
	source := &e.systems[index]
	header := source.snapshot
	if !source.current.IsNull() {
		if index >= len(e.systemStates) {
			return ParticleData{}, &nap.UnsupportedCurrent{Operation: "particle snapshot has no System state for its Data allocation"}
		}
		state := &e.systemStates[index]
		slot := state.data.Borrow()

		if slot.IsNull() && state.mapRetired && source.retired &&
			source.physicalPayload != nil && source.physicalPayload.data == source &&
			e.currentImport != nil && e.currentImport.Runtime() == e &&
			e.currentImport.ParticleSystemRetired(e.source.Systems[index].Occurrence, &state.data) {
			return ParticleData{retired: true, retirePhase: source.retirePhase}, nil
		}
		if slot != source.current {
			return ParticleData{}, &nap.UnsupportedCurrent{Operation: "particle snapshot B4 is outside its copied Data allocation"}
		}
		actual, err := borrowCurrentParticleData(source.current)
		if err != nil {
			return ParticleData{}, err
		}
		if actual != source {
			return ParticleData{}, &nap.UnsupportedCurrent{Operation: "particle snapshot arrays differ from its live B4 payload"}
		}
		header.maximum, err = source.current.Maximum()
		if err != nil {
			return ParticleData{}, err
		}
		header.consistency, err = source.current.ConsistencyWord()
		if err != nil {
			return ParticleData{}, err
		}
		header.kind, header.known = source.current.Type(), true
	} else if index < len(e.systemStates) && !e.systemStates[index].data.Borrow().IsNull() {
		return ParticleData{}, &nap.UnsupportedCurrent{Operation: "particle snapshot cannot pair a physical B4 with detached arrays"}
	}
	out := source.Clone()
	out.snapshot = header
	out.retired = source.retired
	return out, nil
}

func copiedParticleBirthUnavailable(record int32) error {
	return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Plot emitter%d requires its qualified value Target/Data/Max birth caller", record)}
}
