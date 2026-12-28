// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type particleMeshSystemCurrent struct {
	time   float32
	update byte
}
type particleMeshPool struct {
	retirePending bool
	retireStarted bool
	retireNext    int
	nodes         meshPointerArray[nap.CurrentAVReference]
}
type particleMeshDataCurrent struct {
	snapshot          bool
	observedNode      nap.CurrentAVReference
	nodeRetirePending bool
	retirePhase       uint8
	retiringPool      *particleMeshPool
	node              nap.CurrentAVSlot
	fill              byte
	fillKnown         bool
	defaultPool       uint32
	defaultPoolKnown  bool
	pools             meshPointerArray[*particleMeshPool]
	linked            bool
}
type particleMeshUpdateCurrent struct {
	retirePending bool
	retireStarted bool
	retireNext    int
	nodes         meshPointerArray[nap.CurrentAVReference]
}

func particleOwnedAVRefs() meshReference[nap.CurrentAVReference] {
	return meshReference[nap.CurrentAVReference]{assign: func(slot *nap.CurrentAVReference, next nap.CurrentAVReference) error {
		if !slot.IsNull() {
			if err := slot.Release(); err != nil {
				return err
			}
		}
		*slot = next
		if !next.IsNull() {
			return next.Retain()
		}
		return nil
	}}
}

func loadParticleMeshData(data *nap.NIFParticleData) (*particleMeshDataCurrent, error) {
	source := data.Mesh
	current := &particleMeshDataCurrent{pools: meshPointerArray[*particleMeshPool]{grow: 1}, defaultPoolKnown: true}
	generations := source.Generations
	if source.HasPoolData {
		current.fillKnown = true
		current.defaultPool = source.DefaultPool
		if source.FillPools != 0 {
			current.fill = 1
		}
	} else {
		current.defaultPool = uint32(data.Geometry.VertexCount)
		generations = []uint32{current.defaultPool}
	}
	if len(generations) > math.MaxUint16 {
		return nil, errors.New("MeshData pools exceed qualified native WORD storage")
	}
	current.pools.slots = make([]*particleMeshPool, len(generations))
	for index, capacity := range generations {
		if capacity == 0 && source.HasPoolData {
			continue
		}
		if capacity > math.MaxUint16 {
			return nil, errors.New("MeshData pool exceeds qualified native WORD storage")
		}
		current.pools.slots[index] = &particleMeshPool{nodes: meshPointerArray[nap.CurrentAVReference]{slots: make([]nap.CurrentAVReference, capacity), grow: 1}}
		current.pools.size = uint16(index + 1)
		current.pools.count++
	}
	return current, nil
}

func (e *ParticleInstance) linkCurrentMeshData(record *nap.NIFRecordRange) error {
	var payloads []*ParticleData
	if e.sourceDataView != nil {
		ref, err := e.sourceDataView.ParticleDataReference(int(record.Index))
		if err != nil {
			return err
		}
		members, err := ref.Members()
		if err != nil {
			return err
		}
		payload, ok := members.(*particleDataPayload)
		if !ok {
			return errors.New("SOURCE MeshData has another typed payload")
		}
		payloads = append(payloads, payload.data)
	} else {
		for index, tpl := range e.source.Systems {
			if tpl.DataRecord == record.Index {
				payloads = append(payloads, &e.systems[index])
			}
		}
	}
	for _, data := range payloads {
		if data.mesh == nil || data.Source == nil || data.Source.Mesh == nil {
			return errors.New("MeshData Link lacks typed loaded owner")
		}
		ref := nap.CurrentAVReference{}
		if data.Source.Mesh.Meshes >= 0 {
			object, err := e.currentImport.RecordObject(int(data.Source.Mesh.Meshes))
			if err != nil {
				return err
			}
			ref, err = e.currentImport.Tree().AVReference(object)
			if err != nil {
				return err
			}
		}
		if err := data.mesh.node.Set(ref); err != nil {
			return err
		}
		data.mesh.linked = true
	}
	return nil
}

func (e *ParticleInstance) linkCurrentMeshUpdate(record *nap.NIFRecordRange) error {
	id := int32(record.Index)
	current := &particleMeshUpdateCurrent{nodes: meshPointerArray[nap.CurrentAVReference]{grow: 1}}
	e.meshUpdates[id] = current
	refs := particleOwnedAVRefs()
	if err := current.nodes.reserve(uint32(len(record.Modifier.Meshes)), refs); err != nil {
		return err
	}
	for index, source := range record.Modifier.Meshes {
		ref := nap.CurrentAVReference{}
		if source >= 0 {
			object, err := e.currentImport.RecordObject(int(source))
			if err != nil {
				return err
			}
			ref, err = e.currentImport.Tree().AVReference(object)
			if err != nil {
				return err
			}
		}

		if !ref.IsNull() {
			if err := ref.Retain(); err != nil {
				return err
			}
		}
		if err := current.nodes.set(uint32(index), ref, refs); err != nil {
			return err
		}
		if !ref.IsNull() {
			if err := ref.Release(); err != nil {
				return err
			}
		}
	}
	return nil
}

