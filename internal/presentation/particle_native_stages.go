// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"maps"
	"strings"
)

func (e *ParticleInstance) beginNativeParticleClone(worlds ParticleWorld, process *ParticleProcess) (*ParticleInstance, error) {
	return e.beginNativeParticleCloneScope(worlds, process, false)
}

func (e *ParticleInstance) beginNativeParticleCloneScope(worlds ParticleWorld, process *ParticleProcess, selected bool) (*ParticleInstance, error) {
	if e == nil || e.source == nil || e.source.Walk == nil || e.currentImport == nil || worlds == nil {
		return nil, errors.New("native particle copy lacks actual source/import/world owner")
	}
	if !e.modifierLinks.started || e.modifierLinks.issue != nil || e.modifierLinks.next != len(e.source.Walk.Records) {
		return nil, errors.New("native particle copy requires completed source Link")
	}
	if e.nativeSelection != nil {
		if !selected {
			return nil, errors.New("whole native particle clone requires a complete runtime source")
		}
		if err := e.validateSelectedParticleMeshStorage(); err != nil {
			return nil, err
		}
	} else if len(e.systems) != len(e.systemStates) || len(e.systems) != len(e.source.Systems) {
		return nil, errors.New("native System/Data owners are inconsistent")
	}
	count := 0
	byOccurrence := make(map[int]int)
	var paths map[int]birthPath
	if !selected {
		count, byOccurrence, paths = len(e.systems), maps.Clone(e.byOccurrence), e.paths
	}

	out := &ParticleInstance{source: e.source, model: e.model, worlds: worlds, process: process,
		byOccurrence: byOccurrence, paths: paths, systems: make([]ParticleData, count),
		systemStates: make([]particleSystemState, count), particles: make([]CityParticleView, count),
		worldInitialized: make([]byte, count), lightScopes: make([]nap.CurrentLightScope, count),
		nativeSource: e, nativeStaged: true, nativeConstructed: make(map[int]bool), nativeCopied: make(map[int]bool), nativeProcessed: make(map[int]bool),
		meshSystems: make(map[int]*particleMeshSystemCurrent), meshUpdates: make(map[int32]*particleMeshUpdateCurrent)}
	if selected {
		out.nativeSelection = new(particleNativeSelection)
	}
	out.modifierLinks = particleModifierLinks{physical: make(map[int32]nap.CurrentParticleModifierReference), payloads: make(map[int32]*particleModifierPayload), started: true, next: e.modifierLinks.next, targets: make(map[int32]particleMeshRef),
		inputs: make(map[int32]particleModifierNameInput), names: make(map[int32]*particleModifierNameMap)}
	return out, nil
}

func (e *ParticleInstance) ConstructNativeObject(occurrence int) error {
	if e.nativeSelection != nil {
		return e.constructSelectedNativeObject(occurrence)
	}
	index, system := e.byOccurrence[occurrence]
	if !system {
		return nil
	}
	if !e.nativeStaged || e.nativeSource == nil || e.nativeConstructed[occurrence] {
		return errors.New("native System constructor is not a fresh reached stage")
	}
	e.nativeConstructed[occurrence] = true
	e.systemStates[index] = newParticleSystemState()
	if err := e.bindPhysicalSystem(occurrence, index); err != nil {
		return err
	}
	record := int32(e.source.Systems[index].System)
	e.modifierLinks.names[record] = new(particleModifierNameMap)
	if e.nativeSource.meshSystems[occurrence] != nil {
		e.meshSystems[occurrence] = &particleMeshSystemCurrent{update: 1}
	}
	return nil
}

