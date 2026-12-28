// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"math"
)

func currentSourceStaticTriDataPayload(d *CurrentGeometryData) (*NIFTriShapeDataRaw, error) {
	if err := d.live(); err != nil {
		return nil, err
	}
	if (d.current.kind != "NiTriShapeData" && d.current.kind != "NiTriStripsData") || d.value == nil {
		return nil, unsupportedCurrent("SOURCE GeometryData Register/Save requires physical static Shape/Strips Data")
	}
	return d.value, nil
}

func currentSourceStaticTriNullGroup(d *CurrentGeometryData) error {
	_, err := currentSourceStaticTriDataPayload(d)
	return err
}

func currentSourceStaticTriAdditional(d *CurrentGeometryData) (currentSourceRootReference, error) {
	if _, err := currentSourceStaticTriDataPayload(d); err != nil {
		return currentSourceRootReference{}, err
	}
	return currentSourceRootReference{}, nil
}

func (s *currentSourceStream) registerSaveStaticTriData(d *CurrentGeometryData) (bool, error) {
	child, err := currentSourceStaticTriAdditional(d)
	if err != nil {
		return false, err
	}
	if child.isNull() {
		return true, nil
	}
	return s.registerSaveObject(child)
}

func currentSourceGeometryFloatBytes(words, known int, at func(int) (float32, error)) ([]byte, error) {
	if words > known {
		return nil, unsupportedCurrent("SOURCE GeometryData Save reaches unknown buffer DWORD %d of %d", known, words)
	}
	raw := make([]byte, words*4)
	for i := 0; i < words; i++ {
		value, err := at(i)
		if err != nil {
			return nil, err
		}
		binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(value))
	}
	return raw, nil
}

func currentSourceGeometryVec3Word(values []NIFVec3, word int) (float32, error) {
	if word/3 >= len(values) {
		return 0, unsupportedCurrent("SOURCE GeometryData Save lost its reached vector allocation")
	}
	v := values[word/3]
	return [3]float32{v.X, v.Y, v.Z}[word%3], nil
}

func (s *currentSourceStream) saveGeometryVertices(d *CurrentGeometryData) error {
	v, err := currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	words := int(v.VertexCount) * 3
	raw, err := currentSourceGeometryFloatBytes(words, d.current.verticesKnown, func(i int) (float32, error) {
		return currentSourceGeometryVec3Word(v.Vertices, i)
	})
	if err != nil {
		return err
	}
	return s.saveBytes(raw)
}

func (s *currentSourceStream) saveGeometryNormals(d *CurrentGeometryData, count int) error {
	v, err := currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	stride := d.current.normalStride * 3
	raw, err := currentSourceGeometryFloatBytes(count*3, d.current.normalsKnown, func(i int) (float32, error) {
		if stride == 0 {
			return 0, unsupportedCurrent("SOURCE GeometryData Save lost its normal allocation layout")
		}
		planes := [3][]NIFVec3{v.Normals, v.Tangents, v.Bitangents}
		plane := i / stride
		if plane >= len(planes) {
			return 0, unsupportedCurrent("SOURCE GeometryData Save exceeds its normal allocation")
		}
		return currentSourceGeometryVec3Word(planes[plane], i%stride)
	})
	if err != nil {
		return err
	}
	return s.saveBytes(raw)
}

func (s *currentSourceStream) saveGeometryColors(d *CurrentGeometryData) error {
	v, err := currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	raw, err := currentSourceGeometryFloatBytes(int(v.VertexCount)*4, d.current.colorsKnown, func(i int) (float32, error) {
		if i/4 >= len(v.VertexColors) {
			return 0, unsupportedCurrent("SOURCE GeometryData Save lost its color allocation")
		}
		c := v.VertexColors[i/4]
		return [4]float32{c.X, c.Y, c.Z, c.W}[i%4], nil
	})
	if err != nil {
		return err
	}
	return s.saveBytes(raw)
}

func (s *currentSourceStream) saveGeometryUV(d *CurrentGeometryData) error {
	v, err := currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	words := int(v.DataFlags&0x3f) * int(v.VertexCount) * 2
	if words == 0 {
		return nil
	}
	stride := d.current.uvStride * 2
	raw, err := currentSourceGeometryFloatBytes(words, d.current.uvKnown, func(i int) (float32, error) {
		if stride == 0 || i/stride >= len(v.UVSets) {
			return 0, unsupportedCurrent("SOURCE GeometryData Save lost its UV allocation layout")
		}
		row, index := v.UVSets[i/stride], (i%stride)/2
		if index >= len(row) {
			return 0, unsupportedCurrent("SOURCE GeometryData Save lost its UV allocation")
		}
		return [2]float32{row[index].X, row[index].Y}[i%2], nil
	})
	if err != nil {
		return err
	}
	return s.saveBytes(raw)
}

