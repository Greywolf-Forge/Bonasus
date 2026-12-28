// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type particleMeshRef struct {
	occurrence int
	present    bool
}

type particleMeshCurrent struct {
	slots                                        *meshEmitterSlots[particleMeshGeometryRef, *particleMeshHelper]
	modifier                                     int32
	linked                                       bool
	issue                                        error
	retirePhase                                  uint8
	helperRetireStarted, helperRetirePending     bool
	helperRetireNext                             int
	geometryRetireStarted, geometryRetirePending bool
	geometryRetireNext                           int
}

func (e *ParticleInstance) meshRef(record int32) (particleMeshRef, error) {
	if record == -1 {
		return particleMeshRef{}, nil
	}
	if e.currentImport == nil {
		return particleMeshRef{}, errors.New("Mesh Link lacks its actual CURRENT import")
	}
	occurrence, err := e.currentImport.RecordOccurrence(int(record))
	if err != nil {
		return particleMeshRef{}, err
	}
	return particleMeshRef{occurrence: occurrence, present: true}, nil
}

func (e *ParticleInstance) meshGeometryRef(record int32) (particleMeshGeometryRef, error) {
	if record == -1 {
		return particleMeshGeometryRef{}, nil
	}
	if e.sourceDataView != nil {
		ref, err := e.sourceDataView.AVForRecord(int(record))
		return particleMeshGeometryRef{physical: ref}, err
	}
	if e.currentImport == nil {
		return particleMeshGeometryRef{}, errors.New("Mesh Link lacks its actual CURRENT import")
	}
	occurrence, err := e.currentImport.RecordOccurrence(int(record))
	if err != nil {
		return particleMeshGeometryRef{}, err
	}
	ref, err := e.currentImport.AVReference(occurrence)
	return particleMeshGeometryRef{physical: ref}, err
}

func (e *ParticleInstance) meshOwner(ref particleMeshGeometryRef) (*nap.CurrentTree, int, error) {
	if ref.IsNull() || e.currentImport == nil {
		return nil, -1, errors.New("Mesh reference has no retained CURRENT AV")
	}
	if ref.detached.present {
		if !ref.physical.IsNull() {
			return nil, -1, errors.New("Mesh reference mixes live and detached domains")
		}
		object, err := e.currentImport.Object(ref.detached.occurrence)
		return e.currentImport.Tree(), object, err
	}
	return ref.physical.Resolve()
}

func (e *ParticleInstance) meshObject(ref particleMeshGeometryRef) (int, error) {
	tree, object, err := e.meshOwner(ref)
	if err != nil {
		return -1, err
	}
	if tree != e.currentImport.Tree() {
		return -1, errors.New("Mesh Geometry belongs to another CURRENT namespace")
	}
	return object, nil
}

func (e *ParticleInstance) meshOccurrence(ref particleMeshGeometryRef) (int, error) {
	if ref.detached.present {
		return ref.detached.occurrence, nil
	}
	return currentOwnedParticleOccurrence(e, ref.physical)
}

func (e *ParticleInstance) meshData(ref particleMeshGeometryRef, object int) (*nap.CurrentGeometryData, error) {
	if ref.detached.present {
		return e.currentImport.Tree().GeometryData(object)
	}
	return ref.physical.PhysicalGeometryData()
}

func (e *ParticleInstance) linkCurrentMesh(r *nap.NIFRecordRange) error {
	id := int32(r.Index)
	if e.meshes[id] == nil || e.modifierLinks.physical[id].IsNull() {

		return errors.New("MeshEmitter Link requires its physical SOURCE payload")
	}
	s := e.meshes[id]
	p := r.Modifier.Mesh
	next := 0
	err := s.slots.link(uint32(len(p.Meshes)), func() (particleMeshGeometryRef, error) {
		queued := p.Meshes[next]
		next++
		return e.meshGeometryRef(queued)
	}, e.meshMemory())
	if err != nil {
		s.issue = fmt.Errorf("CURRENT Mesh modifier #%d Link: %w", id, err)
		return s.issue
	}
	s.linked = true
	return nil
}

func (e *ParticleInstance) meshMemory() meshEmitterMemory[particleMeshGeometryRef, *particleMeshHelper] {
	return meshEmitterMemory[particleMeshGeometryRef, *particleMeshHelper]{
		geometry: meshReference[particleMeshGeometryRef]{assign: func(dst *particleMeshGeometryRef, next particleMeshGeometryRef) error {
			if dst.detached.present || next.detached.present {
				return errors.New("Mesh owning assignment cannot consume a detached observation")
			}
			return particleOwnedAVRefs().put(&dst.physical, next.physical)
		}},
		helper: particleOwnedMeshHelpers(),
		newHelper: func(ref particleMeshGeometryRef) (*particleMeshHelper, error) {
			tree, object, err := e.meshOwner(ref)
			if err != nil {
				return nil, err
			}
			skin, err := tree.GeometrySkinReference(object)
			if err != nil {
				return nil, err
			}

			var partition nap.CurrentSkinPartitionReference
			if !skin.IsNull() {
				partition = skin.Partition()
			}
			return newParticleMeshHelper(partition)
		},
		keep: func(ref particleMeshGeometryRef, mask uint8) error {
			_, object, err := e.meshOwner(ref)
			if err != nil {
				return err
			}
			data, err := e.meshData(ref, object)
			if err != nil {
				return err
			}
			if data != nil {
				data.OrKeepFlags(mask)
			}
			return nil
		},
	}
}