func (e *ParticleInstance) CopyNativeObjectNET(occurrence int) error {
	if e.nativeSelection != nil {
		return e.copySelectedNativeObjectNET(occurrence)
	}
	index, system := e.byOccurrence[occurrence]
	if !system {
		return nil
	}
	if !e.nativeConstructed[occurrence] {
		return errors.New("native System ObjectNET precedes constructor")
	}
	source := e.nativeSource
	if issue := source.source.Systems[index].EmissionIssue; issue != "" {
		return fmt.Errorf("native System controller owner: %s", issue)
	}
	for _, old := range source.emitters {
		if old.occurrence != occurrence {
			continue
		}
		playback, err := old.playback.BeginNativeSystemTime(&e.systemStates[index].previous)
		if err != nil {
			return err
		}
		e.emitters = append(e.emitters, particleEmitter{parent: e, data: &e.systems[index], system: &e.systemStates[index],
			template: old.template, occurrence: occurrence, playback: playback})
	}
	return nil
}

func (e *ParticleInstance) CopyNativeObjectMembers(occurrence int, copyAV func(nap.CurrentAVReference) (nap.CurrentAVReference, error)) error {
	if e.nativeSelection != nil {
		return e.copySelectedNativeObjectMembers(occurrence)
	}
	index, system := e.byOccurrence[occurrence]
	if !system {
		return nil
	}
	if !e.nativeConstructed[occurrence] || e.nativeCopied[occurrence] {
		return errors.New("native System CopyMembers has invalid stage")
	}
	for j := range e.emitters {
		if e.emitters[j].occurrence == occurrence {
			if err := e.currentImport.BindNativeEmissionPlayback(occurrence, e.emitters[j].playback); err != nil {
				return err
			}
		}
	}
	source := e.nativeSource
	record := int32(source.source.Systems[index].System)
	names := source.modifierLinks.names[record]
	if names == nil {
		return fmt.Errorf("native System #%d lacks its physical list", record)
	}
	e.systemStates[index].worldSpace = source.systemStates[index].worldSpace
	e.systemStates[index].worldSpaceKnown = source.systemStates[index].worldSpaceKnown

	for _, id := range names.list {
		if _, found := e.modifierLinks.inputs[id]; found {
			return fmt.Errorf("native direct Modifier copy repeats physical Modifier #%d", id)
		}
		if id < 0 || int(id) >= len(source.source.Walk.Records) {
			return errors.New("native System list reaches invalid Modifier")
		}
		child := &source.source.Walk.Records[id]
		switch child.Type {
		case "NiPSysPositionModifier", "NiPSysGrowFadeModifier", "NiPSysBoundUpdateModifier", "NiPSysSpawnModifier",
			"NiPSysAgeDeathModifier", "NiPSysBoxEmitter", "NiPSysCylinderEmitter", "NiPSysSphereEmitter", "NiPSysMeshEmitter",
			"NiPSysGravityModifier", "NiPSysDragModifier", "NiPSysColorModifier", "NiPSysRotationModifier", "NiPSysMeshUpdateModifier", "NiPSysColliderManager":
		default:
			return fmt.Errorf("native System Modifier #%d %s requires its typed copy operator", id, child.Type)
		}
		if err := e.constructNativeModifier(id, child.Type); err != nil {
			return err
		}
		if err := e.nativeColliderProcess.RegisterModifier(source.modifierLinks.physical[id], e.modifierLinks.physical[id]); err != nil {
			return err
		}
		input, ok := source.modifierLinks.inputs[id]
		if !ok {
			return errors.New("native Modifier lacks physical name/order")
		}
		input.name = strings.Clone(input.name)
		input = copyNativeDrag(input)
		if particleVolumeKind(child.Type) {
			input.volume = e.modifierLinks.inputs[id].volume
		}
		if child.Type == "NiPSysGravityModifier" {
			input.gravity = nil
		}
		if child.Type == "NiPSysAgeDeathModifier" {
			input.ageDeath = e.modifierLinks.inputs[id].ageDeath
		}
		e.modifierLinks.inputs[id] = input
		e.modifierLinks.targets[id] = particleMeshRef{}
		if child.Type == "NiPSysGravityModifier" {
			if err := e.copyNativeGravity(source, id); err != nil {
				return err
			}
		}
		if child.Type == "NiPSysAgeDeathModifier" {
			e.copyNativeAgeDeathFlag(source, id)
		}
		if child.Type == "NiPSysColorModifier" {
			if err := e.copyNativeColorModifier(source, id); err != nil {
				return err
			}
		}
		if child.Type == "NiPSysBoundUpdateModifier" {
			if err := e.copyNativeBound(source, id); err != nil {
				return err
			}
		}
		if child.Type == "NiPSysMeshEmitter" {
			if err := e.copyNativeMesh(source, id); err != nil {
				return err
			}
		}
		if child.Type == "NiPSysColliderManager" {
			if err := e.copyNativeColliderManager(source, id); err != nil {
				return err
			}
		}
		if source.meshUpdates[id] != nil {
			if err := e.copyNativeMeshUpdate(source, id, copyAV); err != nil {
				return err
			}
		}
		ref := e.modifierLinks.physical[id]
		if err := ref.Retain(); err != nil {
			return err
		}
		if err := ref.Retain(); err != nil {
			return err
		}
		e.modifierLinks.names[record].list = append(e.modifierLinks.names[record].list, id)
		if err := ref.Release(); err != nil {
			return err
		}
	}
	e.systemStates[index].previous = source.systemStates[index].previous
	data, err := copyNativeParticleData(&source.systems[index])
	if err != nil {
		return fmt.Errorf("native System #%d Data: %w", record, err)
	}
	if old := source.systems[index].mesh; old != nil {

		data.mesh.fill, data.mesh.fillKnown = 0, false
		if copyAV == nil {
			return errors.New("native MeshData lacks direct AV copy receiver")
		}
		next, err := copyAV(old.node.Borrow())
		if err != nil {
			return err
		}
		if err := data.mesh.node.Set(next); err != nil {
			return err
		}
		data.mesh.linked = true
		data.mesh.fill, data.mesh.fillKnown = old.fill, old.fillKnown
	}
	if err := e.systemStates[index].data.Set(data.current, false); err != nil {
		return err
	}
	e.systems[index] = data
	e.systems[index].relocatePhysicalPayload()
	if old := source.meshSystems[occurrence]; old != nil {
		e.meshSystems[occurrence].time, e.meshSystems[occurrence].update = old.time, old.update
	}
	e.particles[index] = CityParticleView{parent: e, Current: &e.systems[index], Template: &e.source.Systems[index]}
	e.nativeCopied[occurrence] = true
	return nil
}

