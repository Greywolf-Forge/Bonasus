// SPDX-License-Identifier: MIT

package nap

import (
	"fmt"
	"math"
)

type NIFVec2 struct {
	X float32
	Y float32
}

type NIFVec3 struct {
	X float32
	Y float32
	Z float32
}

type NIFVec4 struct {
	X float32
	Y float32
	Z float32
	W float32
}

type NIFBoundingSphere struct {
	Center NIFVec3
	Radius float32
}

type NIFGeometryDataRaw struct {
	GroupID                uint32
	VertexCount            uint16
	KeepFlags              uint8
	CompressFlags          uint8
	HasVertices            bool
	Vertices               []NIFVec3
	DataFlags              uint16
	HasNormals             bool
	Normals                []NIFVec3
	Tangents               []NIFVec3
	Bitangents             []NIFVec3
	Bounds                 NIFBoundingSphere
	HasVertexColors        bool
	VertexColors           []NIFVec4
	UVSets                 [][]NIFVec2
	ConsistencyType        uint16
	AdditionalGeometryData int32
}

type StripTopology struct {
	points        []uint16
	TriangleCount uint16
	Lengths       []uint16
	Strips        [][]uint16
}
type NIFTriShapeDataRaw struct {
	SourceStrips *StripTopology `json:"-"`
	RecordIndex  uint32
	NIFGeometryDataRaw
	TriangleCount      uint16
	TrianglePointCount uint32
	HasTriangles       bool
	TriangleIndices    []uint16
	MatchGroups        [][]uint16
}

type NIFTriStripsDataRaw struct {
	RecordIndex uint32
	NIFGeometryDataRaw
	TriangleCount uint16
	StripLengths  []uint16
	HasStrips     bool
	Strips        [][]uint16
}

func DecodeNIFTriShapeDataRaw(
	data []byte,
	header NIFContainerHeader,
	record NIFRecordRange,
) (NIFTriShapeDataRaw, error) {
	cursor, err := nifGeometryRecordCursor(data, header, record, "NiTriShapeData")
	if err != nil {
		return NIFTriShapeDataRaw{}, err
	}
	geometry, err := decodeNIFGeometryDataRaw(&cursor, header)
	if err != nil {
		return NIFTriShapeDataRaw{}, err
	}
	raw := NIFTriShapeDataRaw{
		RecordIndex:        record.Index,
		NIFGeometryDataRaw: geometry,
	}
	if raw.TriangleCount, err = cursor.u16(); err != nil {
		return NIFTriShapeDataRaw{}, fmt.Errorf("triangle count: %w", err)
	}
	if raw.TrianglePointCount, err = cursor.u32(); err != nil {
		return NIFTriShapeDataRaw{}, fmt.Errorf("triangle point count: %w", err)
	}
	raw.HasTriangles = true
	if header.VersionCode >= 0x0a010000 {
		if raw.HasTriangles, err = readNIFFlag(&cursor, "triangle data present"); err != nil {
			return NIFTriShapeDataRaw{}, err
		}
	}
	if raw.HasTriangles {
		raw.TriangleIndices, err = readNIFU16Slice(
			&cursor,
			int(raw.TrianglePointCount),
			"triangle indices",
		)
		if err != nil {
			return NIFTriShapeDataRaw{}, err
		}
	} else if raw.TrianglePointCount != 0 {
		return NIFTriShapeDataRaw{}, fmt.Errorf(
			"triangle data absent with nonzero triangle point count %d",
			raw.TrianglePointCount,
		)
	}

	matchGroupCount, err := cursor.u16()
	if err != nil {
		return NIFTriShapeDataRaw{}, fmt.Errorf("match group count: %w", err)
	}
	if uint64(matchGroupCount)*2 > uint64(cursor.remaining()) {
		return NIFTriShapeDataRaw{}, fmt.Errorf("truncated NIF match groups")
	}
	raw.MatchGroups = make([][]uint16, int(matchGroupCount))
	for groupIndex := range raw.MatchGroups {
		count, err := cursor.u16()
		if err != nil {
			return NIFTriShapeDataRaw{}, fmt.Errorf("match group %d count: %w", groupIndex, err)
		}
		raw.MatchGroups[groupIndex], err = readNIFU16Slice(
			&cursor,
			int(count),
			fmt.Sprintf("match group %d", groupIndex),
		)
		if err != nil {
			return NIFTriShapeDataRaw{}, err
		}
	}
	if cursor.remaining() != 0 {
		return NIFTriShapeDataRaw{}, fmt.Errorf(
			"NiTriShapeData record %d left %d unconsumed bytes",
			record.Index,
			cursor.remaining(),
		)
	}
	return raw, nil
}

