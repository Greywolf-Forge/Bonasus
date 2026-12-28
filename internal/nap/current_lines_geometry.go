// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentLinesGeometry struct {
	constructed bool
	connections []byte
}

func (s *CurrentTree) NewLines(vertexCount uint16, vertices []NIFVec3, colors []NIFVec4,
	uvSets [][]NIFVec2, numTextureSets uint16, nbt uint32, connections []byte,
) (int, error) {
	if s == nil || s.observation || s.effects == nil {
		return -1, unsupportedCurrent("Lines construction requires its physical CURRENT process")
	}
	data, err := newCurrentLinesData(vertexCount, vertices, colors, uvSets, numTextureSets, nbt, connections, s.effects)
	if err != nil {
		return -1, err
	}
	return s.NewGeometryFromData(data)
}

func newCurrentLinesData(vertexCount uint16, vertices []NIFVec3, colors []NIFVec4,
	uvSets [][]NIFVec2, numTextureSets uint16, nbt uint32, connections []byte, issuer *EffectIssuer,
) (*CurrentGeometryData, error) {
	raw := NIFTriShapeDataRaw{NIFGeometryDataRaw: NIFGeometryDataRaw{
		VertexCount: vertexCount, Vertices: vertices, VertexColors: colors, UVSets: uvSets,
		DataFlags: uint16(uint32(numTextureSets&0x3f) | nbt),
	}}
	if err := validateGeneratedGeometryArrays(raw); err != nil {
		return nil, err
	}
	if connections != nil && len(connections) < int(vertexCount) {
		return nil, fmt.Errorf("generated Lines connections have %d bytes for WORD count %d", len(connections), vertexCount)
	}
	data, err := newCurrentGeometryDataHeader("NiLinesData", -1, issuer, nil)
	if err != nil {
		return nil, err
	}
	initializeCurrentGeometryDataParameters(data, raw)
	if connections == nil {
		connections = make([]byte, int(vertexCount))
		for i := range connections {
			connections[i] = byte(1 - i%2)
		}
	}
	data.lines = currentLinesGeometry{constructed: true, connections: connections}
	data.current.buffers |= geometryLineConnections
	data.current.loaded = true
	return data, nil
}

func (d *CurrentGeometryData) liveLinesGeometry() error {
	if err := d.live(); err != nil {
		return err
	}
	if d.current.kind != "NiLinesData" || !d.lines.constructed || d.value == nil {
		return unsupportedCurrent("Lines access requires its actual typed Data constructor")
	}
	return nil
}

func (d *CurrentGeometryData) LinesVertexCount() (uint16, error) {
	if err := d.liveLinesGeometry(); err != nil {
		return 0, err
	}
	return d.value.VertexCount, nil
}

func (d *CurrentGeometryData) LinesConnections() ([]byte, error) {
	if d == nil || !d.lines.constructed || d.value == nil {
		return nil, unsupportedCurrent("Lines observation lacks its typed connection payload")
	}
	if !d.snapshot {
		if err := d.liveLinesGeometry(); err != nil {
			return nil, err
		}
	}
	return d.lines.connections, nil
}

func (d *CurrentGeometryData) WriteLinesGeometryStreams(visit func([]NIFVec3, []byte) error) error {
	if err := d.liveLinesGeometry(); err != nil {
		return err
	}
	if !d.private || d.sourceRecord != -1 {
		return unsupportedCurrent("Lines stream write requires its actual generated allocation")
	}
	if visit == nil {
		return errors.New("Lines stream write has no reached operator")
	}
	d.modified |= currentGeometryVertices | currentGeometryConnections
	return visit(d.value.Vertices, d.lines.connections)
}