func (e *ParticleInstance) ProcessNativeObjectMembers(occurrence int, processAV func(nap.CurrentAVReference) error, lookupAV func(nap.CurrentAVReference) (nap.CurrentAVReference, bool, error)) error {
	if e.nativeSelection != nil {
		return e.processSelectedNativeObjectMembers(occurrence)
	}
	index, system := e.byOccurrence[occurrence]
	if !system {
		return nil
	}
	if !e.nativeCopied[occurrence] || e.nativeProcessed[occurrence] {
		return errors.New("native System Process has invalid stage")
	}
	source := e.nativeSource
	record := int32(source.source.Systems[index].System)
	names := source.modifierLinks.names[record]
	clones := make(map[int32]int32, len(e.modifierLinks.inputs))
	for id := range e.modifierLinks.inputs {
		clones[id] = id
	}
	if err := names.copyNativeKeysInto(e.modifierLinks.names[record], clones); err != nil {
		return err
	}
	for _, id := range names.list {
		if err := e.nativeColliderProcess.MarkModifier(source.modifierLinks.physical[id]); err != nil {
			return err
		}
		old, exists := source.modifierLinks.targets[id]
		if !exists || !old.present {
			return fmt.Errorf("native Modifier #%d has no qualified Target map hit", id)
		}
		if _, err := source.currentImport.Object(old.occurrence); err != nil {
			return err
		}
		if id, err := e.currentImport.Object(old.occurrence); err != nil || id < 0 {
			return errors.New("native Modifier Target is not constructed")
		}
		e.modifierLinks.targets[id] = old
		if source.modifierLinks.inputs[id].kind == "NiPSysGravityModifier" {
			if err := e.processNativeGravity(source, id, lookupAV); err != nil {
				return err
			}
		}
		if source.modifierLinks.inputs[id].kind == "NiPSysAgeDeathModifier" {
			if err := e.processNativeAgeDeath(source, id); err != nil {
				return err
			}
		}
		if source.modifierLinks.inputs[id].drag != nil {
			if err := e.processNativeDrag(source, id, lookupAV); err != nil {
				return err
			}
		}
		if particleVolumeKind(source.modifierLinks.inputs[id].kind) {
			if err := e.processNativeVolume(source, id, lookupAV); err != nil {
				return err
			}
		}
		if source.meshes[id] != nil {
			if err := e.processNativeMesh(source, id, lookupAV); err != nil {
				return err
			}
		}
		if source.colliderManagers[id] != nil {
			if err := e.processNativeColliderManager(source, id, lookupAV); err != nil {
				return err
			}
		}
		if update := source.meshUpdates[id]; update != nil {
			for _, ref := range update.nodes.slots[:update.nodes.size] {
				if !ref.IsNull() {
					if err := processAV(ref); err != nil {
						return err
					}
				}
			}
		}
	}
	if data := source.systems[index].mesh; data != nil {
		if err := processAV(data.node.Borrow()); err != nil {
			return err
		}
	}
	e.nativeProcessed[occurrence] = true
	return nil
}
func (e *ParticleInstance) FinishNativeObjects() error {
	if !e.nativeStaged || e.nativeSource == nil {
		return errors.New("native Particle finish has no active copy")
	}
	if e.nativeSelection != nil {
		if err := e.finishSelectedNativeObjects(); err != nil {
			return err
		}
	} else {
		for occurrence, index := range e.byOccurrence {
			if e.nativeProcessed[occurrence] {
				continue
			}

			source := e.nativeSource
			if e.currentImport == nil || e.nativeConstructed[occurrence] || e.nativeCopied[occurrence] ||
				index < 0 || index >= len(source.systemStates) || !source.systemStates[index].mapRetired ||
				!source.currentImport.ParticleSystemRetired(occurrence, &source.systemStates[index].data) {
				return fmt.Errorf("native Particle finish omitted a physical System at occurrence %d", occurrence)
			}
			id, err := e.currentImport.Object(occurrence)
			if err != nil || id != -1 {
				return fmt.Errorf("native Particle finish mapped a retired System at occurrence %d", occurrence)
			}
			data, err := source.cloneParticleDataValues(index)
			if err != nil {
				return err
			}
			if !data.retired {
				return fmt.Errorf("native Particle finish lost live Data at occurrence %d", occurrence)
			}
			e.systems[index] = data
			e.systemStates[index].mapRetired = true
			e.particles[index] = CityParticleView{parent: e, Current: &e.systems[index], Template: &e.source.Systems[index]}
		}
		if e.nativeSource.emission != nil {
			e.emission = &CityEmissionReport{Sources: len(e.emitters)}
			e.unemitted = len(e.emitters)
		}
	}
	e.nativeSource = nil
	e.nativeColliderProcess = nap.CurrentNativeParticleColliderProcess{}
	e.nativeStaged = false
	e.nativeConstructed, e.nativeCopied, e.nativeProcessed = nil, nil, nil
	return nil
}

func (e *ParticleInstance) NativeParticleModifierCopy(source nap.CurrentParticleModifierLookup, record int32) (int32, bool, error) {
	if e == nil || !e.nativeStaged || e.nativeSource == nil {
		return 0, false, errors.New("native Modifier lookup has no active clone process")
	}
	if source != e.nativeSource {
		return 0, false, nil
	}
	old, oldOK := e.nativeSource.modifierLinks.physical[record]
	fresh, freshOK := e.modifierLinks.physical[record]
	if !oldOK || old.IsNull() {
		return 0, false, errors.New("native Modifier source is not a physical object")
	}
	mapped, hit, err := e.nativeColliderProcess.LookupModifier(old)
	if err != nil || !hit {
		return 0, hit, err
	}

	if !freshOK || fresh.IsNull() || mapped != fresh {
		return 0, false, errors.New("native Modifier registration differs from its unique-record projection")
	}
	return record, true, nil
}
