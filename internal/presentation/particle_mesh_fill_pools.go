// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
)

type particleMeshFillPoolsFrame struct {
	owner        *ParticleInstance
	origin       *nap.CurrentImport
	record       int32
	version      uint32
	phase        string
	capturedData nap.CurrentParticleDataReference
	requested    uint16
	generation   uint32
	slot         uint32
	pool         *particleMeshPool
	template     nap.CurrentAVReference
	clone        *nap.CurrentImport
	selected     nap.CurrentAVReference

	cloneReturned          bool
	adopted                bool
	selectedHeld           bool
	selectedReleaseEntered bool
	storeEntered           bool
	storeReturned          bool
}

type particleMeshFillPoolsPrefixError struct {
	cause error
	frame *particleMeshFillPoolsFrame
}

func (e *particleMeshFillPoolsPrefixError) Error() string { return e.cause.Error() }
func (e *particleMeshFillPoolsPrefixError) Unwrap() error { return e.cause }

var _ nap.CurrentSourceRecordPostLinker = (*ParticleInstance)(nil)

func (e *ParticleInstance) PostLinkSourceRecord(origin *nap.CurrentImport, index int, version uint32) error {
	if e == nil || origin == nil || origin.Runtime() != e || origin != e.currentImport {
		return errors.New("particle SOURCE PostLink lacks its actual runtime import")
	}
	if e.source == nil || e.source.Walk == nil || index < 0 || index >= len(e.source.Walk.Records) {
		return errors.New("particle SOURCE PostLink lacks its reached record")
	}
	record := &e.source.Walk.Records[index]
	if record.Type != "NiPSysMeshUpdateModifier" {
		return nil
	}
	frame := &particleMeshFillPoolsFrame{
		owner: e, origin: origin, record: int32(index), version: version, phase: "mesh fill link",
	}
	if err := frame.postLink(); err != nil {
		return &particleMeshFillPoolsPrefixError{cause: err, frame: frame}
	}
	return nil
}

func (f *particleMeshFillPoolsFrame) dataMembers() (*particleMeshDataCurrent, error) {
	data, err := borrowCurrentParticleData(f.capturedData)
	if err != nil {
		return nil, fmt.Errorf("Mesh FillPools %s Data: %w", f.phase, err)
	}
	if f.capturedData.Type() != "NiMeshPSysData" || data.mesh == nil {
		return nil, fmt.Errorf("Mesh FillPools %s lacks actual MeshData storage", f.phase)
	}
	return data.mesh, nil
}

func (f *particleMeshFillPoolsFrame) captureData() error {
	target, err := f.owner.currentModifierTarget(f.record)
	if err != nil {
		return err
	}
	data, err := f.owner.borrowCurrentSystemData(target)
	if err != nil {
		return err
	}
	f.capturedData = data.current
	return nil
}

func (f *particleMeshFillPoolsFrame) postLink() error {
	if err := f.owner.requireCurrentMeshUpdateHeader(f.record, f.phase); err != nil {
		return err
	}

	if f.version <= 0x0a010000 {
		f.phase = "mesh fill get update"
		update := f.owner.meshUpdates[f.record]
		if update == nil {
			return errors.New("mesh templates have no array header")
		}
		f.requested = update.nodes.size
		f.phase = "mesh fill bind data"
		if err := f.captureData(); err != nil {
			return err
		}
		f.phase = "mesh fill check data"
		data, err := f.dataMembers()
		if err != nil {
			return err
		}
		if f.requested == data.pools.size {
			return nil
		}
		f.phase = "mesh fill check version"
		return fmt.Errorf("unsupported legacy mesh pool resize from %d to %d", data.pools.size, f.requested)
	}

	f.phase = "mesh fill capture data"
	if err := f.captureData(); err != nil {
		return err
	}
	f.phase = "mesh fill read members"
	data, err := f.dataMembers()
	if err != nil {
		return err
	}
	if !data.fillKnown {
		return errors.New("mesh fill setting is uninitialized")
	}
	if data.fill == 0 {
		return nil
	}
	f.phase = "mesh fill refresh members"
	data, err = f.dataMembers()
	if err != nil {
		return err
	}
	if data.pools.size == 0 {
		return nil
	}
	for {
		f.phase = "mesh fill get header"
		if err := f.owner.requireCurrentMeshUpdateHeader(f.record, f.phase); err != nil {
			return err
		}
		update := f.owner.meshUpdates[f.record]
		if update == nil || len(update.nodes.slots) > math.MaxUint16 {
			return errors.New("mesh template capacity is missing")
		}
		if f.generation < uint32(len(update.nodes.slots)) {
			f.phase = "mesh fill get template"
			f.template = update.nodes.slots[f.generation]
			if !f.template.IsNull() {
				if err := f.fillPool(); err != nil {
					return err
				}
			}
		}
		f.phase = "mesh fill reload data"
		data, err = f.dataMembers()
		if err != nil {
			return err
		}
		size := uint32(data.pools.size)
		f.generation++
		if f.generation >= size {
			return nil
		}
	}
}

func (f *particleMeshFillPoolsFrame) poolCapacity() (uint32, error) {
	if f.pool == nil || len(f.pool.nodes.slots) > math.MaxUint16 {
		return 0, fmt.Errorf("Mesh FillPools %s lacks captured pool WORD capacity", f.phase)
	}
	return uint32(len(f.pool.nodes.slots)), nil
}

func (f *particleMeshFillPoolsFrame) fillPool() error {
	f.phase = "mesh fill read pool table"
	data, err := f.dataMembers()
	if err != nil {
		return err
	}
	if f.generation >= uint32(data.pools.size) {
		return nil
	}
	f.phase = "mesh fill check generation"
	if uint64(f.generation) >= uint64(len(data.pools.slots)) {
		return errors.New("mesh pool slot is unavailable during fill")
	}
	f.pool = data.pools.slots[f.generation]
	if f.pool == nil {
		return nil
	}
	f.slot = 0
	f.phase = "mesh fill read capacity"
	capacity, err := f.poolCapacity()
	if err != nil {
		return err
	}
	if capacity == 0 {
		return nil
	}
	for {
		f.clone, f.selected = nil, nap.CurrentAVReference{}
		f.cloneReturned, f.adopted = false, false
		f.selectedHeld, f.selectedReleaseEntered = false, false
		f.storeEntered, f.storeReturned = false, false
		f.phase = "mesh fill clone"
		f.clone, f.selected, err = NativeCloneSelectedParticleMesh(f.template, f.owner.process)
		if err != nil {
			return err
		}
		f.cloneReturned = true
		if !f.selected.IsNull() {
			f.phase = "mesh fill retain"
			if err := f.selected.Retain(); err != nil {
				return err
			}
			f.selectedHeld = true
		}

		if f.clone != nil && !f.selected.IsNull() {
			f.phase = "mesh fill namespace"
			if _, err := f.origin.Tree().AdoptCurrentOwned(f.clone); err != nil {
				return err
			}
			f.adopted = true
		}
		f.phase = "mesh fill store"
		f.storeEntered = true
		if err := f.pool.nodes.set(f.slot, f.selected, particleOwnedAVRefs()); err != nil {
			return err
		}
		f.storeReturned = true
		if f.selectedHeld {
			f.phase = "mesh fill release"
			f.selectedReleaseEntered = true
			if err := f.selected.Release(); err != nil {
				return err
			}
			f.selectedHeld = false
		}
		f.phase = "mesh fill refresh capacity"
		capacity, err = f.poolCapacity()
		if err != nil {
			return err
		}
		f.slot++
		if f.slot >= capacity {
			return nil
		}
	}
}
