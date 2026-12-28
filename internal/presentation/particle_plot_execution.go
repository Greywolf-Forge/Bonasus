// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"fmt"
)

type particleSystemReceiver struct {
	instance *ParticleInstance
	target   nap.CurrentAVReference
	plot     *nap.CurrentPlotParticleSystem
}

func (r particleSystemReceiver) state() (*particleSystemState, int32, error) {
	e := r.instance
	if r.plot == nil {
		return e.currentSystemUpdateState(r.target)
	}
	if e == nil || !e.snapshotValues || e.currentImport == nil || e.currentImport.Runtime() != e ||
		e.source == nil || e.source.Walk == nil {
		return nil, -1, &nap.UnsupportedCurrent{Operation: "Plot System lacks its copied presentation runtime"}
	}
	occurrence, record, err := r.plot.Borrow(e.currentImport)
	if err != nil {
		return nil, -1, err
	}
	index, ok := e.byOccurrence[occurrence]
	if !ok || index < 0 || index >= len(e.systemStates) || index >= len(e.systems) ||
		index >= len(e.source.Systems) || int32(e.source.Systems[index].System) != record ||
		record < 0 || int(record) >= len(e.source.Walk.Records) {
		return nil, -1, &nap.UnsupportedCurrent{Operation: "Plot System lost its copied runtime occurrence"}
	}
	state := &e.systemStates[index]
	if state.mapRetired || state.modifierRetireIndex != 0 || !state.data.Borrow().IsNull() {
		return nil, -1, &nap.UnsupportedCurrent{Operation: "Plot System requires its detached current state"}
	}
	return state, record, nil
}

func (r particleSystemReceiver) captureData(state *particleSystemState) (particleDataOperand, error) {
	if r.plot == nil {
		return particleDataOperand{physical: state.data.Borrow()}, nil
	}
	e := r.instance
	occurrence, _, err := r.plot.Borrow(e.currentImport)
	if err != nil {
		return particleDataOperand{}, err
	}
	index, ok := e.byOccurrence[occurrence]
	if !ok || index < 0 || index >= len(e.systems) || index >= len(e.systemStates) ||
		&e.systemStates[index] != state {
		return particleDataOperand{}, &nap.UnsupportedCurrent{Operation: "Plot B4 changed its copied runtime mapping"}
	}
	return particleDataOperand{values: &e.systems[index], owner: e, plot: *r.plot}, nil
}

func (r particleSystemReceiver) modifier(record int32, where string) (nap.CurrentParticleModifierReference, string, error) {
	e := r.instance
	if r.plot != nil {
		if _, _, err := r.plot.Borrow(e.currentImport); err != nil {
			return nap.CurrentParticleModifierReference{}, "", err
		}
		input, ok := e.modifierLinks.inputs[record]
		if !e.snapshotValues || !e.modifierLinks.started || e.modifierLinks.physical != nil ||
			e.modifierLinks.payloads != nil || !ok {
			return nap.CurrentParticleModifierReference{}, "", &nap.UnsupportedCurrent{Operation: fmt.Sprintf("%s lacks copied Modifier%d", where, record)}
		}
		return nap.CurrentParticleModifierReference{}, input.kind, nil
	}
	physical, exists := e.modifierLinks.physical[record]
	if !exists || physical.IsNull() {
		return physical, "", fmt.Errorf("%s reaches missing physical Modifier%d", where, record)
	}
	payload := e.modifierLinks.payloads[record]
	if payload == nil || payload.instance != e || payload.record != record || payload.nameFreed {
		return physical, "", fmt.Errorf("%s lacks live payload Modifier%d", where, record)
	}
	count, err := physical.ReferenceCount()
	if err != nil {
		return physical, "", err
	}
	if count == 0 {
		return physical, "", fmt.Errorf("%s reaches terminal Modifier%d", where, record)
	}
	return physical, physical.Type(), nil
}

func (r particleSystemReceiver) updateModifier(record int32, physical nap.CurrentParticleModifierReference, kind string, data particleDataOperand, at float32) error {
	if r.plot == nil {
		return r.instance.updateCurrentParticleModifier(record, physical, data.physical, at)
	}
	switch kind {
	case "NiPSysSpawnModifier", "NiPSysBoxEmitter", "NiPSysMeshEmitter", "NiPSysSphereEmitter", "NiPSysCylinderEmitter":
		return nil
	case "NiPSysAgeDeathModifier":
		return r.instance.updateParticleAgeDeath(record, data, at)
	case "NiPSysPositionModifier":
		return updateParticlePosition(data, at)
	case "NiPSysRotationModifier":
		return updateParticleRotationOperand(data, at, r.instance.process)
	case "NiPSysGrowFadeModifier":
		return r.instance.updateParticleGrowFade(record, data, at)
	case "NiPSysColorModifier":
		return r.instance.updateParticleColor(record, data, at)
	case "NiPSysDragModifier":
		return r.instance.updateParticleDrag(record, data, at)
	case "NiPSysGravityModifier":
		return r.instance.updateParticleGravity(record, data, at)
	case "NiPSysColliderManager":
		return r.instance.updateParticleColliderManager(record, data, at)
	case "NiPSysBoundUpdateModifier":
		return r.instance.updateParticleBound(record, data, at)
	default:
		return nap.CurrentParticleModifierUpdateUnavailable(record, kind)
	}
}
func (r particleSystemReceiver) resetControllers() error {
	if r.plot != nil {
		return r.plot.ResetControllers()
	}
	return r.target.ResetParticleSystemControllers()
}

func (e *ParticleInstance) RequestPlotParticleSystemReset(target nap.CurrentPlotParticleSystem) error {
	receiver := particleSystemReceiver{instance: e, plot: &target}
	state, _, err := receiver.state()
	if err != nil {
		return err
	}
	state.resetRequested = 1
	return nil
}
func (e *ParticleInstance) UpdatePlotParticleSystem(target nap.CurrentPlotParticleSystem, at float32) error {
	return e.updateParticleSystem(particleSystemReceiver{instance: e, plot: &target}, at)
}

func (s *particleEmitter) plotBirth(d *nap.EmissionDemand) (bool, error) {
	if s == nil || s.parent == nil || s.parent.currentImport == nil || d == nil {
		return false, &nap.UnsupportedCurrent{Operation: "Plot birth lacks its exact copied runtime"}
	}
	plot, err := s.parent.currentImport.PlotParticleSystem(s.occurrence)
	if err != nil {
		return false, err
	}
	return s.birthBound(d, &plot)
}
func (s *particleEmitter) plotStandaloneUpdate(float32, bool) error {
	return &nap.UnsupportedCurrent{Operation: "Plot System Update requires its exact copied controller dispatch"}
}

var _ nap.CurrentPlotParticleSystemRuntime = (*ParticleInstance)(nil)
