// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"fmt"
)

func currentGeometryHasInheritedGroup(version uint32) bool {
	return version >= 0x05000006 && version < 0x0a010072
}

func (s *currentSourceStream) loadLegacyGeometryGroup(record int, group uint32, groupCount int) error {
	data := s.records[record].geometryData
	if data == nil {
		return nil
	}
	if err := data.live(); err != nil {
		return err
	}
	if err := resolveCurrentLegacyNullGroup(group, groupCount, "GeometryData"); err != nil {
		return err
	}
	data.value.GroupID = group
	data.current.legacyGroupLoaded = true
	return nil
}

func resolveCurrentLegacyNullGroup(group uint32, groupCount int, kind string) error {
	if groupCount != 0 {
		return unsupportedCurrent("SOURCE legacy %s requires the physical memory-group table", kind)
	}
	if group != 0 {
		return unsupportedCurrent("SOURCE %s requires memory-group slot %d", kind, group)
	}
	return nil
}

func (s *currentSourceStream) constructGeometryData(record int, kind string) error {
	if s.issuer == nil {
		return errors.New("SOURCE GeometryData constructor has no process issuer")
	}
	data, err := newCurrentGeometryData(kind, record, s.issuer, s.assets)
	if err != nil {
		return err
	}
	if err := data.Retain(); err != nil {
		return err
	}
	s.records[record].geometryData = data
	if err := data.Retain(); err != nil {
		return err
	}
	return data.Release()
}

func (s *currentSourceStream) cleanupGeometryData(record int) error {
	data := s.records[record].geometryData
	if data == nil {
		return nil
	}
	if err := data.Release(); err != nil {
		return err
	}
	s.records[record].geometryData = nil
	return nil
}

func (s *currentSourceStream) linkGeometryData(record int) error {
	data := s.records[record].geometryData
	if data == nil || data.current == nil || !data.current.loaded {
		return errors.New("SOURCE GeometryData Link lacks a completed physical Load")
	}
	if data.value.AdditionalGeometryData != -1 {
		return unsupportedCurrent("SOURCE GeometryData+38 Link requires the actual AdditionalGeometryData owner")
	}
	s.records[record].linked = true
	return nil
}

func (s *currentSourceStream) geometryShape(rig *Rig, record *NIFRecordRange, shape RestShape) (RestShape, error) {
	ref := recordLink(*record, "geometry-data")
	if ref < 0 || int(ref) >= len(s.records) {
		return RestShape{}, unsupportedCurrent("SOURCE geometry projection requires its actual non-NULL Data record")
	}
	data := s.records[ref].geometryData
	if data == nil || data.current == nil || !data.current.loaded || shape.Data.RecordIndex != uint32(ref) {
		return RestShape{}, errors.New("SOURCE geometry projection lost its physical Data table object")
	}
	data.source = rig
	if data.projection == nil {
		view := shape.Data
		data.projection = &view
	}
	shape.currentData, shape.Data = data, data.drawData()
	return shape, nil
}

type CurrentSourceGeometryLinker interface {
	LinkSourceGeometry(*CurrentImport, int) error
}

func (s *currentSourceStream) linkGeometryRecord(i *CurrentImport, record int) error {
	node := s.records[record].av
	if node == nil || (!isShaderGeometry(node.record) && !node.particle() && !node.legacyParticle()) {
		return nil
	}
	if node.geometry == nil {
		return errors.New("SOURCE Geometry Link lacks its member constructor")
	}
	ref := recordLink(*node.record, "geometry-data")
	if node.particle() {
		if runtime, ok := i.runtime.(CurrentSourceGeometryLinker); ok {
			if err := runtime.LinkSourceGeometry(i, record); err != nil {
				return err
			}
		}

		if ref != -1 {
			if ref < 0 || int(ref) >= len(s.records) || node.geometry.particleData == nil ||
				s.records[ref].particleData.IsNull() ||
				node.geometry.particleData.Borrow() != s.records[ref].particleData {
				return unsupportedCurrent("SOURCE System inherited B4 lacks its actual owning receiver")
			}
		}
		return s.linkGeometrySkinRecord(node)
	}
	var data *CurrentGeometryData
	if ref != -1 {
		if ref < 0 || int(ref) >= len(s.records) || s.records[ref].geometryData == nil {
			return fmt.Errorf("SOURCE Geometry Data reference %d lacks its actual table receiver", ref)
		}
		data = s.records[ref].geometryData
		if node.legacyParticle() {
			data.source = i.rig
		}
	}
	if err := setCurrentGeometryData(node, data, true); err != nil {
		return err
	}

	return s.linkGeometrySkinRecord(node)
}

