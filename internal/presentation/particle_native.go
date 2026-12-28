// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"bonasusx5/internal/nap"
)

func NativeParticleRuntimeClone(process *ParticleProcess) nap.NativeCloneRuntime {
	return func(source nap.CurrentRuntime, world nap.CurrentWorld) (nap.CurrentRuntime, error) {
		particle, ok := source.(*ParticleInstance)
		if !ok || particle == nil {
			return nil, fmt.Errorf("native particle copier reached runtime %T", source)
		}
		copy, err := particle.beginNativeParticleClone(ParticleWorld(world), process)
		if err != nil {
			return nil, err
		}
		return copy, nil
	}
}

func (e *ParticleInstance) NativeClone(worlds ParticleWorld, process *ParticleProcess) (*ParticleInstance, error) {
	if e == nil || e.source == nil || e.source.Walk == nil || e.currentImport == nil || worlds == nil {
		return nil, errors.New("native particle copy lacks its actual source/import/world owner")
	}
	if !e.modifierLinks.started || e.modifierLinks.issue != nil ||
		e.modifierLinks.next != len(e.source.Walk.Records) {
		return nil, errors.New("native particle copy requires the reached complete source Link")
	}
	if len(e.systems) != len(e.systemStates) || len(e.systems) != len(e.source.Systems) {
		return nil, errors.New("native particle System/Data owners are inconsistent")
	}
	out := &ParticleInstance{
		source: e.source, model: e.model, worlds: worlds, process: process,
		byOccurrence: maps.Clone(e.byOccurrence), paths: e.paths,
		systems:          make([]ParticleData, len(e.systems)),
		systemStates:     make([]particleSystemState, len(e.systems)),
		particles:        make([]CityParticleView, len(e.systems)),
		worldInitialized: make([]byte, len(e.systems)),
		lightScopes:      make([]nap.CurrentLightScope, len(e.systems)),
		nativeSource:     e,
		meshSystems:      make(map[int]*particleMeshSystemCurrent),
		meshUpdates:      make(map[int32]*particleMeshUpdateCurrent),
	}
	var err error
	out.controls, err = e.controls.CloneNativeRuntimeControls()
	if err != nil {
		return nil, err
	}
	out.modifierLinks = particleModifierLinks{
		started: true, next: e.modifierLinks.next,
		targets: make(map[int32]particleMeshRef),
		inputs:  make(map[int32]particleModifierNameInput),
		names:   make(map[int32]*particleModifierNameMap),
	}
	for _, old := range e.emitters {
		index, ok := out.byOccurrence[old.occurrence]
		if !ok {
			return nil, errors.New("native emitter has no cloned System")
		}
		playback, err := old.playback.CloneNativeSystemTime(&out.systemStates[index].previous)
		if err != nil {
			return nil, err
		}
		out.emitters = append(out.emitters, particleEmitter{
			parent: out, data: &out.systems[index], system: &out.systemStates[index],
			template: old.template, occurrence: old.occurrence, playback: playback,
		})
	}
	copyOrder, _, err := e.currentImport.NativeRuntimeCloneOrder()
	if err != nil {
		return nil, err
	}

	clones := make(map[int32]int32)
	for _, occurrence := range copyOrder {
		index, isSystem := e.byOccurrence[occurrence]
		if !isSystem {
			continue
		}
		system := e.source.Systems[index]
		record := int32(system.System)
		kind := e.source.Walk.Records[record].Type
		if kind != "NiParticleSystem" && kind != "NiMeshParticleSystem" {
			return nil, fmt.Errorf("native %s requires its typed System copy operator", kind)
		}
		names := e.modifierLinks.names[record]
		if names == nil {
			return nil, fmt.Errorf("native System #%d lacks its physical list", record)
		}
		for _, id := range names.list {
			if _, exists := clones[id]; exists {
				return nil, fmt.Errorf("native System direct child copy repeats physical Modifier #%d", id)
			}
			if id < 0 || int(id) >= len(e.source.Walk.Records) {
				return nil, errors.New("native System list reaches an invalid Modifier")
			}
			child := &e.source.Walk.Records[id]
			switch child.Type {
			case "NiPSysPositionModifier", "NiPSysGrowFadeModifier",
				"NiPSysBoundUpdateModifier", "NiPSysSpawnModifier",
				"NiPSysAgeDeathModifier", "NiPSysBoxEmitter",
				"NiPSysCylinderEmitter", "NiPSysSphereEmitter",
				"NiPSysGravityModifier", "NiPSysColorModifier", "NiPSysRotationModifier",
				"NiPSysMeshUpdateModifier":
			default:
				return nil, fmt.Errorf("native System Modifier #%d %s requires its typed copy operator", id, child.Type)
			}
			input, ok := e.modifierLinks.inputs[id]
			if !ok {
				return nil, errors.New("native Modifier copy lacks its physical name/order")
			}
			input.name = strings.Clone(input.name)
			if particleVolumeKind(input.kind) {
				volume, err := e.currentVolumeObject(id)
				if err != nil {
					return nil, err
				}
				if volume.observed || !volume.object.IsNull() {
					return nil, errors.New("legacy Volume native copy requires the staged physical Object Process")
				}
				input.volume = &particleVolumeCurrent{}
			}
			out.modifierLinks.inputs[id] = input
			out.modifierLinks.targets[id] = particleMeshRef{}
			clones[id] = id
		}

		out.systemStates[index].previous = e.systemStates[index].previous
		out.systems[index], err = copyNativeParticleData(&e.systems[index])
		if err != nil {
			return nil, fmt.Errorf("native System #%d Data: %w", record, err)
		}
		out.systems[index].relocatePhysicalPayload()
		if current := e.meshSystems[occurrence]; current != nil {
			fields := *current
			out.meshSystems[occurrence] = &fields
		}
		out.particles[index] = CityParticleView{
			parent: out, Current: &out.systems[index], Template: &e.source.Systems[index],
		}
	}
	if e.emission != nil {
		out.emission = &CityEmissionReport{Sources: len(out.emitters)}
		out.unemitted = len(out.emitters)
	}
	return out, nil
}