func DecodeNIFTriStripsDataRaw(
	data []byte,
	header NIFContainerHeader,
	record NIFRecordRange,
) (NIFTriStripsDataRaw, error) {
	cursor, err := nifGeometryRecordCursor(data, header, record, "NiTriStripsData")
	if err != nil {
		return NIFTriStripsDataRaw{}, err
	}
	geometry, err := decodeNIFGeometryDataRaw(&cursor, header)
	if err != nil {
		return NIFTriStripsDataRaw{}, err
	}
	raw := NIFTriStripsDataRaw{
		RecordIndex:        record.Index,
		NIFGeometryDataRaw: geometry,
	}
	if raw.TriangleCount, err = cursor.u16(); err != nil {
		return NIFTriStripsDataRaw{}, fmt.Errorf("triangle count: %w", err)
	}
	stripCount, err := cursor.u16()
	if err != nil {
		return NIFTriStripsDataRaw{}, fmt.Errorf("strip count: %w", err)
	}
	raw.StripLengths, err = readNIFU16Slice(&cursor, int(stripCount), "strip lengths")
	if err != nil {
		return NIFTriStripsDataRaw{}, err
	}
	raw.HasStrips = stripCount != 0
	if stripCount != 0 && header.VersionCode >= 0x0a000111 {
		if raw.HasStrips, err = readNIFFlag(&cursor, "strip index data present"); err != nil {
			return NIFTriStripsDataRaw{}, err
		}
	}
	raw.Strips = make([][]uint16, int(stripCount))
	if raw.HasStrips {
		points := int(uint16(raw.TriangleCount + stripCount*2))
		indices, err := readNIFU16Slice(&cursor, points, "strip point buffer")
		if err != nil {
			return NIFTriStripsDataRaw{}, err
		}
		at := 0
		for stripIndex, length := range raw.StripLengths {
			if int(length) > len(indices)-at {
				return NIFTriStripsDataRaw{}, fmt.Errorf("strip %d exceeds physical WORD point buffer", stripIndex)
			}
			raw.Strips[stripIndex] = indices[at : at+int(length)]
			at += int(length)
		}
		if at != len(indices) {
			return NIFTriStripsDataRaw{}, fmt.Errorf("strip lengths do not cover physical WORD point buffer")
		}
	}
	if cursor.remaining() != 0 {
		return NIFTriStripsDataRaw{}, fmt.Errorf(
			"NiTriStripsData record %d left %d unconsumed bytes",
			record.Index,
			cursor.remaining(),
		)
	}
	return raw, nil
}

func nifGeometryRecordCursor(
	data []byte,
	header NIFContainerHeader,
	record NIFRecordRange,
	wantType string,
) (nifPayload, error) {
	if _, ok := admittedNIFContainerProfiles[header.VersionCode]; !ok {
		return nifPayload{}, fmt.Errorf("NIF %s geometry for version %s is unavailable", wantType, header.Version)
	}
	if record.Type != wantType {
		return nifPayload{}, fmt.Errorf(
			"record %d type %s is not %s",
			record.Index,
			record.Type,
			wantType,
		)
	}
	if record.End <= record.Start || uint64(record.End) > uint64(len(data)) {
		return nifPayload{}, fmt.Errorf(
			"record %d has invalid range [%d,%d) for file size %d",
			record.Index,
			record.Start,
			record.End,
			len(data),
		)
	}
	return nifPayload{data: data[record.Start:record.End]}, nil
}

func decodeNIFGeometryDataRaw(
	cursor *nifPayload,
	header NIFContainerHeader,
	receivers ...*CurrentGeometryData,
) (NIFGeometryDataRaw, error) {
	var physical *CurrentGeometryData
	if len(receivers) != 0 {
		physical = receivers[0]
	}
	return decodeNIFGeometryDataRawInto(cursor, header, physical, nil)
}

