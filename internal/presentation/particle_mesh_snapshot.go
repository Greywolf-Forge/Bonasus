// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

type particleMeshSnapshot struct {
	av           nap.CurrentAVSnapshot
	dataCopies   map[*particleMeshDataCurrent]*particleMeshDataCurrent
	poolCopies   map[*particleMeshPool]*particleMeshPool
	updateCopies map[*particleMeshUpdateCurrent]*particleMeshUpdateCurrent
	systemCopies map[*particleMeshSystemCurrent]*particleMeshSystemCurrent
}

func newParticleMeshSnapshot(av nap.CurrentAVSnapshot) *particleMeshSnapshot {
	return &particleMeshSnapshot{
		av:           av,
		dataCopies:   make(map[*particleMeshDataCurrent]*particleMeshDataCurrent),
		poolCopies:   make(map[*particleMeshPool]*particleMeshPool),
		updateCopies: make(map[*particleMeshUpdateCurrent]*particleMeshUpdateCurrent),
		systemCopies: make(map[*particleMeshSystemCurrent]*particleMeshSystemCurrent),
	}
}

func (e *ParticleInstance) hasMeshSnapshotStorage() bool {
	if len(e.meshSystems) != 0 || len(e.meshUpdates) != 0 {
		return true
	}
	for i := range e.systems {
		if e.systems[i].mesh != nil {
			return true
		}
	}
	return false
}

func (m *particleMeshSnapshot) data(source *particleMeshDataCurrent) (*particleMeshDataCurrent, error) {
	if source == nil {
		return nil, nil
	}
	if copy := m.dataCopies[source]; copy != nil {
		return copy, nil
	}
	node := source.node.Borrow()
	if source.snapshot {
		if !node.IsNull() {
			return nil, &nap.UnsupportedCurrent{Operation: "MeshData observation contains an owning +68 slot"}
		}
		node = source.observedNode
	} else if !source.observedNode.IsNull() {
		return nil, &nap.UnsupportedCurrent{Operation: "physical MeshData contains an observed +68 identity"}
	}
	out := *source
	out.snapshot = true
	out.node = nap.CurrentAVSlot{}
	out.observedNode = nap.CurrentAVReference{}
	out.pools.slots = nil
	out.retiringPool = nil
	var err error
	if out.observedNode, err = m.av.Observe(node); err != nil {
		return nil, err
	}
	if out.pools.slots, err = meshSnapshotSlots(source.pools.slots, m.pool); err != nil {
		return nil, err
	}

	if out.retiringPool, err = m.pool(source.retiringPool); err != nil {
		return nil, err
	}
	m.dataCopies[source] = &out
	return &out, nil
}

func (m *particleMeshSnapshot) pool(source *particleMeshPool) (*particleMeshPool, error) {
	if source == nil {
		return nil, nil
	}
	if copy := m.poolCopies[source]; copy != nil {
		return copy, nil
	}
	out := *source
	out.nodes.slots = nil
	var err error

	if out.nodes.slots, err = meshSnapshotSlots(source.nodes.slots, m.av.Observe); err != nil {
		return nil, err
	}
	m.poolCopies[source] = &out
	return &out, nil
}

func (m *particleMeshSnapshot) update(source *particleMeshUpdateCurrent) (*particleMeshUpdateCurrent, error) {
	if source == nil {
		return nil, nil
	}
	if copy := m.updateCopies[source]; copy != nil {
		return copy, nil
	}
	out := *source
	out.nodes.slots = nil
	var err error
	if out.nodes.slots, err = meshSnapshotSlots(source.nodes.slots, m.av.Observe); err != nil {
		return nil, err
	}
	m.updateCopies[source] = &out
	return &out, nil
}

func (m *particleMeshSnapshot) system(source *particleMeshSystemCurrent) *particleMeshSystemCurrent {
	if source == nil {
		return nil
	}
	if copy := m.systemCopies[source]; copy != nil {
		return copy
	}
	out := *source
	m.systemCopies[source] = &out
	return &out
}

func (m *particleMeshSnapshot) runtime(source, out *ParticleInstance) error {
	out.meshSystems = nil
	if source.meshSystems != nil {
		out.meshSystems = make(map[int]*particleMeshSystemCurrent, len(source.meshSystems))
		for key, state := range source.meshSystems {
			out.meshSystems[key] = m.system(state)
		}
	}
	out.meshUpdates = nil
	if source.meshUpdates != nil {
		out.meshUpdates = make(map[int32]*particleMeshUpdateCurrent, len(source.meshUpdates))
		for key, state := range source.meshUpdates {
			copy, err := m.update(state)
			if err != nil {
				return err
			}
			out.meshUpdates[key] = copy
		}
	}
	return nil
}
