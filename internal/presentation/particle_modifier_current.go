// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

type particleModifierLinks struct {
	physical map[int32]nap.CurrentParticleModifierReference
	payloads map[int32]*particleModifierPayload
	started  bool
	targets  map[int32]particleMeshRef
	inputs   map[int32]particleModifierNameInput
	names    map[int32]*particleModifierNameMap
	next     int
	issue    error
}

func newParticleModifierLinks(records []nap.NIFRecordRange) particleModifierLinks {
	s := particleModifierLinks{targets: make(map[int32]particleMeshRef), inputs: make(map[int32]particleModifierNameInput), names: make(map[int32]*particleModifierNameMap)}
	for _, r := range records {
		if r.Type == "NiParticleSystem" || r.Type == "NiMeshParticleSystem" {
			s.names[int32(r.Index)] = &particleModifierNameMap{}
		}
		if r.Modifier != nil {
			s.targets[int32(r.Index)] = particleMeshRef{}
			active := byte(0)
			if r.Modifier.Active {
				active = 1
			}
			input := particleModifierNameInput{name: r.Name, nullName: len(r.Name) == 0, order: loadedParticleModifierOrder(&r), kind: r.Type, active: active}
			if r.Modifier.Volume != nil {
				input.volume = &particleVolumeCurrent{}
				input.loadEmitter(&r.Modifier.Volume.NIFEmitterParameters)
			} else if r.Modifier.Mesh != nil {
				input.loadEmitter(&r.Modifier.Mesh.NIFEmitterParameters)
			}
			if r.Type == "NiPSysDragModifier" {
				input.drag = newParticleDragCurrent(r.Modifier.Drag)
			}
			if r.Type == "NiPSysGravityModifier" {
				input.gravity = newParticleGravityCurrent(r.Modifier.Gravity)
			}
			if r.Type == "NiPSysSpawnModifier" {
				input.spawn = newParticleSpawnCurrent(r.Modifier.Spawn)
			}
			if r.Type == "NiPSysGrowFadeModifier" {
				input.growFade = newParticleGrowFadeCurrent(r.Modifier.Grow)
			}
			if r.Type == "NiPSysAgeDeathModifier" && r.Modifier.SpawnOnDeath {
				input.ageDeath.spawnOnDeath = 1
			}
			s.inputs[int32(r.Index)] = input
		}
	}
	return s
}

func (i *particleModifierNameInput) loadEmitter(p *nap.NIFEmitterParameters) {
	i.speed = p.Speed
	i.declination, i.declinationVariation = p.Declination, p.DeclinationVariation
	i.planarAngle, i.planarAngleVariation = p.PlanarAngle, p.PlanarAngleVariation
	i.initialRadius, i.lifespan = p.InitialRadius, p.Lifespan
}

func (i *particleModifierNameInput) storeEmitter(p *nap.NIFEmitterParameters) {
	p.Speed = i.speed
	p.Declination, p.DeclinationVariation = i.declination, i.declinationVariation
	p.PlanarAngle, p.PlanarAngleVariation = i.planarAngle, i.planarAngleVariation
	p.InitialRadius, p.Lifespan = i.initialRadius, i.lifespan
}

func loadedParticleModifierOrder(record *nap.NIFRecordRange) uint32 {
	if record.Type == "NiPSysMeshUpdateModifier" {
		return 0x1964
	}
	return record.Modifier.Order
}

func (s *particleModifierLinks) linkSystem(record *nap.NIFRecordRange, resolve func(int32) (particleMeshRef, error)) error {
	m := s.names[int32(record.Index)]
	if m == nil {
		return errors.New("System AddModifier lacks its constructed physical name map")
	}
	var target particleMeshRef
	resolved := false
	for _, ref := range record.References {
		if !strings.HasPrefix(ref.Role, "particle-modifier[") {
			continue
		}
		if ref.Value == -1 {
			return errors.New("System AddModifier reaches a NULL Modifier")
		}
		if _, exists := s.targets[ref.Value]; !exists {
			return fmt.Errorf("System AddModifier lacks loaded Modifier #%d", ref.Value)
		}
		if !resolved {
			var err error
			target, err = resolve(int32(record.Index))
			if err != nil {
				return err
			}
			if !target.present {
				return errors.New("System AddModifier lacks its actual CURRENT System")
			}
			resolved = true
		}
		input, exists := s.inputs[ref.Value]
		if !exists {
			return fmt.Errorf("System AddModifier lacks loaded name/Order for Modifier #%d", ref.Value)
		}
		var owner []nap.CurrentParticleModifierReference
		if s.physical != nil {
			ptr, exists := s.physical[ref.Value]
			if !exists || ptr.IsNull() {
				return fmt.Errorf("System AddModifier lacks physical Modifier%d", ref.Value)
			}
			owner = append(owner, ptr)
		}
		if err := m.add(ref.Value, input, s.inputs, owner...); err != nil {
			return err
		}

		s.targets[ref.Value] = target
	}
	return nil
}