func decodeNIFGeometryDataRawInto(cursor *nifPayload, header NIFContainerHeader, physical *CurrentGeometryData, particle *CurrentParticleDataReference) (NIFGeometryDataRaw, error) {
	raw := new(NIFGeometryDataRaw)
	if physical != nil {
		if err := physical.live(); err != nil {
			return NIFGeometryDataRaw{}, err
		}
		legacyBase := currentGeometryHasInheritedGroup(header.VersionCode) && physical.current.legacyGroupLoaded

		constructorBase := header.VersionCode >= 0x04010000 && header.VersionCode < 0x05000006
		if header.VersionCode < 0x0a010072 && !legacyBase && !constructorBase {
			return NIFGeometryDataRaw{}, unsupportedCurrent("SOURCE GeometryData legacy base/memory-group Load is not yet qualified")
		}
		raw = &physical.value.NIFGeometryDataRaw
	}
	flag := func(label string) (bool, error) {
		if physical == nil {
			return readNIFFlag(cursor, label)
		}
		value, err := cursor.u8()
		return value != 0, err
	}
	buffer := func(mask uint16) {
		if physical != nil {
			physical.current.buffers |= mask
		}
	}
	var verticesKnown, normalsKnown *int
	if physical != nil {
		verticesKnown, normalsKnown = &physical.current.verticesKnown, &physical.current.normalsKnown
	}
	vec3s := func(count int, label string, known *int) ([]NIFVec3, error) {
		if physical == nil {
			return readNIFVec3Slice(cursor, count, label)
		}
		values := make([]NIFVec3, count)
		for j := range values {
			for _, dst := range []*float32{&values[j].X, &values[j].Y, &values[j].Z} {
				v, err := readNIFFloat32(cursor)
				if err != nil {
					return values, err
				}
				*dst = v
				*known += 1
			}
		}
		return values, nil
	}
	var err error
	if header.VersionCode >= 0x0a010072 {
		if raw.GroupID, err = cursor.u32(); err != nil {
			return NIFGeometryDataRaw{}, fmt.Errorf("group id: %w", err)
		}
	}
	if physical != nil && raw.GroupID != 0 {

		return *raw, unsupportedCurrent("SOURCE GeometryData requires memory-group slot %d", raw.GroupID)
	}
	if raw.VertexCount, err = cursor.u16(); err != nil {
		return NIFGeometryDataRaw{}, fmt.Errorf("vertex count: %w", err)
	}
	if particle != nil {

		if err := particle.storeMaximum(raw.VertexCount); err != nil {
			return NIFGeometryDataRaw{}, err
		}
	}
	if header.VersionCode >= 0x0a000110 {
		if raw.KeepFlags, err = cursor.u8(); err != nil {
			return NIFGeometryDataRaw{}, fmt.Errorf("keep flags: %w", err)
		}
		if raw.CompressFlags, err = cursor.u8(); err != nil {
			return NIFGeometryDataRaw{}, fmt.Errorf("compress flags: %w", err)
		}
	}
	if raw.HasVertices, err = flag("vertices present"); err != nil {
		return NIFGeometryDataRaw{}, err
	}
	if raw.HasVertices {
		buffer(geometryVertices)
		if physical != nil {
			physical.current.verticesKnown = 0
		}
		raw.Vertices, err = vec3s(int(raw.VertexCount), "vertices", verticesKnown)
		if err != nil {
			return NIFGeometryDataRaw{}, err
		}
	}

	if header.VersionCode >= 0x0a000100 {
		if raw.DataFlags, err = cursor.u16(); err != nil {
			return NIFGeometryDataRaw{}, fmt.Errorf("data flags: %w", err)
		}
	}
	if raw.HasNormals, err = flag("normals present"); err != nil {
		return NIFGeometryDataRaw{}, err
	}
	if raw.HasNormals {
		buffer(geometryNormals)
		if physical != nil {
			physical.current.normalStride = int(raw.VertexCount)
			physical.current.normalsKnown = 0
		}
		raw.Normals, err = vec3s(int(raw.VertexCount), "normals", normalsKnown)
		if err != nil {
			return NIFGeometryDataRaw{}, err
		}

		if header.VersionCode >= 0x0a000002 && raw.DataFlags&0xf000 != 0 {
			raw.Tangents, err = vec3s(int(raw.VertexCount), "tangents", normalsKnown)
			if err != nil {
				return NIFGeometryDataRaw{}, err
			}
			raw.Bitangents, err = vec3s(int(raw.VertexCount), "bitangents", normalsKnown)
			if err != nil {
				return NIFGeometryDataRaw{}, err
			}
		}
	}

	if physical == nil {
		if raw.Bounds.Center, err = readNIFVec3(cursor); err != nil {
			return NIFGeometryDataRaw{}, fmt.Errorf("bounding-sphere center: %w", err)
		}
		if raw.Bounds.Radius, err = readNIFFloat32(cursor); err != nil {
			return NIFGeometryDataRaw{}, fmt.Errorf("bounding-sphere radius: %w", err)
		}
	} else {

		for i, dst := range []*float32{&raw.Bounds.Center.X, &raw.Bounds.Center.Y, &raw.Bounds.Center.Z, &raw.Bounds.Radius} {
			value, readErr := readNIFFloat32(cursor)
			if readErr != nil {
				return *raw, fmt.Errorf("bounding-sphere word %d: %w", i, readErr)
			}
			*dst = value
			physical.current.boundsWords = uint8(i + 1)
		}
		physical.boundsUnknown = false
	}
	if raw.HasVertexColors, err = flag("vertex colors present"); err != nil {
		return NIFGeometryDataRaw{}, err
	}
	if raw.HasVertexColors {
		buffer(geometryColors)
		if physical == nil {
			raw.VertexColors, err = readNIFVec4Slice(cursor, int(raw.VertexCount), "vertex colors")
		} else {
			raw.VertexColors = make([]NIFVec4, int(raw.VertexCount))
			physical.current.colorsKnown = 0
			for j := range raw.VertexColors {
				for _, dst := range []*float32{&raw.VertexColors[j].X, &raw.VertexColors[j].Y, &raw.VertexColors[j].Z, &raw.VertexColors[j].W} {
					if err != nil {
						break
					}
					var value float32
					value, err = readNIFFloat32(cursor)
					if err == nil {
						*dst = value
						physical.current.colorsKnown++
					}
				}
			}
		}
		if err != nil {
			return NIFGeometryDataRaw{}, err
		}
	}

	if header.VersionCode < 0x0a000100 {
		wireFlags, err := cursor.u16()
		if err != nil {
			return *raw, err
		}
		if physical != nil && header.VersionCode < 0x0500000a {

			raw.DataFlags = raw.DataFlags&^0x003f | wireFlags&0x003f
		} else {
			raw.DataFlags = wireFlags
		}
	}
	uvSetCount := int(raw.DataFlags & 0x003f)
	raw.UVSets = make([][]NIFVec2, uvSetCount)
	if physical != nil {
		physical.current.uvStride, physical.current.uvKnown = int(raw.VertexCount), 0
	}
	if uvSetCount != 0 {
		buffer(geometryUV)
	}
	for setIndex := 0; setIndex < uvSetCount; setIndex++ {
		if physical == nil {
			raw.UVSets[setIndex], err = readNIFVec2Slice(cursor, int(raw.VertexCount), fmt.Sprintf("UV set %d", setIndex))
		} else {
			raw.UVSets[setIndex] = make([]NIFVec2, int(raw.VertexCount))
			for j := range raw.UVSets[setIndex] {
				for _, dst := range []*float32{&raw.UVSets[setIndex][j].X, &raw.UVSets[setIndex][j].Y} {
					if err != nil {
						break
					}
					var value float32
					value, err = readNIFFloat32(cursor)
					if err == nil {
						*dst = value
						physical.current.uvKnown++
					}
				}
			}
		}
		if err != nil {
			return NIFGeometryDataRaw{}, err
		}
	}
	if header.VersionCode >= 0x0a000100 {
		if raw.ConsistencyType, err = cursor.u16(); err != nil {
			return NIFGeometryDataRaw{}, fmt.Errorf("consistency type: %w", err)
		}
		if particle != nil {

			if err := particle.MaskConsistency(0, raw.ConsistencyType); err != nil {
				return NIFGeometryDataRaw{}, err
			}
		}
	}
	raw.AdditionalGeometryData = -1
	if header.VersionCode >= 0x14000004 {
		if raw.AdditionalGeometryData, err = cursor.i32(); err != nil {
			return NIFGeometryDataRaw{}, fmt.Errorf("additional geometry data ref: %w", err)
		}
	}
	if raw.AdditionalGeometryData < -1 ||
		raw.AdditionalGeometryData >= 0 && uint32(raw.AdditionalGeometryData) >= header.RecordCount {
		return NIFGeometryDataRaw{}, fmt.Errorf(
			"additional geometry data ref %d outside record count %d",
			raw.AdditionalGeometryData,
			header.RecordCount,
		)
	}
	if raw.HasVertices && len(raw.Vertices) != int(raw.VertexCount) {
		return NIFGeometryDataRaw{}, fmt.Errorf(
			"decoded vertex count %d != declared %d",
			len(raw.Vertices),
			raw.VertexCount,
		)
	}
	if raw.HasNormals && len(raw.Normals) != int(raw.VertexCount) {
		return NIFGeometryDataRaw{}, fmt.Errorf(
			"decoded normal count %d != declared %d",
			len(raw.Normals),
			raw.VertexCount,
		)
	}
	return *raw, nil
}

