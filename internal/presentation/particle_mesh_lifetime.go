// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
)

type particleMeshGeometryRef struct {
	physical nap.CurrentAVReference
	detached particleMeshRef
}

func (r particleMeshGeometryRef) IsNull() bool {
	return r.physical.IsNull() && !r.detached.present
}
func (r particleMeshGeometryRef) Release() error {
	if r.detached.present {
		return errors.New("detached Mesh Geometry cannot release a physical AV")
	}
	return r.physical.Release()
}
func (r particleMeshGeometryRef) FinishRelease() error {
	if r.detached.present {
		return errors.New("detached Mesh Geometry cannot finish a physical terminal")
	}
	return r.physical.FinishRelease()
}

type particleMeshHelper struct {
	constructed                 byte
	references                  uint32
	terminal, retired, snapshot bool
	partition                   nap.CurrentSkinPartitionReference
	partitionRetainPending      bool
	partitionBuild              *nap.CurrentMeshSkinPartitionBuild
}

func newParticleMeshHelper(partition nap.CurrentSkinPartitionReference) (*particleMeshHelper, error) {
	h := &particleMeshHelper{constructed: 1}
	return h, h.capturePartition(partition)
}

func (h *particleMeshHelper) capturePartition(partition nap.CurrentSkinPartitionReference) error {
	if h == nil || h.partitionRetainPending || !h.partition.IsNull() {
		return errors.New("Mesh helper Partition capture requires its unfinished NULL member")
	}
	if !partition.IsNull() {
		h.partition = partition
		h.partitionRetainPending = true
		if err := partition.Retain(); err != nil {
			return fmt.Errorf("retain mesh partition: %w", err)
		}
		h.partitionRetainPending = false
	}
	return nil
}

func (h *particleMeshHelper) prepareSkin(ref particleMeshGeometryRef) error {
	if h == nil {
		return nil
	}
	if h.partitionRetainPending {
		return errors.New("Mesh lazy visit cannot repeat its unfinished Partition retain")
	}
	if h.partitionBuild.Pending() {
		return h.partitionBuild
	}
	h.partitionBuild = nil
	if h.constructed != 1 || h.snapshot || h.terminal || h.retired || h.references == 0 {
		return errors.New("Mesh lazy visit requires its live physical helper")
	}
	if !h.partition.IsNull() {
		return nil
	}
	if ref.detached.present || ref.physical.IsNull() {
		return errors.New("Mesh lazy visit requires its selected physical Geometry")
	}

	skin, triBased, err := ref.physical.PhysicalTriBasedSkinReference()
	if err != nil || !triBased || skin.IsNull() {
		return err
	}
	partition := skin.Partition()
	if partition.IsNull() {
		frame, ok, err := skin.BeginMeshPartitionBuild(ref.physical)
		h.partitionBuild = frame
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		partition, err = frame.BeginCapture()
		if err != nil {
			return err
		}
		if err := h.capturePartition(partition); err != nil {
			return errors.Join(err, frame)
		}
		return h.finishPartitionCapture()
	}
	return h.capturePartition(partition)
}

func (h *particleMeshHelper) finishPartitionCapture() error {
	if h == nil || h.snapshot || h.terminal || h.retired || h.references == 0 || !h.partitionBuild.Pending() {
		return errors.New("Mesh Partition capture continuation lacks its live helper/frame")
	}
	if h.partitionRetainPending {
		if err := h.partition.Retain(); err != nil {
			return errors.Join(err, h.partitionBuild)
		}
		h.partitionRetainPending = false
	}
	if err := h.partitionBuild.FinishCapture(h.partition); err != nil {
		return err
	}
	h.partitionBuild = nil
	return nil
}

func (h *particleMeshHelper) IsNull() bool { return h == nil }
func (h *particleMeshHelper) retain() error {
	if h == nil || h.snapshot || h.terminal || h.partitionRetainPending || h.partitionBuild.Pending() || h.references == math.MaxUint32 {
		return errors.New("Mesh helper retain requires its live physical allocation")
	}
	h.references++
	return nil
}
func (h *particleMeshHelper) Release() error {
	if h == nil || h.snapshot {
		return errors.New("Mesh helper release requires its physical allocation")
	}
	if h.retired {
		return nil
	}
	if h.partitionRetainPending {
		return errors.New("Mesh helper terminal cannot consume its unfinished Partition retain")
	}
	if h.partitionBuild.Pending() {
		return h.partitionBuild
	}
	if !h.terminal {
		if h.references == 0 {
			return errors.New("Mesh helper has no releasable owner")
		}
		h.references--
		if h.references != 0 {
			return nil
		}
		h.terminal = true
	}
	return h.FinishRelease()
}
func (h *particleMeshHelper) FinishRelease() error {
	if h == nil || h.snapshot || !h.terminal || h.references != 0 {
		return errors.New("Mesh helper has not reached physical terminal")
	}
	if h.retired {
		return nil
	}
	if h.partitionRetainPending {
		return errors.New("Mesh helper terminal cannot consume its unfinished Partition retain")
	}
	if h.partitionBuild.Pending() {
		return h.partitionBuild
	}

	if err := h.partition.Release(); err != nil {
		return err
	}
	h.retired = true
	return nil
}

func particleOwnedMeshHelpers() meshReference[*particleMeshHelper] {
	return meshReference[*particleMeshHelper]{assign: func(slot **particleMeshHelper, next *particleMeshHelper) error {
		if *slot != nil {
			if err := (*slot).Release(); err != nil {
				return err
			}
		}
		*slot = next
		if next != nil {
			return next.retain()
		}
		return nil
	}}
}

func (s *particleMeshCurrent) release() error {
	if s == nil || s.slots == nil {
		return errors.New("MeshEmitter terminal lacks its physical arrays")
	}
	if s.slots.helperConstruction != nil {
		return errors.New("MeshEmitter terminal is held by its unfinished AddMesh helper local")
	}

	if s.retirePhase == 0 {
		if err := releaseParticleReferenceArray(&s.slots.helpers, &s.helperRetireStarted, &s.helperRetireNext, &s.helperRetirePending); err != nil {
			return err
		}
		s.retirePhase = 1
	}
	if s.retirePhase == 1 {
		if err := releaseParticleReferenceArray(&s.slots.meshes, &s.geometryRetireStarted, &s.geometryRetireNext, &s.geometryRetirePending); err != nil {
			return err
		}
		s.retirePhase = 2
	}
	return nil
}

func (e *ParticleInstance) constructSourceMesh(r *nap.NIFRecordRange) error {
	if r == nil || r.Modifier == nil || r.Modifier.Mesh == nil {
		return errors.New("MeshEmitter payload lacks its completed physical Load")
	}
	id := int32(r.Index)
	if e.meshes == nil {
		e.meshes = make(map[int32]*particleMeshCurrent)
	}
	if e.meshes[id] != nil {
		return errors.New("MeshEmitter already has its one constructor suffix")
	}
	p := r.Modifier.Mesh

	s := &particleMeshCurrent{modifier: id, slots: newMeshEmitterSlots[particleMeshGeometryRef, *particleMeshHelper](meshVector(p.Direction))}
	s.slots.velocityMode, s.slots.emissionMode = p.VelocityMode, p.EmissionMode
	e.meshes[id] = s
	return nil
}