func (s *currentSourceStream) saveStaticTriGeometryBase(d *CurrentGeometryData) error {
	if err := currentSourceStaticTriNullGroup(d); err != nil {
		return err
	}

	if err := s.saveU32(0); err != nil {
		return err
	}
	for field := 0; field < 3; field++ {
		v, err := currentSourceStaticTriDataPayload(d)
		if err != nil {
			return err
		}
		switch field {
		case 0:
			err = s.saveU16(v.VertexCount)
		case 1:
			err = s.saveByte(v.KeepFlags)
		case 2:
			err = s.saveByte(v.CompressFlags)
		}
		if err != nil {
			return err
		}
	}
	v, err := currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	present := byte(0)
	if v.Vertices != nil {
		present = 1
	}
	if err := s.saveByte(present); err != nil {
		return err
	}
	if present != 0 {
		if err := s.saveGeometryVertices(d); err != nil {
			return err
		}
	}
	v, err = currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	if err := s.saveU16(v.DataFlags); err != nil {
		return err
	}
	v, err = currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	normalCount := int(v.VertexCount)
	if v.DataFlags&0xf000 != 0 {
		normalCount *= 3
	}
	present = 0
	if v.Normals != nil {
		present = 1
	}
	if err := s.saveByte(present); err != nil {
		return err
	}
	if present != 0 {
		if err := s.saveGeometryNormals(d, normalCount); err != nil {
			return err
		}
	}

	for field := 0; field < 4; field++ {
		v, err := currentSourceStaticTriDataPayload(d)
		if err != nil {
			return err
		}
		if d.boundsUnknown && field >= int(d.current.boundsWords) {
			return unsupportedCurrent("SOURCE GeometryData Save reaches unknown sphere DWORD %d", field)
		}
		var value float32
		switch field {
		case 0:
			value = v.Bounds.Center.X
		case 1:
			value = v.Bounds.Center.Y
		case 2:
			value = v.Bounds.Center.Z
		case 3:
			value = v.Bounds.Radius
		}
		if err := s.saveFloat(value); err != nil {
			return err
		}
	}
	v, err = currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	present = 0
	if v.VertexColors != nil {
		present = 1
	}
	if err := s.saveByte(present); err != nil {
		return err
	}
	if present != 0 {
		if err := s.saveGeometryColors(d); err != nil {
			return err
		}
	}
	if err := s.saveGeometryUV(d); err != nil {
		return err
	}
	if _, err := currentSourceStaticTriDataPayload(d); err != nil {
		return err
	}
	if err := s.saveU16(d.consistency() & 0xf000); err != nil {
		return err
	}
	child, err := currentSourceStaticTriAdditional(d)
	if err != nil {
		return err
	}
	return s.saveLink(child)
}

func (s *currentSourceStream) saveGeometryU16Prefix(values []uint16, count uint32) error {
	if uint64(count) > uint64(len(values)) {
		return unsupportedCurrent("SOURCE GeometryData Save lost its reached WORD buffer")
	}
	raw := make([]byte, int(count)*2)
	for i, value := range values[:count] {
		binary.LittleEndian.PutUint16(raw[i*2:], value)
	}
	return s.saveBytes(raw)
}

func (s *currentSourceStream) saveTriBasedGeometryData(d *CurrentGeometryData) error {
	if err := s.saveStaticTriGeometryBase(d); err != nil {
		return err
	}
	v, err := currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	return s.saveU16(v.TriangleCount)
}

func (s *currentSourceStream) saveTriShapeData(d *CurrentGeometryData) error {
	if _, err := currentSourceStaticTriDataPayload(d); err != nil {
		return err
	}
	if d.current.kind != "NiTriShapeData" {
		return unsupportedCurrent("SOURCE TriShapeData Save requires its typed physical receiver")
	}
	if err := s.saveTriBasedGeometryData(d); err != nil {
		return err
	}
	v, err := currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	if err := s.saveU32(v.TrianglePointCount); err != nil {
		return err
	}
	v, err = currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	present := byte(0)
	if v.TriangleIndices != nil {
		present = 1
	}
	if err := s.saveByte(present); err != nil {
		return err
	}
	if present != 0 {
		v, err = currentSourceStaticTriDataPayload(d)
		if err != nil {
			return err
		}
		bytes := v.TrianglePointCount * 2
		if err := s.saveGeometryU16Prefix(v.TriangleIndices, bytes/2); err != nil {
			return err
		}
	}
	if _, err := currentSourceStaticTriDataPayload(d); err != nil {
		return err
	}
	if err := s.saveU16(d.current.matchGroups); err != nil {
		return err
	}
	for ordinal := 0; ; ordinal++ {
		v, err = currentSourceStaticTriDataPayload(d)
		if err != nil {
			return err
		}
		if ordinal >= int(d.current.matchGroups) {
			return nil
		}
		if ordinal >= int(d.current.matchLoaded) || ordinal >= len(v.MatchGroups) {
			return unsupportedCurrent("SOURCE GeometryData Save reaches unknown match descriptor %d", ordinal)
		}
		count := len(v.MatchGroups[ordinal])
		if count > math.MaxUint16 {
			return unsupportedCurrent("SOURCE GeometryData Save lacks a physical WORD match count")
		}
		if err := s.saveU16(uint16(count)); err != nil {
			return err
		}
		if count != 0 {
			v, err = currentSourceStaticTriDataPayload(d)
			if err != nil {
				return err
			}
			if ordinal >= int(d.current.matchLoaded) || ordinal >= len(v.MatchGroups) {
				return unsupportedCurrent("SOURCE GeometryData Save lost its fresh match pointer")
			}
			if err := s.saveGeometryU16Prefix(v.MatchGroups[ordinal], uint32(count)); err != nil {
				return err
			}
		}
	}
}