func readNIFFlag(cursor *nifPayload, label string) (bool, error) {
	value, err := cursor.u8()
	if err != nil {
		return false, fmt.Errorf("%s: %w", label, err)
	}
	if value > 1 {
		return false, fmt.Errorf("%s bool = %d", label, value)
	}
	return value != 0, nil
}

func readNIFFloat32(cursor *nifPayload) (float32, error) {
	value, err := cursor.u32()
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(value), nil
}

func readNIFVec2(cursor *nifPayload) (NIFVec2, error) {
	x, err := readNIFFloat32(cursor)
	if err != nil {
		return NIFVec2{}, err
	}
	y, err := readNIFFloat32(cursor)
	if err != nil {
		return NIFVec2{}, err
	}
	return NIFVec2{X: x, Y: y}, nil
}

func readNIFVec3(cursor *nifPayload) (NIFVec3, error) {
	x, err := readNIFFloat32(cursor)
	if err != nil {
		return NIFVec3{}, err
	}
	y, err := readNIFFloat32(cursor)
	if err != nil {
		return NIFVec3{}, err
	}
	z, err := readNIFFloat32(cursor)
	if err != nil {
		return NIFVec3{}, err
	}
	return NIFVec3{X: x, Y: y, Z: z}, nil
}

func readNIFVec4(cursor *nifPayload) (NIFVec4, error) {
	x, err := readNIFFloat32(cursor)
	if err != nil {
		return NIFVec4{}, err
	}
	y, err := readNIFFloat32(cursor)
	if err != nil {
		return NIFVec4{}, err
	}
	z, err := readNIFFloat32(cursor)
	if err != nil {
		return NIFVec4{}, err
	}
	w, err := readNIFFloat32(cursor)
	if err != nil {
		return NIFVec4{}, err
	}
	return NIFVec4{X: x, Y: y, Z: z, W: w}, nil
}

