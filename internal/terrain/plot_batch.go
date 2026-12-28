// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type PlotBatch struct {
	Consistency                        uint16 `json:",omitempty"`
	Attachment, Group, Prototype       string
	Inputs, VertexCount, TriangleCount int
	Bound                              lsystem.SceneBound
	Vertices, Normals                  [][3]float32  `json:"-"`
	UV                                 []nap.NIFVec2 `json:"-"`
	Indices                            []uint16      `json:"-"`
	Material                           nap.RestShape `json:"-"`
}

type plotBatchRow struct {
	shape    nap.RestShape
	frame    lsystem.DefinitionTransform
	source   string
	geometry *nap.CurrentAVSlot
}

type plotBatchKey struct{ attachment, group string }
type PlotBatchRows struct {
	groups      map[plotBatchKey][]plotBatchRow
	current     bool
	pending     error
	releaseMode uint8
	releaseKeys []plotBatchKey
	released    bool
}

func (b *PlotBatchRows) Add(model *nap.PlotModel, piece *nap.PlotPiece, group, source string, frame lsystem.DefinitionTransform, precision lsystem.DefinitionPrecision, heights nap.PlotNodeHeights) error {
	if b.current || b.pending != nil || b.releaseMode != 0 || b.released {
		return errors.New("immutable Plot rows cannot enter a physical or retiring context")
	}
	if precision != lsystem.DefinitionPrecision24 {
		return errors.New("plot batch requires PC24 scene arithmetic")
	}
	sh, tr, err := model.BatchSource(piece, frame, precision, heights)
	if err != nil {
		return err
	}
	if b.groups == nil {
		b.groups = make(map[plotBatchKey][]plotBatchRow)
	}
	k := plotBatchKey{piece.Attachment, group}
	b.groups[k] = append(b.groups[k], plotBatchRow{shape: sh, frame: tr, source: source})
	return nil
}

func plotGroupBucket(s string, count int) int {
	mask := 1
	for mask+1 < count {
		mask = 2*mask + 1
	}
	hash := uint32(0xdeadbeef)
	step := len(s)/16 + 1
	for i := 0; i+step <= len(s); i += step {
		hash += uint32(s[i])
	}
	n := int(hash) & mask
	if n >= count {
		n -= (mask + 1) / 2
	}
	return n
}

func (b *PlotBatchRows) Join() ([]*PlotBatch, error) {
	if b.pending != nil {
		return nil, b.pending
	}
	if b.releaseMode != 0 || b.released {
		return nil, errors.New("Plot batch context is retiring")
	}
	var out []*PlotBatch
	for _, category := range []string{nap.PlotShadow, nap.PlotGround, nap.PlotBuildings} {
		for _, key := range b.categoryKeys(category) {
			name := key.group
			rows := b.groups[key]
			for i := 0; i < len(rows); {

				proto := &rows[0].shape
				material := nap.RestShape{Texturing: proto.Texturing, TextureFiles: proto.TextureFiles,
					Material: proto.Material, Alpha: proto.Alpha, Specular: proto.Specular, Raster: proto.Raster}
				parts := &PlotBatch{Attachment: category, Group: name, Prototype: rows[0].source, Material: material}
				for ; i < len(rows); i++ {
					d := &rows[i].shape.Data
					n := len(d.Vertices)
					if n == 0 || n != int(d.VertexCount) || !d.HasVertices {
						return nil, fmt.Errorf("invalid vertex array in %s", rows[i].source)
					}
					if n > 65535-len(parts.Vertices) {
						break
					}
					if err := parts.appendRow(rows[i]); err != nil {
						return nil, fmt.Errorf("plot group %q: %w", name, err)
					}
				}
				if len(parts.Indices) == 0 {
					return nil, fmt.Errorf("empty joined topology for group %q", name)
				}
				parts.VertexCount = len(parts.Vertices)
				parts.TriangleCount = len(parts.Indices) / 3
				parts.Bound = sceneVertexBound(parts.Vertices)
				out = append(out, parts)
			}
		}
	}
	return out, nil
}

func (b *PlotBatch) appendRow(row plotBatchRow) error {
	d := &row.shape.Data
	n := len(d.Vertices)
	if d.DataFlags&63 != 1 || len(d.UVSets) != 1 || len(d.UVSets[0]) != n || d.HasNormals && len(d.Normals) != n || !d.HasTriangles || len(d.TriangleIndices) != 3*int(d.TriangleCount) {
		return errors.New("inconsistent source UV, normal or triangle array")
	}
	base := len(b.Vertices)
	r := pc24.ScaledRotation(row.frame.Rotation, row.frame.Scale)
	for i, p := range d.Vertices {
		b.Vertices = append(b.Vertices, pc24.TransformPoint(r, [3]float32{p.X, p.Y, p.Z}, &row.frame.Translation))
		normal := [3]float32{0, 0, 1}
		if d.HasNormals {
			v := d.Normals[i]
			normal = pc24.TransformPoint(row.frame.Rotation, [3]float32{v.X, v.Y, v.Z}, nil)
		}
		b.Normals = append(b.Normals, normal)
	}
	b.UV = append(b.UV, d.UVSets[0]...)
	for i := 0; i < len(d.TriangleIndices); i += 3 {
		a, c, e := d.TriangleIndices[i], d.TriangleIndices[i+1], d.TriangleIndices[i+2]
		if max(a, c, e) >= d.VertexCount {
			return errors.New("triangle index outside source")
		}
		if a == c || a == e || c == e {
			continue
		}
		if len(b.Indices) == 65535*3 {
			return errors.New("joined triangle count exceeds ushort")
		}
		b.Indices = append(b.Indices, uint16(base)+a, uint16(base)+c, uint16(base)+e)
	}
	b.Inputs++
	return nil
}