func (e *ParticleInstance) finishNativeParticleClone() error {
	source := e.nativeSource
	if source == nil {
		return nil
	}
	if e.currentImport == nil {
		return errors.New("native particle ProcessClone lacks its destination import")
	}
	clones := make(map[int32]int32, len(e.modifierLinks.inputs))
	for id := range e.modifierLinks.inputs {
		clones[id] = id
	}
	_, processOrder, err := source.currentImport.NativeRuntimeCloneOrder()
	if err != nil {
		return err
	}
	for _, occurrence := range processOrder {
		index, isSystem := source.byOccurrence[occurrence]
		if !isSystem {
			continue
		}
		system := source.source.Systems[index]
		record := int32(system.System)
		names := source.modifierLinks.names[record]
		var err error
		e.modifierLinks.names[record], err = names.copyNativeKeys(clones)
		if err != nil {
			return err
		}
		for _, id := range names.list {
			old, exists := source.modifierLinks.targets[id]
			if !exists || !old.present {
				return fmt.Errorf("native Modifier #%d target has no qualified clone-map hit", id)
			}
			if _, err := source.currentImport.Object(old.occurrence); err != nil {
				return err
			}
			if _, err := e.currentImport.Object(old.occurrence); err != nil {
				return err
			}
			e.modifierLinks.targets[id] = old
		}
	}
	e.nativeSource = nil
	return nil
}

func NativeCloneCurrentEffect(source *nap.CurrentImport, clock *nap.InlineTimeCache, process *ParticleProcess) (*nap.CurrentImport, error) {
	if source == nil {
		return nil, errors.New("native particle effect has no source import")
	}
	out, err := source.NativeClone(-1, clock, NativeParticleRuntimeClone(process))
	if err != nil {
		return nil, err
	}
	if err := BindCurrentParticleImport(out); err != nil {
		return out, err
	}
	return out, nil
}

func (e *ParticleInstance) BindNativeCopy(destination *nap.CurrentImport) error {
	source := e.nativeSource
	if source == nil || destination == nil || e.currentImport != nil {
		return errors.New("native owning copy requires one fresh destination binding")
	}
	e.currentImport = destination
	if e.nativeStaged {
		return nil
	}
	copyOrder, _, err := source.currentImport.NativeRuntimeCloneOrder()
	if err != nil {
		return err
	}
	for _, occurrence := range copyOrder {
		index, ok := source.byOccurrence[occurrence]
		if !ok {
			continue
		}
		names := source.modifierLinks.names[int32(source.source.Systems[index].System)]
		for _, id := range names.list {
			if source.meshUpdates[id] != nil {
				if err := e.copyNativeMeshUpdate(source, id); err != nil {
					return err
				}
			}
		}
		if source.systems[index].mesh != nil {
			ref, err := remapOwnedParticleAV(source, e, source.systems[index].mesh.node.Borrow())
			if err != nil {
				return err
			}
			if err := e.systems[index].mesh.node.Set(ref); err != nil {
				return err
			}
			e.systems[index].mesh.linked = true
		}
	}
	return nil
}
