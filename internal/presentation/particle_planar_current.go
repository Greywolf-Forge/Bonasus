// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type particleColliderManagerCurrent struct {
	state                    particleColliderManager
	parent                   *ParticleInstance
	modifier                 int32
	linked                   bool
	snapshot                 bool
	suffixIssue, targetIssue error
	observedTarget           particleMeshRef
}

type particlePlanarCurrent struct {
	physical                                nap.CurrentParticleColliderReference
	record                                  int32
	snapshot, retired, nativeCopied         bool
	spawnOwner                              *ParticleInstance
	objectPhysical                          nap.CurrentAVReference
	state                                   planarColliderState
	parent                                  *ParticleInstance
	spawn                                   int32
	manager                                 *particleColliderManagerCurrent
	next                                    *particlePlanarCurrent
	object                                  particleMeshRef
	snapshotObserved                        bool
	virtualIssue, objectIssue, managerIssue error
	linked                                  bool
	worldVisiting                           bool
	queryVisiting                           bool
}

func (e *ParticleInstance) constructCurrentColliders() error {
	if e.source == nil || e.source.Walk == nil {
		return nil
	}
	for i := range e.source.Walk.Records {
		r := &e.source.Walk.Records[i]
		switch r.Type {
		case "NiPSysColliderManager":
			if r.Modifier == nil || r.Modifier.FirstCollider == nil {
				return fmt.Errorf("ColliderManager #%d lacks its source Load payload", r.Index)
			}
			if e.colliderManagers == nil {
				e.colliderManagers = make(map[int32]*particleColliderManagerCurrent)
			}
			e.colliderManagers[int32(r.Index)] = &particleColliderManagerCurrent{parent: e, modifier: int32(r.Index)}
		case "NiPSysPlanarCollider":
			if r.PlanarCollider == nil {
				return fmt.Errorf("PlanarCollider #%d lacks its source Load payload", r.Index)
			}
			globals, ok := e.process.Globals()
			if !ok {
				return errors.New("PlanarCollider constructor requires the existing process ConstructorOrigin")
			}
			if e.colliders == nil {
				e.colliders = make(map[int32]*particlePlanarCurrent)
			}
			s := &particlePlanarCurrent{parent: e, record: int32(r.Index), spawn: -1, state: newPlanarColliderState(globals.ConstructorOrigin)}
			loadPlanarColliderState(&s.state, *r.PlanarCollider)
			e.colliders[int32(r.Index)] = s
		}
	}
	return nil
}

func (e *ParticleInstance) currentPlanar(ref int32) (*particlePlanarCurrent, error) {
	if ref == -1 {
		return nil, nil
	}
	if s := e.colliders[ref]; s != nil {
		return s, nil
	}
	return nil, fmt.Errorf("collider reference #%d has no qualified physical Planar payload", ref)
}

func (e *ParticleInstance) linkCurrentColliderManager(r *nap.NIFRecordRange) error {
	s := e.colliderManagers[int32(r.Index)]
	if s == nil || r.Modifier == nil || r.Modifier.FirstCollider == nil {
		return errors.New("ColliderManager Link lacks its constructed/loaded payload")
	}
	if e.sourceDataView == nil || e.modifierLinks.physical[int32(r.Index)].IsNull() {
		return errors.New("ColliderManager Link requires its physical SOURCE owner")
	}
	first, err := e.currentPlanar(*r.Modifier.FirstCollider)
	if err != nil {
		return err
	}
	if err := s.setFirst(first); err != nil {
		return err
	}
	s.linked = true
	return nil
}

func (e *ParticleInstance) linkCurrentPlanar(r *nap.NIFRecordRange) error {
	s := e.colliders[int32(r.Index)]
	if s == nil || r.PlanarCollider == nil {
		return errors.New("Planar Link lacks its constructed/loaded payload")
	}
	if s.physical.IsNull() || s.snapshot {
		return errors.New("Planar Link requires its physical SOURCE owner")
	}
	p := r.PlanarCollider
	if p.SpawnModifier != -1 {
		if _, exists := e.modifierLinks.targets[p.SpawnModifier]; !exists {
			return fmt.Errorf("Planar Spawn reference #%d has no loaded Modifier", p.SpawnModifier)
		}
	}
	s.spawn, s.spawnOwner = p.SpawnModifier, nil
	if p.Manager == -1 {
		s.manager = nil
	} else {
		manager := e.colliderManagers[p.Manager]
		if manager == nil {
			return fmt.Errorf("Planar Manager reference #%d has no physical ColliderManager", p.Manager)
		}
		s.manager = manager
	}
	next, err := e.currentPlanar(p.Next)
	if err != nil {
		return err
	}
	if err := s.setNext(next); err != nil {
		return err
	}
	object, err := e.meshRef(p.Object)
	if err != nil {
		return err
	}
	s.object, s.objectPhysical, s.linked = object, nap.CurrentAVReference{}, true
	return nil
}

