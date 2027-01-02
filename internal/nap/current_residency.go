// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/lsystem"
	"errors"
	"reflect"
)

type GeometryResident interface {
	GeometryReady() bool
}

type GeometryResidencyBackend interface {
	QueueGeometry(data *CurrentGeometryData) (resident GeometryResident, queued bool, err error)
	FlushGeometry() error
}

type geometryUse struct {
	static, skin bool
	software     bool
}

type geometryUsers struct {
	meshes  map[*CurrentGeometryData]*geometryUse
	weights map[*currentSkinData][]*CurrentGeometryData
}

func (i *CurrentImport) walkGeometry(visit func(int) error) error {
	var walk func(int) error
	walk = func(id int) error {
		n := i.tree.nodes[id]
		if n.shape != nil {
			if err := visit(id); err != nil {
				return err
			}
		}
		for _, child := range n.children {
			if child >= 0 {
				if err := walk(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(i.root)
}

func (i *CurrentImport) geometryUsers() geometryUsers {
	var users geometryUsers
	if len(i.tree.skins) != 0 {
		users.meshes = make(map[*CurrentGeometryData]*geometryUse)
		users.weights = make(map[*currentSkinData][]*CurrentGeometryData)
	}

	i.walkGeometry(func(id int) error {
		n := i.tree.nodes[id]
		d := n.shape.currentData

		if d != nil && n.skin == nil && !d.flatTopology {
			state := n.unitProperties
			if state == nil || !state.prepared {
				d.flatTopology = true
			} else {
				flat, err := currentFlatShade(state.reached(unitShade))
				d.flatTopology = flat || err != nil
			}
		}
		if users.meshes == nil {
			return nil
		}
		use := users.meshes[d]
		if use == nil {
			use = &geometryUse{}
			users.meshes[d] = use
		}
		if n.skin == nil {
			use.static = true
		} else {
			use.skin = true
			if state := i.tree.skins[n.skin]; state != nil {

				if state.partition == nil || n.shader == nil || n.shader.descriptor {
					use.software = true
				}
				if state.data != nil {
					users.weights[state.data] = append(users.weights[state.data], d)
				}
			}
		}
		return nil
	})
	return users
}

func (i *CurrentImport) ResideGeometry(backend GeometryResidencyBackend) error {
	if i == nil || i.tree == nil || backend == nil {
		return errors.New("cold SOURCE residency requires its actual renderer owner")
	}
	users := i.geometryUsers()
	split, err := i.splitMixedGeometry(users)
	if err != nil {
		return err
	}
	if split {
		users = i.geometryUsers()
	}
	return i.walkGeometry(func(id int) error {
		n := i.tree.nodes[id]
		d := n.shape.currentData
		if d == nil {
			return unsupportedCurrent("cold SOURCE geometry AV %d has no physical Data", id)
		}
		if !d.markStaticGeometryConsistency() {
			return nil
		}
		if n.skin != nil {
			return i.resideSkinGeometry(id, backend, &users)
		}
		return resideStaticGeometry(d, backend)
	})
}

func (i *CurrentImport) splitMixedGeometry(users geometryUsers) (bool, error) {
	var owners map[*CurrentGeometryData]*CurrentGeometryData
	err := i.walkGeometry(func(id int) error {
		n := i.tree.nodes[id]
		d := n.shape.currentData
		u := users.meshes[d]
		if d == nil || n.skin == nil || u == nil || !u.static {
			return nil
		}
		own := owners[d]
		if own == nil {
			var err error
			if own, err = d.skinOwner(); err != nil {
				return err
			}
			if owners == nil {
				owners = make(map[*CurrentGeometryData]*CurrentGeometryData)
			}
			owners[d] = own
		}
		if n.geometry == nil {
			n.shape.currentData = own
			return nil
		}
		return setCurrentGeometryData(n, own, false)
	})
	return len(owners) != 0, err
}

func (d *CurrentGeometryData) skinOwner() (*CurrentGeometryData, error) {
	if d.private || d.source == nil || d.value == nil || d.ModifiedStreams() || d.Resident() != nil {
		return nil, unsupportedCurrent("mixed static and Skin geometry requires its unmodified source streams")
	}
	value := *d.value
	own := &CurrentGeometryData{allocation: &CurrentGeometryAllocation{}, source: d.source, sourceRecord: d.sourceRecord,
		value: &value, projection: d.projection, boundsUnknown: d.boundsUnknown}
	if p := d.stripPoints; p != nil {
		own.stripPoints = &CurrentStripPoints{words: p.words, initialized: p.initialized}
	}
	if from := d.current; from != nil {
		if err := d.live(); err != nil {
			return nil, err
		}
		own.current = &currentGeometryDataLifetime{kind: from.kind, phase: from.phase, issuer: from.issuer, assets: from.assets,
			loaded: from.loaded, legacyGroupLoaded: from.legacyGroupLoaded, additionalRead: from.additionalRead,
			buffers: from.buffers, matchGroups: from.matchGroups, matchLoaded: from.matchLoaded,
			stripCount: from.stripCount, stripLengthsKnown: from.stripLengthsKnown,
			normalStride: from.normalStride, uvStride: from.uvStride,
			verticesKnown: from.verticesKnown, normalsKnown: from.normalsKnown, colorsKnown: from.colorsKnown, uvKnown: from.uvKnown,
			boundsWords: from.boundsWords}
		own.issueStreamID()
	}
	return own, nil
}

func resideStaticGeometry(d *CurrentGeometryData, backend GeometryResidencyBackend) error {
	if d.private || d.source == nil {
		return unsupportedCurrent("cold SOURCE residency requires immutable source streams")
	}
	resident, queued, err := backend.QueueGeometry(d)
	if err != nil {
		return err
	}
	if resident == nil {
		return errors.New("renderer residency returned no actual resource")
	}
	if err := d.storeSourceType1Residency(resident); err != nil {
		return err
	}
	if err := backend.FlushGeometry(); err != nil {
		return err
	}
	if !resident.GeometryReady() {
		return errors.New("renderer residency queue has not completed")
	}
	if queued {

		if d.acknowledgeStaticGeometryConsistency() {
			d.releaseGeometryCPU(true)
		}
	}
	return nil
}

func (d *CurrentGeometryData) storeSourceType1Residency(resident GeometryResident) error {
	d.lockRendererData()
	defer d.unlockRendererData()
	borrow := CurrentGeometryDataDrawBorrow{data: d}
	if err := borrow.Admit(); err != nil {
		return err
	}
	if d.resident == nil {
		return borrow.attachType1RendererDataLocked(resident)
	}
	if !d.current.rendererType1 || resident == nil ||
		!reflect.ValueOf(resident).Comparable() || d.resident != resident {
		return unsupportedCurrent("cold SOURCE residency did not reuse its actual Type1 Data+3C descriptor")
	}
	return nil
}

func (d *CurrentGeometryData) markStaticGeometryConsistency() bool {
	d.lockRendererData()
	defer d.unlockRendererData()
	if d.value.ConsistencyType&0xf000 == 0x8000 {
		return false
	}
	d.value.ConsistencyType = d.value.ConsistencyType&0x0fff | 0x4000
	return true
}

func (d *CurrentGeometryData) acknowledgeStaticGeometryConsistency() bool {
	d.lockRendererData()
	defer d.unlockRendererData()
	if d.value.ConsistencyType&0xf000 != 0x4000 {
		return false
	}
	d.value.ConsistencyType = 0x4000
	return true
}

func (d *CurrentGeometryData) releaseGeometryCPU(static bool) {
	d.releaseGeometryCPUStreams()
	if static {
		d.releaseGeometryCPUTopology()
	}
}

func (d *CurrentGeometryData) releaseGeometryCPUStreams() {
	v := d.value

	count := int(v.VertexCount)
	if v.KeepFlags&1 == 0 {
		if count > 0 && len(v.Vertices) == count {
			d.releasedInputs |= 1 << 0
		}
		v.Vertices = nil
		v.HasVertices = false
	} else if len(v.Vertices) != 0 {

		vertices := make([][3]float32, len(v.Vertices))
		for i, p := range v.Vertices {
			vertices[i] = [3]float32{p.X, p.Y, p.Z}
		}
		bound := lsystem.FitSceneVertexBound(vertices)
		v.Bounds = NIFBoundingSphere{Center: NIFVec3{bound.Center[0], bound.Center[1], bound.Center[2]}, Radius: bound.Radius}
		d.boundsUnknown = false
	}
	if v.KeepFlags&2 == 0 {
		if count > 0 && len(v.Normals) == count {
			d.releasedInputs |= 1 << 3
		}
		v.Normals, v.Tangents, v.Bitangents = nil, nil, nil
		v.HasNormals = false
	}
	if v.KeepFlags&4 == 0 {
		v.VertexColors = nil
		v.HasVertexColors = false
	}
	if v.KeepFlags&8 == 0 {
		for uv, values := range v.UVSets {
			if uv < 8 && count > 0 && len(values) == count {
				d.releasedInputs |= 1 << (5 + uv)
			}
		}
		v.UVSets = nil
		v.DataFlags &^= 0x3f
	}
}

func (d *CurrentGeometryData) releaseGeometryCPUTopology() {
	v := d.value
	if v.KeepFlags&0x10 == 0 {
		v.TriangleIndices = nil
		v.HasTriangles = false
		v.TrianglePointCount = uint32(v.TriangleCount) * 3

		if v.SourceStrips != nil {
			d.stripPoints.retire()
			d.stripPoints = nil
			strips := *v.SourceStrips
			strips.points = nil
			strips.Strips = nil
			v.SourceStrips = &strips
		}
	}
}