func readNIFVec2Slice(cursor *nifPayload, count int, label string) ([]NIFVec2, error) {
	if count < 0 || uint64(count)*8 > uint64(cursor.remaining()) {
		return nil, fmt.Errorf("%s count %d exceeds remaining %d bytes", label, count, cursor.remaining())
	}
	values := make([]NIFVec2, count)
	for index := range values {
		value, err := readNIFVec2(cursor)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", label, index, err)
		}
		values[index] = value
	}
	return values, nil
}

func readNIFVec3Slice(cursor *nifPayload, count int, label string) ([]NIFVec3, error) {
	if count < 0 || uint64(count)*12 > uint64(cursor.remaining()) {
		return nil, fmt.Errorf("%s count %d exceeds remaining %d bytes", label, count, cursor.remaining())
	}
	values := make([]NIFVec3, count)
	for index := range values {
		value, err := readNIFVec3(cursor)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", label, index, err)
		}
		values[index] = value
	}
	return values, nil
}

func readNIFVec4Slice(cursor *nifPayload, count int, label string) ([]NIFVec4, error) {
	if count < 0 || uint64(count)*16 > uint64(cursor.remaining()) {
		return nil, fmt.Errorf("%s count %d exceeds remaining %d bytes", label, count, cursor.remaining())
	}
	values := make([]NIFVec4, count)
	for index := range values {
		value, err := readNIFVec4(cursor)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", label, index, err)
		}
		values[index] = value
	}
	return values, nil
}

func readNIFU16Slice(cursor *nifPayload, count int, label string) ([]uint16, error) {
	if count < 0 || uint64(count)*2 > uint64(cursor.remaining()) {
		return nil, fmt.Errorf("%s count %d exceeds remaining %d bytes", label, count, cursor.remaining())
	}
	values := make([]uint16, count)
	for index := range values {
		value, err := cursor.u16()
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", label, index, err)
		}
		values[index] = value
	}
	return values, nil
}
