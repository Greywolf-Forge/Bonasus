// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
)

type particleModifierPayload struct {
	instance             *ParticleInstance
	record               int32
	nameFreed            bool
	bound                particleBoundCurrent
	colorData            nap.CurrentKeyDataSlot
	colorBegin, colorEnd float32
}

func (p *particleModifierPayload) ReleaseParticleModifierMembers() error {
	if p == nil || p.instance == nil {
		return errors.New("Modifier terminal lacks its typed payload")
	}
	e := p.instance
	record := &e.source.Walk.Records[p.record]
	if record.Type == "NiPSysColliderManager" {
		if err := e.releaseCurrentColliderManager(p.record); err != nil {
			return err
		}
	}
	if record.Type == "NiPSysMeshEmitter" {
		if err := e.meshes[p.record].release(); err != nil {
			return err
		}
	}
	if record.Type == "NiPSysMeshUpdateModifier" {
		if update := e.meshUpdates[p.record]; update != nil {
			if err := releaseParticleReferenceArray(&update.nodes, &update.retireStarted, &update.retireNext, &update.retirePending); err != nil {
				return err
			}
		}
	}
	if record.Type == "NiPSysColorModifier" {

		if err := p.colorData.Release(); err != nil {
			return err
		}
	}

	if record.Type == "NiPSysBoundUpdateModifier" {
		if err := p.bound.buffer.retire(); err != nil {
			return err
		}
	}

	p.nameFreed = true
	return nil
}
func (e *ParticleInstance) bindSourceParticleModifiers(view nap.CurrentSourceView) error {
	e.modifierLinks.physical = make(map[int32]nap.CurrentParticleModifierReference)
	e.modifierLinks.payloads = make(map[int32]*particleModifierPayload)
	for _, record := range view.Walk.Records {
		if record.Modifier == nil {
			continue
		}
		ref, err := view.ParticleModifierReference(int(record.Index))
		if err != nil {
			return err
		}
		if record.Type == "NiPSysRotationModifier" {
			if _, ok := e.modifierLinks.inputs[int32(record.Index)]; !ok || record.Modifier.Rotation == nil {
				return errors.New("Rotation SOURCE bind lacks its existing input receiver or decoded Load")
			}
		}
		payload := &particleModifierPayload{instance: e, record: int32(record.Index)}
		if err := ref.BindMembers(payload); err != nil {
			return err
		}
		e.modifierLinks.physical[int32(record.Index)] = ref
		e.modifierLinks.payloads[int32(record.Index)] = payload
		if record.Type == "NiPSysBoundUpdateModifier" {
			if err := payload.bound.setSkip(record.Modifier.BoundSkip); err != nil {
				return err
			}
		}
		if record.Type == "NiPSysRotationModifier" {
			axis, err := ref.ConsumeRotationConstructorAxis()
			if err != nil {
				return err
			}

			input := e.modifierLinks.inputs[int32(record.Index)]
			input.rotation = newParticleRotationCurrent(axis)
			input.rotation.load(record.Modifier.Rotation)
			e.modifierLinks.inputs[int32(record.Index)] = input
		}
		if record.Type == "NiPSysMeshEmitter" {
			if err := e.constructSourceMesh(&record); err != nil {
				return err
			}
		}
	}
	return nil
}
func (e *ParticleInstance) constructNativeModifier(record int32, kind string, constructorContext ...*nap.CurrentTree) error {
	var rotation particleRotationCurrent
	if kind == "NiPSysRotationModifier" {
		var tree *nap.CurrentTree
		if len(constructorContext) > 1 {
			return errors.New("Rotation constructor has ambiguous process context")
		}
		if len(constructorContext) == 1 {
			tree = constructorContext[0]
		} else if e.currentImport != nil {
			tree = e.currentImport.Tree()
		}
		axis, err := tree.ReadCurrentProcessPlaneNormal()
		if err != nil {
			return err
		}
		rotation = newParticleRotationCurrent(axis)
	}
	ref, err := nap.ConstructNativeParticleModifier(kind)
	if err != nil {
		return err
	}
	payload := &particleModifierPayload{instance: e, record: record}
	if err := ref.BindMembers(payload); err != nil {
		return err
	}
	e.modifierLinks.physical[record] = ref
	e.modifierLinks.payloads[record] = payload
	if kind == "NiPSysRotationModifier" {
		if e.modifierLinks.inputs == nil {
			e.modifierLinks.inputs = make(map[int32]particleModifierNameInput)
		}
		input := e.modifierLinks.inputs[record]
		input.rotation = rotation
		e.modifierLinks.inputs[record] = input
	}
	if kind == "NiPSysAgeDeathModifier" {
		if e.modifierLinks.inputs == nil {
			e.modifierLinks.inputs = make(map[int32]particleModifierNameInput)
		}
		input := e.modifierLinks.inputs[record]
		input.kind, input.ageDeath = kind, particleAgeDeathCurrent{}
		e.modifierLinks.inputs[record] = input
	}
	if particleVolumeKind(kind) {
		if e.modifierLinks.inputs == nil {
			e.modifierLinks.inputs = make(map[int32]particleModifierNameInput)
		}
		input := e.modifierLinks.inputs[record]
		input.kind, input.volume = kind, &particleVolumeCurrent{}
		e.modifierLinks.inputs[record] = input
	}
	if kind == "NiPSysMeshEmitter" {
		return e.constructNativeMesh(record)
	}
	if kind == "NiPSysColliderManager" {
		return e.constructNativeColliderManager(record)
	}
	return nil
}