func (s particleModifierLinks) snapshot() particleModifierLinks {
	out := s
	out.physical, out.payloads = nil, nil
	if s.targets != nil {
		out.targets = make(map[int32]particleMeshRef, len(s.targets))
		for id, target := range s.targets {
			out.targets[id] = target
		}
	}
	if s.inputs != nil {
		out.inputs = make(map[int32]particleModifierNameInput, len(s.inputs))
		for id, input := range s.inputs {
			input.bound = nil
			if input.gravity != nil {
				gravity := *input.gravity
				gravity.object = nap.CurrentAVReference{}
				gravity.observed = true
				input.gravity = &gravity
			}
			out.inputs[id] = input
		}
	}
	if s.names != nil {
		out.names = make(map[int32]*particleModifierNameMap, len(s.names))
		for id, names := range s.names {
			out.names[id] = names.snapshot()
		}
	}
	return out
}

func (e *ParticleInstance) currentModifierTarget(modifier int32) (particleMeshRef, error) {
	if e == nil {
		return particleMeshRef{}, errors.New("CURRENT Modifier has no particle owner")
	}
	target, exists := e.modifierLinks.targets[modifier]
	if !exists {
		return particleMeshRef{}, fmt.Errorf("CURRENT Modifier #%d has no loaded physical slot", modifier)
	}
	return target, nil
}

func (e *ParticleInstance) currentModifierData(modifier int32) (*ParticleData, error) {
	target, err := e.currentModifierTarget(modifier)
	if err != nil {
		return nil, err
	}
	if !target.present {
		return nil, fmt.Errorf("CURRENT Modifier #%d has a NULL target System", modifier)
	}
	index, exists := e.byOccurrence[target.occurrence]
	if !exists || index < 0 || index >= len(e.systems) {
		return nil, fmt.Errorf("CURRENT Modifier #%d target occurrence %d has no typed ParticleData owner", modifier, target.occurrence)
	}
	return &e.systems[index], nil
}

func (e *ParticleInstance) LinkSourceRecord(origin *nap.CurrentImport, index int) error {
	if origin == nil || origin.Tree() == nil || origin.Runtime() != e {
		return errors.New("particle SOURCE Link has no actual runtime import")
	}
	if e.currentImport != nil && e.currentImport != origin {
		return errors.New("particle SOURCE Link reached a foreign import")
	}
	e.currentImport = origin
	if e.source == nil || e.source.Walk == nil || index < 0 || index >= len(e.source.Walk.Records) {
		return errors.New("particle SOURCE Link has no physical record")
	}
	e.modifierLinks.started = true
	if e.modifierLinks.issue != nil {
		return e.modifierLinks.issue
	}
	if index != e.modifierLinks.next {
		return errors.New("particle SOURCE Link is outside the one ordered record pass")
	}
	return e.linkCurrentParticleRecord(&e.source.Walk.Records[index])
}

func (e *ParticleInstance) bindCurrentParticleLinks() error {
	e.modifierLinks.started = true
	if e.source == nil || e.source.Walk == nil {
		return errors.New("particle Link lacks retained source records")
	}
	if e.modifierLinks.issue != nil {
		return e.modifierLinks.issue
	}
	for e.modifierLinks.next < len(e.source.Walk.Records) {
		if err := e.linkCurrentParticleRecord(&e.source.Walk.Records[e.modifierLinks.next]); err != nil {
			return err
		}
	}
	return nil
}

func (e *ParticleInstance) linkCurrentParticleRecord(r *nap.NIFRecordRange) error {
	var err error
	switch {
	case r.Type == "NiParticleSystem" || r.Type == "NiMeshParticleSystem":
		err = e.modifierLinks.linkSystem(r, e.meshRef)
	case r.Type == "NiPSysDragModifier":
		err = e.linkCurrentDrag(r)
	case r.Type == "NiPSysGravityModifier":
		err = e.linkCurrentGravity(r)
	case r.Type == "NiPSysColorModifier":
		err = e.linkSourceColorModifier(r)
	case r.Type == "NiPSysAgeDeathModifier":
		err = e.linkCurrentAgeDeath(r)
	case r.Type == "NiMeshPSysData":
		err = e.linkCurrentMeshData(r)
	case r.Type == "NiPSysMeshUpdateModifier":
		err = e.linkCurrentMeshUpdate(r)
	case r.Modifier != nil && r.Modifier.Mesh != nil:
		err = e.linkCurrentMesh(r)
	case r.Modifier != nil && r.Modifier.Volume != nil:
		err = e.linkCurrentVolume(r)
	case r.Type == "NiPSysColliderManager":
		err = e.linkCurrentColliderManager(r)
	case r.Type == "NiPSysPlanarCollider":
		err = e.linkCurrentPlanar(r)
	}
	if err != nil {
		if r.Modifier != nil && r.Modifier.Mesh != nil {
			e.modifierLinks.issue = err
		} else {
			e.modifierLinks.issue = fmt.Errorf("CURRENT %s #%d Link: %w", r.Type, r.Index, err)
		}
		return e.modifierLinks.issue
	}
	e.modifierLinks.next++
	return nil
}

func (e *ParticleInstance) directParticleImport() bool {
	return e.currentImport != nil && e.currentImport.Runtime() == e && !e.currentImport.PhysicalSource() &&
		!e.snapshotValues && e.sourceDataView == nil && e.modifierLinks.physical == nil && e.modifierLinks.payloads == nil
}
