// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) plotBirthTarget(target particleMeshRef) (particleSystemReceiver, error) {
	if e == nil || e.currentImport == nil || !target.present {
		return particleSystemReceiver{}, &nap.UnsupportedCurrent{Operation: "Plot birth reaches a NULL or unavailable current Target"}
	}
	plot, err := e.currentImport.PlotParticleSystem(target.occurrence)
	if err != nil {
		return particleSystemReceiver{}, err
	}
	return particleSystemReceiver{instance: e, plot: &plot}, nil
}

func (f *particleBoundBirthFrame) maximum() (uint16, error) {
	if f.plot == nil {
		return f.data.Maximum()
	}
	return f.operand.maximum()
}

func (r particleSystemReceiver) volumeForBirth(record int32) (*particleVolumeCurrent, error) {
	e := r.instance
	if r.plot == nil {
		return e.currentVolumeObject(record)
	}
	_, kind, err := r.modifier(record, "Plot Volume v50")
	if err != nil {
		return nil, err
	}
	volume := e.modifierLinks.inputs[record].volume
	if !particleVolumeKind(kind) || volume == nil || !volume.observed || !volume.object.IsNull() {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Volume lacks its copied current suffix"}
	}
	if volume.suffixIssue != nil {
		return nil, volume.suffixIssue
	}
	return volume, nil
}

func (r particleSystemReceiver) volumeHasObject(volume *particleVolumeCurrent) bool {
	if r.plot == nil {
		return !volume.object.IsNull()
	}
	return volume.observedObject.present
}

func (r particleSystemReceiver) volumeObjectWorld(volume *particleVolumeCurrent) (lsystem.DefinitionTransform, error) {
	if r.plot == nil {
		tree, object, err := volume.object.Resolve()
		if err != nil {
			return lsystem.DefinitionTransform{}, err
		}
		return tree.World(object)
	}
	e := r.instance
	if _, _, err := r.plot.Borrow(e.currentImport); err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	if volume.objectIssue != nil {
		return lsystem.DefinitionTransform{}, volume.objectIssue
	}
	return e.currentImport.World(volume.observedObject.occurrence)
}

func (r particleSystemReceiver) volumeTargetWorld(volume *particleVolumeCurrent, target particleMeshRef) (lsystem.DefinitionTransform, error) {
	if r.plot == nil {
		return r.instance.World(target.occurrence)
	}
	e := r.instance
	if _, _, err := r.plot.Borrow(e.currentImport); err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	if volume.targetIssue != nil {
		return lsystem.DefinitionTransform{}, volume.targetIssue
	}
	return e.currentImport.World(target.occurrence)
}

func (e *ParticleInstance) initializePlotParticle(target particleMeshRef, slot uint16, process particleInitialization) error {
	receiver, err := e.plotBirthTarget(target)
	if err != nil {
		return err
	}
	state, record, err := receiver.state()
	if err != nil {
		return err
	}
	return e.initializeParticleList(receiver, state, record, slot, process)
}

func (r particleSystemReceiver) initializeModifier(record int32, data particleDataOperand, slot uint16, process particleInitialization) error {
	if r.plot == nil {
		return r.instance.initializeCurrentParticleModifierWithDraws(record, data.physical, slot, process)
	}
	_, kind, err := r.modifier(record, "particle initialization")
	if err != nil {
		return err
	}
	if data.owner != r.instance {
		return errors.New("plot particle initialization lost its data")
	}
	return r.instance.initializeParticleModifierKind(record, kind, data, slot, process)
}
