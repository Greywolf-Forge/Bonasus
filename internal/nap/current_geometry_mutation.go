// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

type currentGeometryStreams uint8

const (
	currentGeometryVertices currentGeometryStreams = 1 << iota
	currentGeometryNormals
	currentGeometryTangents
	currentGeometryBitangents
	currentGeometryColors
	currentGeometryUV
	currentGeometryConnections
)

func (d *CurrentGeometryData) OrKeepFlags(mask uint8) { d.value.KeepFlags |= mask }

func (d *CurrentGeometryData) orConsistency(mask uint16) { d.maskConsistency(0xffff, mask) }

func (d *CurrentGeometryData) consistency() uint16 {
	d.lockRendererData()
	value := d.value.ConsistencyType
	d.unlockRendererData()
	return value
}

func (d *CurrentGeometryData) maskConsistency(keep, set uint16) {
	d.lockRendererData()
	d.value.ConsistencyType = d.value.ConsistencyType&keep | set
	d.unlockRendererData()
}

func (d *CurrentGeometryData) ModifiedStreams() bool { return d != nil && d.modified != 0 }

func (d *CurrentGeometryData) writeVertices(visit func([]NIFVec3) error) error {
	if d == nil || d.value == nil {
		return errors.New("vertex write requires physical CURRENT GeometryData")
	}
	return d.writeGeometryVectors(&d.value.Vertices, currentGeometryVertices, "vertices", visit)
}

func (d *CurrentGeometryData) writeNormals(visit func([]NIFVec3) error) error {
	if d == nil || d.value == nil {
		return errors.New("normal write requires physical CURRENT GeometryData")
	}
	return d.writeGeometryVectors(&d.value.Normals, currentGeometryNormals, "normals", visit)
}

func (d *CurrentGeometryData) uvSetAvailable(set uint16) (bool, error) {
	if d != nil && d.snapshot {

		if d.value == nil || d.current != nil {
			return false, unsupportedCurrent("CURRENT UV requires its copied GeometryData header")
		}
		return set < d.value.DataFlags&0x3f, nil
	}
	if err := d.live(); err != nil {
		return false, err
	}
	if d.value == nil || !d.current.loaded {
		return false, unsupportedCurrent("CURRENT UV requires its loaded physical GeometryData header")
	}
	return set < d.value.DataFlags&0x3f, nil
}

func (d *CurrentGeometryData) writeUVSet(set uint16, visit func([]NIFVec2) error) error {
	available, err := d.uvSetAvailable(set)
	if err != nil {
		return err
	}
	if !available {
		return unsupportedCurrent("CURRENT UV selected set is unavailable at the reached storage visit")
	}
	if visit == nil {
		return errors.New("CURRENT UV storage visit has no reached operator")
	}
	count := int(d.value.VertexCount)
	if count == 0 {

		return visit(nil)
	}
	if int(set) >= len(d.value.UVSets) || len(d.value.UVSets[set]) < count {
		return unsupportedCurrent("CURRENT UV set %d is absent or shorter than its physical vertex count", set)
	}
	if !d.private && d.modified&currentGeometryUV == 0 {
		d.value.UVSets = cloneGeometrySlices(d.value.UVSets)
	}

	d.modified |= currentGeometryUV
	return visit(d.value.UVSets[set][:count])
}

func (d *CurrentGeometryData) writeGeometryVectors(storage *[]NIFVec3, kind currentGeometryStreams, name string, visit func([]NIFVec3) error) error {
	if visit == nil {
		return errors.New("CURRENT geometry write has no reached operator")
	}
	count := int(d.value.VertexCount)
	if len(*storage) < count {
		return unsupportedCurrent("CURRENT GeometryData %s are absent or shorter than its physical vertex count", name)
	}
	if count != 0 {
		if !d.private && d.modified&kind == 0 {
			*storage = slices.Clone(*storage)
		}

		d.morphApplied = false
		d.modified |= kind
	}
	return visit((*storage)[:count])
}

func (d *CurrentGeometryData) writeNormalSpace(visit func([]NIFVec3) error) error {
	if d == nil || d.value == nil {
		return errors.New("normal-space clear requires physical CURRENT GeometryData")
	}
	if visit == nil {
		return errors.New("normal-space clear has no reached reconstruction")
	}
	var normals []NIFVec3
	if err := d.writeGeometryVectors(&d.value.Normals, currentGeometryNormals, "normals", func(values []NIFVec3) error {
		clear(values)
		normals = values
		return nil
	}); err != nil {
		return err
	}
	if d.value.DataFlags&0xf000 != 0 {
		if err := d.writeGeometryVectors(&d.value.Tangents, currentGeometryTangents, "tangents", func(values []NIFVec3) error { clear(values); return nil }); err != nil {
			return err
		}
		if err := d.writeGeometryVectors(&d.value.Bitangents, currentGeometryBitangents, "bitangents", func(values []NIFVec3) error { clear(values); return nil }); err != nil {
			return err
		}
	}
	return visit(normals)
}
