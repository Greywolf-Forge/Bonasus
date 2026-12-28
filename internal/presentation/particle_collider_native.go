// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type particleColliderModifierPointer struct {
	owner  *ParticleInstance
	record int32
}
type particleColliderModifierLookup func(particleColliderModifierPointer) (particleColliderModifierPointer, bool, error)

func (e *ParticleInstance) BindNativeParticleColliderProcess(p nap.CurrentNativeParticleColliderProcess) error {
	if e == nil || !e.nativeStaged || e.nativeSource == nil || e.currentImport == nil ||
		e.nativeColliderProcess.IsBound() || !p.IsBound() {
		return errors.New("native Collider binding requires the current fresh clone operation")
	}
	e.nativeColliderProcess = p
	return nil
}

func (e *ParticleInstance) constructNativeColliderManager(id int32) error {
	if e.colliderManagers == nil {
		e.colliderManagers = make(map[int32]*particleColliderManagerCurrent)
	}
	if e.colliderManagers[id] != nil {
		return errors.New("native ColliderManager constructor would replace its suffix")
	}
	e.colliderManagers[id] = &particleColliderManagerCurrent{parent: e, modifier: id}
	return nil
}

func (e *ParticleInstance) copyNativeColliderManager(source *ParticleInstance, id int32) error {
	old, fresh := source.colliderManagers[id], e.colliderManagers[id]
	if old == nil || !old.linked || fresh == nil || fresh.state.first != nil || !e.nativeColliderProcess.IsBound() {
		return errors.New("native ColliderManager Copy lacks its source/fresh constructor")
	}
	if n, err := e.modifierLinks.physical[id].ReferenceCount(); err != nil || n != 0 {
		return errors.New("native ColliderManager Copy precedes its first owning retain")
	}
	if old.state.first != nil {
		first, ok := old.state.first.(*particlePlanarCurrent)
		if !ok {
			return errors.New("native ColliderManager First lacks its typed Planar")
		}
		next, err := e.copyNativePlanar(first)
		if err != nil {
			return err
		}

		fresh.state.first = next
		if err := next.physical.Retain(); err != nil {
			return err
		}
	}
	fresh.linked = true
	return nil
}

func (e *ParticleInstance) copyNativePlanar(old *particlePlanarCurrent) (*particlePlanarCurrent, error) {
	if e == nil || !e.nativeStaged || old == nil || old.parent != e.nativeSource ||
		old.snapshot || old.physical.IsNull() || (!old.linked && !old.nativeCopied) {
		return nil, errors.New("native Planar Copy requires its completed physical source payload")
	}
	var fresh *particlePlanarCurrent
	_, err := e.nativeColliderProcess.Copy(old.physical, func() (nap.CurrentParticleColliderReference, error) {
		globals, ok := e.process.Globals()
		if !ok {
			return nap.CurrentParticleColliderReference{}, errors.New("native Planar constructor requires current process ConstructorOrigin")
		}
		fresh = &particlePlanarCurrent{parent: e, record: old.record, spawn: -1,
			state: newPlanarColliderState(globals.ConstructorOrigin)}

		fresh.state.parameters.XAxis = nap.NIFVec3{X: globals.MeshConstructorDirection[0], Y: globals.MeshConstructorDirection[1], Z: globals.MeshConstructorDirection[2]}
		fresh.physical = nap.ConstructNativeParticleCollider()
		if err := fresh.physical.BindMembers(fresh); err != nil {
			return fresh.physical, err
		}
		if e.colliders == nil {
			e.colliders = make(map[int32]*particlePlanarCurrent)
		}
		e.colliders[old.record] = fresh
		return fresh.physical, nil
	}, func(nap.CurrentParticleColliderReference) error {

		fresh.state.parameters.Bounce = old.state.parameters.Bounce
		fresh.state.parameters.SpawnOnCollide = old.state.parameters.SpawnOnCollide
		fresh.state.parameters.DieOnCollide = old.state.parameters.DieOnCollide
		if old.next != nil {
			next, err := e.copyNativePlanar(old.next)
			if err != nil {
				return err
			}
			fresh.next = next
			if err := next.physical.Retain(); err != nil {
				return err
			}
		}

		fresh.state.parameters.Width, fresh.state.parameters.Height = old.state.parameters.Width, old.state.parameters.Height
		fresh.state.parameters.XAxis, fresh.state.parameters.YAxis = old.state.parameters.XAxis, old.state.parameters.YAxis
		fresh.nativeCopied = true
		return nil
	})
	return fresh, err
}

func (s *particlePlanarCurrent) spawnPointer() particleColliderModifierPointer {
	if s == nil || s.spawn == -1 {
		return particleColliderModifierPointer{}
	}
	owner := s.spawnOwner
	if owner == nil {
		owner = s.parent
	}
	return particleColliderModifierPointer{owner: owner, record: s.spawn}
}

func (e *ParticleInstance) lookupNativeColliderModifier(old particleColliderModifierPointer) (particleColliderModifierPointer, bool, error) {
	if old.owner == nil {
		return particleColliderModifierPointer{}, false, errors.New("native Collider raw Modifier lookup requires a source pointer")
	}
	ref, exists := old.owner.modifierLinks.physical[old.record]
	if !exists || ref.IsNull() {
		return particleColliderModifierPointer{}, false, errors.New("native Collider raw Modifier lacks its physical header")
	}
	fresh, hit, err := e.nativeColliderProcess.LookupModifier(ref)
	if err != nil || !hit {
		return particleColliderModifierPointer{}, hit, err
	}
	if fresh.IsNull() {
		return particleColliderModifierPointer{}, true, nil
	}
	for id, candidate := range e.modifierLinks.physical {
		if candidate == fresh {
			return particleColliderModifierPointer{owner: e, record: id}, true, nil
		}
	}
	return particleColliderModifierPointer{}, false, errors.New("native Collider mapped Modifier is outside its actual destination bank")
}