func (s *particlePlanarCurrent) systemWorld() (lsystem.DefinitionTransform, error) {
	return s.systemWorldOperand(particleDataOperand{})
}

func (s *particlePlanarCurrent) systemWorldOperand(operand particleDataOperand) (lsystem.DefinitionTransform, error) {
	if s.snapshot && s.managerIssue != nil {
		return lsystem.DefinitionTransform{}, s.managerIssue
	}
	if s.manager == nil {
		return lsystem.DefinitionTransform{}, errors.New("Planar World reaches a NULL Manager")
	}
	if s.manager.parent == nil {
		return lsystem.DefinitionTransform{}, errors.New("Planar World lacks its actual Manager owner")
	}
	if s.snapshot {
		if !s.manager.snapshot || s.manager.parent != s.parent {
			return lsystem.DefinitionTransform{}, &nap.UnsupportedCurrent{Operation: "copied Planar Manager lacks its current namespace"}
		}
		if s.manager.suffixIssue != nil {
			return lsystem.DefinitionTransform{}, s.manager.suffixIssue
		}
	}
	target, err := s.manager.parent.currentModifierTarget(s.manager.modifier)
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	if !target.present {
		return lsystem.DefinitionTransform{}, errors.New("Planar World reaches a NULL Manager.Target")
	}
	if s.snapshot {
		if _, err := operand.planarVirtualReceiver(s); err != nil {
			return lsystem.DefinitionTransform{}, err
		}
		if target == s.manager.observedTarget && s.manager.targetIssue != nil {
			return lsystem.DefinitionTransform{}, s.manager.targetIssue
		}
		if s.manager.parent.currentImport == nil {
			return lsystem.DefinitionTransform{}, errors.New("copied Planar Target lacks its current import")
		}
		return s.manager.parent.currentImport.World(target.occurrence)
	}
	if s.manager.parent.worlds == nil {
		return lsystem.DefinitionTransform{}, errors.New("Planar World lacks its actual Manager World receiver")
	}
	return s.manager.parent.worlds(target.occurrence)
}

func (s *particlePlanarCurrent) updateColliderWorld() error {
	return s.updateColliderWorldOperand(particleDataOperand{})
}

func (s *particlePlanarCurrent) updateColliderWorldOperand(operand particleDataOperand) error {
	if operand.values != nil || s.snapshot {
		if _, err := operand.planarVirtualReceiver(s); err != nil {
			return err
		}
	}
	if s.worldVisiting {
		return errors.New("Planar World reaches a non-terminating physical Next cycle")
	}
	s.worldVisiting = true
	defer func() { s.worldVisiting = false }()
	if s.parent == nil {
		return errors.New("Planar World lacks its physical particle owner")
	}
	globals, ok := s.parent.process.Globals()
	if !ok {
		return errors.New("Planar World requires the current process ConstructorOrigin")
	}
	var object func() (lsystem.DefinitionTransform, error)
	if s.object.present || !s.objectPhysical.IsNull() {
		object = func() (lsystem.DefinitionTransform, error) {
			if s.snapshot {
				if _, err := operand.planarVirtualReceiver(s); err != nil {
					return lsystem.DefinitionTransform{}, err
				}
				if s.objectIssue != nil {
					return lsystem.DefinitionTransform{}, s.objectIssue
				}
				return s.parent.currentImport.World(s.object.occurrence)
			}
			if !s.objectPhysical.IsNull() {
				tree, id, err := s.objectPhysical.Resolve()
				if err != nil {
					return lsystem.DefinitionTransform{}, err
				}
				return tree.World(id)
			}
			if s.parent.worlds == nil {
				return lsystem.DefinitionTransform{}, errors.New("Planar Object lacks its current World owner")
			}
			return s.parent.worlds(s.object.occurrence)
		}
	}
	if err := s.state.updateWorldReached(globals.ConstructorOrigin, object, func() (lsystem.DefinitionTransform, error) { return s.systemWorldOperand(operand) }); err != nil {
		return err
	}
	if s.next != nil {
		return s.next.updateColliderWorldOperand(operand)
	}
	return nil
}

