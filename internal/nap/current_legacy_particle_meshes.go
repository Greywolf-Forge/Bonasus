// SPDX-License-Identifier: MIT
package nap

type currentLegacyParticleMeshes struct {
	node              currentSourceRootSlot
	dirty, dirtyKnown bool
	call              *currentLegacyParticleMeshCall
}

type currentLegacyParticleMeshCall struct {
	operation, phase string
	index            uint16
	output           CurrentAVReference
	lastOutput       CurrentAVReference
}

func (d *CurrentGeometryData) constructLegacyParticleMeshes(issuer *EffectIssuer) error {
	if d == nil || d.current == nil || d.legacyParticles == nil || d.legacyParticles.meshes != nil {
		return unsupportedCurrent("legacy MeshData constructor requires its fresh completed ParticleData base")
	}
	m := &currentLegacyParticleMeshes{}
	d.legacyParticles.meshes = m
	node, err := newCurrentPlainNode(issuer)
	if err != nil {
		return err
	}
	if err := m.node.Set(currentSourceRootReference{av: node}); err != nil {
		return err
	}
	m.dirty, m.dirtyKnown = false, true
	return nil
}

func (m *currentLegacyParticleMeshes) physicalNode() (*plotCurrentAV, error) {
	if m == nil || m.node.pendingRetain {
		return nil, unsupportedCurrent("legacy MeshData Node has an unfinished member store")
	}
	node := m.node.value.av
	if node == nil {
		return nil, unsupportedCurrent("legacy MeshData Node virtual call requires its actual non-NULL NiNode")
	}
	if _, err := currentAVLifetimeOf(node); err != nil {
		return nil, err
	}
	if node.record.Type != "NiNode" {
		return nil, unsupportedCurrent("legacy MeshData Node virtual call lacks its plain NiNode dispatch")
	}
	return node, nil
}

func (node *plotCurrentAV) legacyMeshStateReceiver() (CurrentAVReference, error) {
	if node.geometry == nil {
		return CurrentAVReference{}, unsupportedCurrent("legacy Mesh state tail lacks its physical B4 storage")
	}
	data := node.geometry.data
	if err := data.live(); err != nil {
		return CurrentAVReference{}, err
	}
	if data.legacyParticles == nil || data.legacyParticles.meshes == nil {
		return CurrentAVReference{}, unsupportedCurrent("legacy Mesh state tail lacks the derived Data+5C allocation")
	}
	member := &data.legacyParticles.meshes.node
	if member.pendingRetain {
		return CurrentAVReference{}, unsupportedCurrent("legacy Mesh state tail reached an unfinished +5C store")
	}
	if member.value.av == nil {
		return CurrentAVReference{}, unsupportedCurrent("legacy Mesh state virtual reached NULL or non-AV +5C")
	}
	return CurrentAVReference{node: member.value.av}, nil
}

func (d *CurrentGeometryData) meshCall(operation string, index uint16) (*currentLegacyParticleMeshes, *currentLegacyParticleMeshCall, error) {
	if err := d.live(); err != nil {
		return nil, nil, err
	}
	if d.legacyParticles == nil || d.legacyParticles.meshes == nil || !d.legacyParticles.meshes.dirtyKnown {
		return nil, nil, unsupportedCurrent("legacy MeshData operation requires its constructed derived allocation")
	}
	m := d.legacyParticles.meshes
	if m.call != nil {
		return nil, nil, unsupportedCurrent("legacy MeshData cannot replay interrupted %s/%s", m.call.operation, m.call.phase)
	}
	f := &currentLegacyParticleMeshCall{operation: operation, phase: "node", index: index}
	m.call = f
	return m, f, nil
}

func (d *CurrentGeometryData) setLegacyParticleMeshAt(index uint16, incoming CurrentAVReference) error {
	m, f, err := d.meshCall("set-at", index)
	if err != nil {
		return err
	}
	node, err := m.physicalNode()
	if err != nil {
		return err
	}
	f.phase = "node-v84"
	f.output, err = (CurrentAVReference{node: node}).SetChildAt(index, incoming)
	if err != nil {
		return err
	}
	f.phase = "returned-output-release"
	if !f.output.IsNull() {
		if err := f.output.Release(); err != nil {
			return err
		}
	}
	f.output = CurrentAVReference{}
	m.dirty = true
	m.call = nil
	return nil
}

func (d *CurrentGeometryData) setLegacyParticleMeshesActive(active uint16) error {
	m, f, err := d.meshCall("set-active", active)
	if err != nil {
		return err
	}
	p := d.legacyParticles
	for index := uint32(active); uint16(index) < p.active; index++ {
		f.index, f.phase = uint16(index), "node"
		node, err := m.physicalNode()
		if err != nil {
			return err
		}
		f.phase = "node-v80"
		f.output, err = detachCurrentPlainNodeChildAt(node, uint16(index))
		if err != nil {
			return err
		}
		f.phase = "returned-output-release"
		if !f.output.IsNull() {
			if err := f.output.Release(); err != nil {
				return err
			}
		}
		f.output = CurrentAVReference{}
	}
	p.active = min(active, d.value.VertexCount)
	m.call = nil
	return nil
}

func (r *nifRecordReader) readLegacyParticleMeshesData() error {
	if !currentLegacyParticleVersion(r.version) {
		return unsupportedCurrent("legacy MeshData Load requires its physical layout")
	}
	if err := r.readOldParticlesData("NiParticleMeshesData"); err != nil {
		return err
	}
	var entry *currentSourceRecord
	if r.sourceStream != nil {
		entry = &r.sourceStream.records[r.sourceRecord]
		entry.geometryData.current.loaded = false
		entry.geometryData.legacyParticles.loadPhase = "mesh-node-reference"
	}
	ref, err := r.referenceValue("particle-mesh-node")
	if err != nil {
		return err
	}
	if entry != nil {
		entry.meshNodeRef, entry.meshNodeRead = ref, true
		entry.geometryData.legacyParticles.loadPhase = "loaded"
		entry.geometryData.current.loaded = true
	}
	return nil
}

func (s *currentSourceStream) linkLegacyParticleMeshesData(record int) error {
	if err := s.linkGeometryData(record); err != nil {
		return err
	}
	e := &s.records[record]
	e.linked = false
	if !e.meshNodeRead || e.geometryData.legacyParticles == nil || e.geometryData.legacyParticles.meshes == nil {
		return unsupportedCurrent("legacy MeshData Link lacks its actual deferred member")
	}
	value, err := s.sourceRootReference(record, e.meshNodeRef)
	if err != nil {
		return err
	}
	if err := e.geometryData.legacyParticles.meshes.node.Set(value); err != nil {
		return err
	}
	e.linked = true
	return nil
}

func (m *currentLegacyParticleMeshes) publishNativeNode(tree *CurrentTree) error {
	node, err := m.physicalNode()
	if err != nil {
		return err
	}
	if tree == nil || node.origin != nil || node.source != -1 || node.parent != -1 || node.effectLifetime.namespace != nil {
		return unsupportedCurrent("legacy MeshData native Node publication requires its fresh physical constructor")
	}
	node.effectLifetime.namespace = tree
	tree.nodes = append(tree.nodes, node)
	return nil
}