func (e *ParticleInstance) processNativeColliderManager(source *ParticleInstance, id int32,
	lookupAV func(nap.CurrentAVReference) (nap.CurrentAVReference, bool, error)) error {
	old := source.colliderManagers[id]
	if old == nil || !old.linked || e.colliderManagers[id] == nil {
		return errors.New("native ColliderManager Process lacks its actual source/copy")
	}
	if old.state.first == nil {
		return nil
	}
	first, ok := old.state.first.(*particlePlanarCurrent)
	if !ok {
		return errors.New("native ColliderManager Process First lacks its typed Planar")
	}
	return e.processNativePlanar(first, lookupAV)
}

func (e *ParticleInstance) processNativePlanar(old *particlePlanarCurrent,
	lookupAV func(nap.CurrentAVReference) (nap.CurrentAVReference, bool, error)) error {
	if old == nil || old.snapshot || old.physical.IsNull() {
		return errors.New("native Planar Process lacks its actual source")
	}
	receiver := func(m nap.CurrentParticleColliderMembers) (*particlePlanarCurrent, error) {
		fresh, ok := m.(*particlePlanarCurrent)
		if !ok || fresh.parent != e || fresh.snapshot || !fresh.nativeCopied {
			return nil, errors.New("native Planar Process mapped the wrong physical payload")
		}
		return fresh, nil
	}
	return e.nativeColliderProcess.Process(old.physical, func(m nap.CurrentParticleColliderMembers) error {
		fresh, err := receiver(m)
		if err != nil {
			return err
		}
		return processNativePlanarBase(old, fresh, e.lookupNativeColliderModifier, func(next *particlePlanarCurrent) error {
			return e.processNativePlanar(next, lookupAV)
		})
	}, func(m nap.CurrentParticleColliderMembers) error {
		fresh, err := receiver(m)
		if err != nil {
			return err
		}
		if err := processNativePlanarObject(old, fresh, lookupAV); err != nil {
			return err
		}
		fresh.linked = true
		return nil
	})
}

func processNativePlanarBase(old, fresh *particlePlanarCurrent, lookup particleColliderModifierLookup,
	processNext func(*particlePlanarCurrent) error) error {
	if old == nil || fresh == nil || lookup == nil {
		return errors.New("native Collider base Process lacks its current raw fields/lookup")
	}
	if pointer := old.spawnPointer(); pointer.owner != nil {
		copy, hit, err := lookup(pointer)
		if err != nil {
			return err
		}
		if !hit {
			copy = pointer
		}
		fresh.spawn, fresh.spawnOwner = -1, nil
		if copy.owner != nil {
			fresh.spawn, fresh.spawnOwner = copy.record, copy.owner
		}
	}
	if old.manager != nil {
		pointer := particleColliderModifierPointer{owner: old.manager.parent, record: old.manager.modifier}
		copy, hit, err := lookup(pointer)
		if err != nil {
			return err
		}
		if !hit {
			fresh.manager = old.manager
		} else if copy.owner == nil {
			fresh.manager = nil
		} else {
			manager := copy.owner.colliderManagers[copy.record]
			if manager == nil {
				return fmt.Errorf("native Collider Manager map hit%d lacks the actual typed payload", copy.record)
			}
			fresh.manager = manager
		}
	}
	if old.next != nil {
		if processNext == nil {
			return errors.New("native Collider Next requires source Process virtual receiver")
		}
		return processNext(old.next)
	}
	return nil
}

func (s *particlePlanarCurrent) rawObjectReference() (nap.CurrentAVReference, error) {
	if s == nil || s.snapshot {
		return nap.CurrentAVReference{}, errors.New("native Planar Object requires a physical source")
	}
	if !s.objectPhysical.IsNull() {
		return s.objectPhysical, nil
	}
	if !s.object.present {
		return nap.CurrentAVReference{}, nil
	}
	if s.parent == nil || s.parent.currentImport == nil {
		return nap.CurrentAVReference{}, errors.New("native Planar Object lacks its source namespace")
	}
	return s.parent.currentImport.AVReference(s.object.occurrence)
}

func processNativePlanarObject(old, fresh *particlePlanarCurrent,
	lookup func(nap.CurrentAVReference) (nap.CurrentAVReference, bool, error)) error {
	ref, err := old.rawObjectReference()
	if err != nil || ref.IsNull() {
		return err
	}
	if lookup == nil {
		return errors.New("native Planar Object lacks its current clone lookup")
	}
	copy, hit, err := lookup(ref)
	if err != nil {
		return err
	}
	if !hit {
		copy = ref
	}
	fresh.objectPhysical, fresh.object = copy, particleMeshRef{}
	if !copy.IsNull() {

		if occurrence, err := currentOwnedParticleOccurrence(fresh.parent, copy); err == nil {
			fresh.object = particleMeshRef{occurrence: occurrence, present: true}
		}
	}
	return nil
}