type particleSystemMembers struct {
	instance *ParticleInstance
	index    int
}

func (p *particleSystemMembers) ReleaseParticleSystemMembers() error {
	e := p.instance
	state := &e.systemStates[p.index]
	record := int32(e.source.Systems[p.index].System)
	names := e.modifierLinks.names[record]
	if names == nil {
		return errors.New("System terminal has no physical map/list")
	}
	if !state.mapRetired {

		for index := range names.buckets {
			names.buckets[index] = nil
		}
		names.count = 0
		state.mapRetired = true
	}

	for state.modifierRetireIndex < len(names.list) {
		id := names.list[state.modifierRetireIndex]
		ref, exists := e.modifierLinks.physical[id]
		if !exists || ref.IsNull() {
			return fmt.Errorf("System terminal Modifier%d has no physical list owner", id)
		}
		if err := ref.Release(); err != nil {
			return err
		}
		state.modifierRetireIndex++
	}
	names.list = nil
	return nil
}
func (e *ParticleInstance) bindPhysicalSystem(occurrence, index int) error {
	return e.currentImport.BindParticleSystemMembers(occurrence, &e.systemStates[index].data, &particleSystemMembers{instance: e, index: index})
}

func (p *particleModifierPayload) setColorData(data nap.CurrentKeyDataReference) error {
	if !data.IsNull() && data.Kind() != "NiColorData" {
		return errors.New("ColorModifier requires actual ColorData")
	}
	if err := p.colorData.Set(data); err != nil {
		return err
	}
	p.colorBegin, p.colorEnd = 0, 0
	keys, err := data.Track()
	if err != nil {
		return err
	}
	if keys != nil && len(keys.Keys) > 0 {
		p.colorBegin = keys.Keys[0].Time
		p.colorEnd = keys.Keys[len(keys.Keys)-1].Time
	}
	return nil
}
func (e *ParticleInstance) linkSourceColorModifier(record *nap.NIFRecordRange) error {
	if e.sourceDataView == nil {
		return nil
	}
	payload := e.modifierLinks.payloads[int32(record.Index)]
	if payload == nil {
		return errors.New("ColorModifier Link has no factory payload")
	}
	data := nap.CurrentKeyDataReference{}
	for _, ref := range record.References {
		if ref.Role == "color-data" && ref.Value >= 0 {
			var err error
			data, err = e.sourceDataView.KeyDataForRecord(int(ref.Value))
			if err != nil {
				return err
			}
			break
		}
	}
	return payload.setColorData(data)
}
func (e *ParticleInstance) copyNativeColorModifier(source *ParticleInstance, record int32) error {
	old, fresh := source.modifierLinks.payloads[record], e.modifierLinks.payloads[record]
	if old == nil || fresh == nil {
		return errors.New("native ColorModifier has no actual source/destination")
	}
	return fresh.setColorData(old.colorData.Borrow())
}