func (s *particlePlanarCurrent) queryCollider(previous float32, candidate *float32, data *ParticleData, index uint16) (particleCollider, error) {
	return s.queryColliderOperand(previous, candidate, data, index, particleDataOperand{})
}

func (s *particlePlanarCurrent) queryColliderOperand(previous float32, candidate *float32, data *ParticleData, index uint16, operand particleDataOperand) (particleCollider, error) {
	var globals *planarColliderGlobals
	if s.parent != nil && s.parent.process != nil {
		process := s.parent.process
		process.planarMu.Lock()
		defer process.planarMu.Unlock()
		globals = &process.planarGlobals
	}
	return s.queryCurrentOperand(previous, candidate, data, index, globals, operand)
}

func (s *particlePlanarCurrent) queryCurrentOperand(previous float32, candidate *float32, data *ParticleData, index uint16, globals *planarColliderGlobals, operand particleDataOperand) (particleCollider, error) {
	if operand.values != nil || s.snapshot {
		if _, err := operand.planarVirtualReceiver(s); err != nil {
			return nil, err
		}
	}
	if s.queryVisiting {
		return nil, errors.New("Planar query reaches a non-terminating physical Next cycle")
	}
	s.queryVisiting = true
	defer func() { s.queryVisiting = false }()
	if data == nil || int(index) >= len(data.Positions) {
		return nil, fmt.Errorf("Planar query position read %d lacks reached storage", index)
	}
	position := meshVector(data.Positions[index])
	velocity := func() ([3]float32, error) {
		if int(index) >= len(data.Descriptions) {
			return [3]float32{}, fmt.Errorf("Planar query velocity read %d lacks reached Description storage", index)
		}
		return meshVector(data.Descriptions[index].Velocity), nil
	}
	var chosen particleCollider
	next := func() (*planarColliderState, error) {
		actualNext := s.next
		if actualNext == nil {
			return nil, nil
		}
		var err error
		chosen, err = actualNext.queryCurrentOperand(previous, candidate, data, index, globals, operand)
		if chosen != nil {
			return &chosen.(*particlePlanarCurrent).state, err
		}
		return nil, err
	}
	found, err := s.state.queryReached(previous, candidate, position, velocity, globals, next)
	if err != nil {
		return nil, err
	}
	if found == &s.state {
		return s, nil
	}
	return chosen, nil
}

func (s *particlePlanarCurrent) applyCollider(now float32, data *ParticleData, index uint16) error {
	return s.applyColliderOperand(now, data, index, particleDataOperand{})
}

func (s *particlePlanarCurrent) applyColliderOperand(now float32, data *ParticleData, index uint16, operand particleDataOperand) error {
	if operand.values != nil || s.snapshot {
		if _, err := operand.planarVirtualReceiver(s); err != nil {
			return err
		}
	}

	if err := planarCheck32("reflection normal y", s.state.plane[1]); err != nil {
		return err
	}
	if data == nil || int(index) >= len(data.Descriptions) {
		return planarPrefix("reflection velocity y", fmt.Errorf("result velocity read %d lacks reached Description storage", index))
	}
	velocity := meshVector(data.Descriptions[index].Velocity)
	var progress planarApplyProgress
	err := s.state.applyVelocityReached(now, &velocity, &progress)

	destination := &data.Descriptions[index].Velocity
	if progress.velocityMask&1 != 0 {
		destination.X = velocity[0]
	}
	if progress.velocityMask&2 != 0 {
		destination.Y = velocity[1]
	}
	if progress.velocityMask&4 != 0 {
		destination.Z = velocity[2]
	}
	if err != nil {
		return err
	}
	if int(index) >= len(data.Positions) {
		return planarPrefix("reflection store position", fmt.Errorf("result position store %d lacks reached storage after Velocity publication", index))
	}
	data.Positions[index].X = s.state.contact[0]
	data.Positions[index].Y = s.state.contact[1]
	data.Positions[index].Z = s.state.contact[2]
	if s.state.parameters.SpawnOnCollide != 0 && s.spawn != -1 {
		if s.snapshot && s.managerIssue != nil {
			return planarPrefix("collider spawn manager", s.managerIssue)
		}
		if s.manager == nil {
			return planarPrefix("collider spawn manager", errors.New("Spawn reaches a NULL collider.Manager"))
		}
		if s.manager.parent == nil {
			return planarPrefix("collider spawn parent", errors.New("Spawn lacks its actual Manager owner"))
		}
		if s.snapshot {
			if !s.manager.snapshot || s.manager.parent != s.parent {
				return planarPrefix("collider spawn parent", &nap.UnsupportedCurrent{Operation: "copied Planar Spawn Manager lacks its current namespace"})
			}
			if s.manager.suffixIssue != nil {
				return planarPrefix("collider spawn parent", s.manager.suffixIssue)
			}
		}
		system, err := s.manager.parent.currentModifierTarget(s.manager.modifier)
		if err != nil {
			return planarPrefix("collider spawn parent", err)
		}
		if s.parent == nil {
			return planarPrefix("collider spawn trigger", errors.New("Spawn lacks its executing particle owner"))
		}
		if s.snapshot {
			return planarPrefix("collider spawn trigger", &nap.UnsupportedCurrent{Operation: "Plot Planar Spawn requires its qualified copied Spawn receiver"})
		}
		if err := s.spawnPointer().spawnCurrent(now, s.state.contactTime, index, s.manager.parent, system, s.parent.process, s.parent.currentImport); err != nil {
			return planarPrefix("collider spawn trigger", err)
		}
	}

	if s.state.parameters.DieOnCollide != 0 {
		if err := data.Remove(index); err != nil {
			return planarPrefix("collider spawn remove", err)
		}
	}
	return nil
}

