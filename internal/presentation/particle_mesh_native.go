// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) constructNativeMesh(id int32) error {
	globals, ok := e.process.Globals()
	if !ok {
		return errors.New("native Mesh constructor lacks current process globals")
	}
	if e.meshes == nil {
		e.meshes = make(map[int32]*particleMeshCurrent)
	}
	if e.meshes[id] != nil {
		return errors.New("native Mesh constructor would replace an existing suffix")
	}
	e.meshes[id] = &particleMeshCurrent{modifier: id,
		slots: newMeshEmitterSlots[particleMeshGeometryRef, *particleMeshHelper](globals.MeshConstructorDirection)}
	return nil
}

func (e *ParticleInstance) copyNativeMesh(source *ParticleInstance, id int32) error {
	old, fresh := source.meshes[id], e.meshes[id]
	if old == nil || old.slots == nil || !old.linked || old.issue != nil || fresh == nil || fresh.slots == nil {
		return errors.New("native Mesh Copy lacks completed source/fresh constructor")
	}
	return old.slots.copyNative(fresh.slots, e.meshMemory().geometry)
}

func (e *ParticleInstance) processNativeMesh(source *ParticleInstance, id int32, lookup func(nap.CurrentAVReference) (nap.CurrentAVReference, bool, error)) error {
	old, fresh := source.meshes[id], e.meshes[id]
	if old == nil || old.slots == nil || fresh == nil || fresh.slots == nil || fresh.linked || fresh.issue != nil {
		return errors.New("native Mesh Process lacks its fresh copied suffix")
	}
	err := old.slots.processNative(fresh.slots, func(ref particleMeshGeometryRef) (particleMeshGeometryRef, bool, error) {
		if ref.detached.present || ref.physical.IsNull() || lookup == nil {
			return particleMeshGeometryRef{}, false, errors.New("native Mesh lookup requires actual Geometry and current clone map")
		}
		copied, hit, err := lookup(ref.physical)
		return particleMeshGeometryRef{physical: copied}, hit, err
	}, e.meshMemory())
	if err != nil {
		fresh.issue = fmt.Errorf("CURRENT Mesh modifier #%d Native Process: %w", id, err)
		return fresh.issue
	}
	fresh.linked = true
	return nil
}
