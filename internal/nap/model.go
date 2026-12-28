package nap

import (
	"fmt"
	"strings"
)

type Shape struct {
	Object uint32
	Name   string
	Data   NIFTriShapeDataRaw
}
type Geometry struct {
	Header NIFContainerHeader
	Walk   NIFRecordWalk
	Shapes []Shape
}

func DecodeGeometry(data []byte) (*Geometry, error) {
	return decodeGeometry(data, false)
}

func decodeGeometry(data []byte, keepStrips bool) (*Geometry, error) {
	h, err := DecodeNIFContainerHeader(data)
	if err != nil {
		return nil, err
	}
	walk, err := WalkNIFRecords(data, h)
	if err != nil {
		return nil, err
	}
	return geometryFromWalk(data, h, walk, keepStrips)
}

func geometryFromWalk(data []byte, h NIFContainerHeader, walk NIFRecordWalk, keepStrips bool) (*Geometry, error) {
	var err error
	model := &Geometry{Header: h, Walk: walk}
	decoded := make(map[int32]NIFTriShapeDataRaw)
	for _, r := range walk.Records {
		if r.Type != "NiTriShape" && r.Type != "NiTriStrips" {
			continue
		}
		var index int32 = -1
		for _, link := range r.References {
			if link.Role == "geometry-data" {
				index = link.Value
				break
			}
		}
		if index < 0 || int64(index) >= int64(len(walk.Records)) {

			continue
		}
		geometry, ok := decoded[index]
		if !ok {
			geometry, err = decodeTriangles(data, h, walk.Records[index], keepStrips)
			if err != nil {
				return nil, err
			}
			if len(geometry.TriangleIndices) != 3*int(geometry.TriangleCount) {
				return nil, fmt.Errorf("geometry %d has inconsistent triangle topology", index)
			}
			for _, v := range geometry.TriangleIndices {
				if int(v) >= len(geometry.Vertices) {
					return nil, fmt.Errorf("geometry %d triangle references vertex %d outside %d", index, v, len(geometry.Vertices))
				}
			}
			decoded[index] = geometry
		}
		model.Shapes = append(model.Shapes, Shape{r.Index, r.Name, geometry})
	}
	return model, nil
}

func attachedAVs(records []NIFRecordRange, root int32) []bool {
	attached := make([]bool, len(records))
	if len(records) == 0 {
		return attached
	}
	pending := []int32{root}
	for len(pending) != 0 {
		at := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if at < 0 || int64(at) >= int64(len(records)) || attached[at] {
			continue
		}
		attached[at] = true
		for _, ref := range records[at].References {
			if strings.HasPrefix(ref.Role, "child[") {
				pending = append(pending, ref.Value)
			}
		}
	}
	return attached
}

func decodeTriangles(data []byte, h NIFContainerHeader, r NIFRecordRange, keepStrips bool) (NIFTriShapeDataRaw, error) {

	switch r.Type {
	case "NiTriShapeData":
		return DecodeNIFTriShapeDataRaw(data, h, r)
	case "NiTriStripsData":
	default:
		return NIFTriShapeDataRaw{}, fmt.Errorf("geometry record %d has unsupported triangle Data type %s", r.Index, r.Type)
	}
	raw, err := DecodeNIFTriStripsDataRaw(data, h, r)
	if err != nil {
		return NIFTriShapeDataRaw{}, err
	}
	out := NIFTriShapeDataRaw{RecordIndex: r.Index, NIFGeometryDataRaw: raw.NIFGeometryDataRaw, HasTriangles: raw.HasStrips}
	if keepStrips {
		out.SourceStrips = &StripTopology{TriangleCount: raw.TriangleCount, Lengths: raw.StripLengths, Strips: raw.Strips}
	}
	for _, strip := range raw.Strips {
		for i, v := range strip {
			if int(v) >= len(raw.Vertices) {
				return out, fmt.Errorf("strip references absent vertex %d", v)
			}
			if i < 2 {
				continue
			}
			a, b := strip[i-2], strip[i-1]
			if i&1 != 0 {
				a, b = b, a
			}
			if a == b || b == v || a == v {
				continue
			}
			out.TriangleIndices = append(out.TriangleIndices, a, b, v)
		}
	}

	count := len(out.TriangleIndices) / 3
	if count > int(raw.TriangleCount) {
		return out, fmt.Errorf("strip topology exceeds authored triangle count %d", raw.TriangleCount)
	}
	out.TriangleCount = uint16(count)
	out.TrianglePointCount = uint32(len(out.TriangleIndices))
	return out, nil
}