func (e *ParticleInstance) updateCurrentColliderManager(id int32, data *ParticleData, at float32) error {
	m := e.colliderManagers[id]
	if m == nil {
		if data != nil && data.Active == 0 {
			return nil
		}
		return fmt.Errorf("ColliderManager #%d lacks its physical constructed payload", id)
	}
	return m.state.update(data, at, func() (float32, error) { return e.currentModifierPrevious(id) })
}

func (e *ParticleInstance) cloneCurrentColliders(out *ParticleInstance) error {
	managers := make(map[*particleColliderManagerCurrent]*particleColliderManagerCurrent)
	planars := make(map[*particlePlanarCurrent]*particlePlanarCurrent)
	if e.colliderManagers != nil {
		out.colliderManagers = make(map[int32]*particleColliderManagerCurrent, len(e.colliderManagers))
		for id, old := range e.colliderManagers {
			if old == nil {
				out.colliderManagers[id] = nil
				continue
			}
			if managers[old] == nil {
				copy := *old
				copy.parent, copy.state.first = out, nil
				e.snapshotColliderManager(old, &copy)
				managers[old] = &copy
			}
			out.colliderManagers[id] = managers[old]
		}
	}

	var copyPlanar func(*particlePlanarCurrent) (*particlePlanarCurrent, error)
	copyPlanar = func(old *particlePlanarCurrent) (*particlePlanarCurrent, error) {
		if old == nil {
			return nil, nil
		}
		if copy := planars[old]; copy != nil {
			return copy, nil
		}
		if old.parent != e {
			return nil, errors.New("Planar snapshot reaches an owning edge outside its source namespace")
		}
		copy := *old
		copy.parent, copy.worldVisiting, copy.queryVisiting = out, false, false
		copy.physical, copy.snapshot = nap.CurrentParticleColliderReference{}, true
		if spawn := old.spawnPointer(); spawn.owner != nil && spawn.owner != e {
			return nil, errors.New("Planar snapshot Spawn requires a local Modifier observation")
		}
		copy.spawnOwner = nil
		e.snapshotPlanar(old, &copy)
		copy.objectPhysical = nap.CurrentAVReference{}
		copy.manager = managers[old.manager]
		if old.manager != nil && copy.manager == nil {
			copy.managerIssue = errors.New("Planar snapshot Manager requires a local Modifier observation")
		}
		planars[old] = &copy
		next, err := copyPlanar(old.next)
		if err != nil {
			return nil, err
		}
		copy.next = next
		return &copy, nil
	}
	if e.colliders != nil {
		out.colliders = make(map[int32]*particlePlanarCurrent, len(e.colliders))
		for id, old := range e.colliders {
			copy, err := copyPlanar(old)
			if err != nil {
				return err
			}
			out.colliders[id] = copy
		}
	}
	for old, copy := range managers {
		if old.state.first != nil {
			first, ok := old.state.first.(*particlePlanarCurrent)
			if !ok {
				return errors.New("ColliderManager snapshot lacks its typed Planar First")
			}
			next, err := copyPlanar(first)
			if err != nil {
				return err
			}
			copy.state.first = next
		}
	}
	return nil
}