func (e *ParticleInstance) meshGeometry(s *particleMeshCurrent, slot uint16) (*meshBirthGeometry, error) {
	if int(slot) >= len(s.slots.meshes.slots) {
		return nil, errors.New("Mesh selected a slot outside physical allocation")
	}
	ref := s.slots.meshes.slots[slot]
	if ref.IsNull() {
		return nil, nil
	}
	tree, object, err := e.meshOwner(ref)
	if err != nil {
		return nil, err
	}

	helperCount := s.slots.helpers.count
	g := &meshBirthGeometry{}
	if ref.detached.present {
		skin, err := tree.GeometrySkin(object)
		if err != nil {
			return nil, err
		}
		g.skin = skin != nil
	} else {
		skin, err := tree.GeometrySkinReference(object)
		if err != nil {
			return nil, err
		}
		g.skin = !skin.IsNull()
	}
	var helper *particleMeshHelper
	if slot < helperCount {
		if int(slot) >= len(s.slots.helpers.slots) {
			return nil, errors.New("Mesh selected a helper outside physical allocation")
		}
		helper = s.slots.helpers.slots[slot]
	}
	g.currentWorld = func() (geometry, system lsystem.DefinitionTransform, err error) {
		owner, object, lookupErr := e.meshOwner(ref)
		if lookupErr != nil {
			err = lookupErr
			return
		}
		geometry, err = owner.World(object)
		if err != nil {
			return
		}
		target, lookupErr := e.currentModifierTarget(s.modifier)
		if lookupErr != nil {
			err = lookupErr
			return
		}
		if !target.present {
			err = errors.New("Mesh World suffix has a NULL target System")
			return
		}
		system, err = e.currentImport.World(target.occurrence)
		return
	}
	if g.skin {

		g.prepareSkin = func() error { return helper.prepareSkin(ref) }
		g.skinVertex = func(b *volumeBirth, c *graphicscrt.Cursor, p *nap.NIFMeshEmitter, position, velocity *[3]float32) (bool, error) {
			return b.meshSkinVertex(c, p, ref, helper, position, velocity)
		}
		g.skinEdge = func(b *volumeBirth, c *graphicscrt.Cursor, p *nap.NIFMeshEmitter, position, velocity *[3]float32) (bool, error) {
			return b.meshSkinEdge(c, p, ref, helper, position, velocity)
		}
		g.skinFace = func(b *volumeBirth, c *graphicscrt.Cursor, p *nap.NIFMeshEmitter, position, velocity *[3]float32) (bool, error) {
			return b.meshSkinFace(c, p, ref, helper, position, velocity)
		}
		return g, nil
	}
	data, err := e.meshData(ref, object)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, errors.New("Mesh Geometry has no qualified current Data")
	}
	v := data.Value()

	g.triBased = true
	g.vertices, g.normals = v.Vertices, v.Normals
	g.vertexCount, g.triangleCount = v.VertexCount, v.TriangleCount
	g.triangle = func(index uint16) (out [3]uint16, err error) {
		if v.SourceStrips != nil {
			return out, errors.New("Mesh Strips accessor requires actual process-issued Data+0E and allocation lifetime")
		}
		for k := range out {
			i := int(index)*3 + k
			if i >= len(v.TriangleIndices) {
				return out, fmt.Errorf("Mesh TriShape index read %d outside physical stream %d", i, len(v.TriangleIndices))
			}
			out[k] = v.TriangleIndices[i]
		}
		return out, nil
	}

	return g, nil
}

func (e *ParticleInstance) cloneCurrentMeshes(out *ParticleInstance, snapshotPartition nap.CurrentSkinPartitionSnapshot) error {
	if e.meshes == nil {
		return nil
	}
	out.meshes = make(map[int32]*particleMeshCurrent, len(e.meshes))
	helpers := map[*particleMeshHelper]*particleMeshHelper{}
	for id, s := range e.meshes {
		copy := *s
		var err error
		copy.slots, err = s.slots.snapshot(func(ref particleMeshGeometryRef) (particleMeshGeometryRef, error) {
			if ref.detached.present {
				return ref, nil
			}
			occurrence, err := e.meshOccurrence(ref)
			if err != nil {
				return particleMeshGeometryRef{}, err
			}
			return particleMeshGeometryRef{detached: particleMeshRef{occurrence: occurrence, present: true}}, nil
		}, func(old *particleMeshHelper) (*particleMeshHelper, error) {
			if found := helpers[old]; found != nil {
				return found, nil
			}
			if old.partitionBuild.Pending() {
				return nil, old.partitionBuild
			}
			v := *old
			v.references, v.snapshot = 0, true
			v.partitionBuild = nil
			if !old.partition.IsNull() {
				if snapshotPartition == nil {
					return nil, errors.New("Mesh helper snapshot lacks its captured Partition mapper")
				}
				v.partition = snapshotPartition(old.partition)
				if v.partition.IsNull() {
					return nil, errors.New("Mesh helper snapshot lost its captured Partition")
				}
				if _, physical := v.partition.ReferenceCount(); physical {
					return nil, errors.New("Mesh helper snapshot mapper returned a physical Partition")
				}
			}
			helpers[old] = &v
			return &v, nil
		})
		if err != nil {
			return err
		}
		out.meshes[id] = &copy
	}
	return nil
}