func (r *nifRecordReader) readCurrentGeometryTopology(strips bool) error {
	data := r.sourceStream.records[r.sourceRecord].geometryData
	if data == nil || data.current == nil {
		return errors.New("SOURCE topology lacks its physical factory")
	}
	f := nifFields{r: r}
	value, life := data.value, data.current
	count := f.half()
	if f.err == nil {
		value.TriangleCount = count
	}
	if strips {
		topology := &StripTopology{TriangleCount: count}
		value.SourceStrips = topology
		n := f.half()
		if f.err != nil {
			return f.err
		}
		life.stripCount = n
		if n == 0 {
			life.loaded = true
			return nil
		}
		life.buffers |= geometryStripLengths
		topology.Lengths = make([]uint16, int(n))
		life.stripLengthsKnown = 0

		points := uint64(uint16(value.TriangleCount + n*2))
		for j := range topology.Lengths {
			length := f.half()
			if f.err != nil {
				return f.err
			}
			topology.Lengths[j] = length
			life.stripLengthsKnown = j + 1
		}
		present := true
		if r.version >= 0x0a000111 {
			present = f.byte() != 0
		}
		if f.err != nil {
			return f.err
		}
		value.HasTriangles = present
		if present {
			life.buffers |= geometryStripPoints

			allocation := &CurrentStripPoints{words: make([]uint16, int(points))}
			data.stripPoints = allocation
			topology.points = allocation.words
			f.sourceBytes(points*2, func(raw []byte) error {
				allocation.initialized = len(raw) / 2
				for j := 0; j < allocation.initialized; j++ {
					allocation.words[j] = binary.LittleEndian.Uint16(raw[j*2:])
				}
				topology.Strips = stripRowViews(topology.Lengths, allocation.words[:allocation.initialized])
				return nil
			})
		}
	} else {
		n := f.word()
		if f.err == nil {
			value.TrianglePointCount = n
		}
		present := true
		if r.version >= 0x0a000111 {
			present = f.byte() != 0
		}
		if f.err != nil {
			return f.err
		}
		value.HasTriangles = present
		if present && n != 0 {
			life.buffers |= geometryTriangles
			f.sourceBytes(uint64(n)*2, func(raw []byte) error {
				value.TriangleIndices = make([]uint16, len(raw)/2)
				for j := range value.TriangleIndices {
					value.TriangleIndices[j] = binary.LittleEndian.Uint16(raw[j*2:])
				}
				return nil
			})
		}
		if f.err != nil {
			return f.err
		}
		groups := f.half()
		if f.err != nil {
			return f.err
		}
		life.matchGroups = groups
		if groups != 0 {
			life.buffers |= geometryMatchArray | geometryMatchPool
			value.MatchGroups = make([][]uint16, int(groups))
			for j := range value.MatchGroups {
				n := f.half()
				if f.err != nil {
					return f.err
				}
				var cells []uint16
				f.sourceBytes(uint64(n)*2, func(raw []byte) error {
					cells = make([]uint16, len(raw)/2)
					for k := range cells {
						cells[k] = binary.LittleEndian.Uint16(raw[k*2:])
					}
					return nil
				})
				if f.err != nil {
					return f.err
				}

				value.MatchGroups[j] = cells
				life.matchLoaded++
			}
		}
	}
	if f.err == nil {
		life.loaded = true
	}
	return f.err
}