func currentOwnedParticleOccurrence(owner *ParticleInstance, ref nap.CurrentAVReference) (int, error) {
	tree, object, err := ref.Resolve()
	if err != nil {
		return -1, err
	}
	if owner.currentImport == nil || tree != owner.currentImport.Tree() {
		return -1, errors.New("particle owning AV is outside its current import")
	}
	return owner.currentImport.ObjectOccurrence(object)
}
func remapOwnedParticleAV(source, destination *ParticleInstance, ref nap.CurrentAVReference) (nap.CurrentAVReference, error) {
	if ref.IsNull() {
		return nap.CurrentAVReference{}, nil
	}
	occurrence, err := currentOwnedParticleOccurrence(source, ref)
	if err != nil {
		return nap.CurrentAVReference{}, err
	}
	return destination.currentImport.AVReference(occurrence)
}

func (e *ParticleInstance) NativeOwnedAVs(occurrence int) ([]int, error) {
	index, ok := e.byOccurrence[occurrence]
	if !ok {
		return nil, nil
	}
	names := e.modifierLinks.names[int32(e.source.Systems[index].System)]
	if names == nil {
		return nil, errors.New("native owning graph lacks its current System list")
	}
	var result []int
	appendNode := func(ref nap.CurrentAVReference) error {
		if ref.IsNull() {
			return nil
		}
		at, err := currentOwnedParticleOccurrence(e, ref)
		if err != nil {
			return err
		}
		result = append(result, at)
		return nil
	}
	for _, id := range names.list {
		if update := e.meshUpdates[id]; update != nil {
			if int(update.nodes.size) > len(update.nodes.slots) {
				return nil, errors.New("MeshUpdate current size exceeds its allocation")
			}
			for _, ref := range update.nodes.slots[:update.nodes.size] {
				if err := appendNode(ref); err != nil {
					return nil, err
				}
			}
		}
	}
	if data := e.systems[index].mesh; data != nil {
		if !data.linked || data.node.Borrow().IsNull() {
			return nil, errors.New("native MeshData direct Node copy reaches NULL/unlinked +68")
		}
		if err := appendNode(data.node.Borrow()); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (e *ParticleInstance) copyNativeMeshUpdate(source *ParticleInstance, id int32, direct ...func(nap.CurrentAVReference) (nap.CurrentAVReference, error)) error {
	old := source.meshUpdates[id]
	current := &particleMeshUpdateCurrent{nodes: meshPointerArray[nap.CurrentAVReference]{grow: 1}}
	e.meshUpdates[id] = current
	refs := particleOwnedAVRefs()
	for index, ref := range old.nodes.slots[:old.nodes.size] {
		if ref.IsNull() {
			continue
		}
		var next nap.CurrentAVReference
		var err error
		if len(direct) > 0 && direct[0] != nil {
			next, err = direct[0](ref)
		} else {
			next, err = remapOwnedParticleAV(source, e, ref)
		}
		if err != nil {
			return err
		}
		if err := next.Retain(); err != nil {
			return err
		}
		if index >= len(current.nodes.slots) {
			if err := current.nodes.reserve(uint32(index)+uint32(current.nodes.grow), refs); err != nil {
				return err
			}
		}
		if err := current.nodes.set(uint32(index), next, refs); err != nil {
			return err
		}
		if err := next.Release(); err != nil {
			return err
		}
	}
	return nil
}

func (e *ParticleInstance) updateMeshParticleNodeWorld(index int, world lsystem.DefinitionTransform) error {
	data := e.systems[index].mesh
	if data == nil {
		return nil
	}
	tree, object, err := data.node.Borrow().Resolve()
	if err != nil {
		return err
	}
	return tree.SetParticleMeshNodeWorld(object, world)
}
func (e *ParticleInstance) MeshParticleWorldBound(occurrence int) (lsystem.SceneBound, error) {
	index, ok := e.byOccurrence[occurrence]
	if !ok || e.systems[index].mesh == nil {
		return lsystem.SceneBound{}, errors.New("MeshSystem lacks its MeshData owner")
	}
	tree, object, err := e.systems[index].mesh.node.Borrow().Resolve()
	if err != nil {
		return lsystem.SceneBound{}, err
	}
	return tree.Bound(object)
}
func (e *ParticleInstance) CompleteMeshParticleUpdate(occurrence int, at float32, controllers bool) error {
	current := e.meshSystems[occurrence]
	if current == nil {
		return fmt.Errorf("MeshSystem occurrence%d has no +F0/+F4 owner", occurrence)
	}
	current.time, current.update = at, 0
	if controllers {
		current.update = 1
	}
	return nil
}
