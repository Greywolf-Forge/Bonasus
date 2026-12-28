// SPDX-License-Identifier: MIT
package terrain

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"fmt"
	"math"
)

type WallBody struct {
	SDKDraws       int
	Parent, Shadow uint64
	Art            *WallArt
	Batches        []WallBatch
	Beam           presentation.WallShadowMesh
}
type WallBatch struct {
	Spatial           nap.SpatialBody
	UV                [][2]float32
	Vertices, Normals [][3]float32
	Indices           []int32
	Circles           [][2]float32
}
type WallArt struct {
	Prototype                  *nap.RestShape
	SegmentRef, PostRef        nap.AssetRef
	Light                      nap.StaticLightRig
	Segment, Post, Shadow, Sun string
	PlotSize                   float32
}
type WallGroup struct {
	Clock       *presentation.WallClock
	Serial      uint64
	Owner, City int32
	Lines       []WallBody
}
type WallScene struct{ Groups []WallGroup }

func (s *Surface) WithWalls(groups []WallGroup) *Surface {
	v := *s
	v.walls = WallScene{Groups: groups}
	return &v
}
func (s *Surface) Walls() WallScene    { return s.walls }
func (h *Relief) SunlightPath() string { return h.sunlight }

func BuilderGeometry(rig *nap.Rig, selector string) (*nap.RestShape, presentation.WallTemplate, error) {
	shape, pose, e := rig.BuilderGeometry(selector)
	if e != nil {
		return nil, presentation.WallTemplate{}, e
	}
	t := presentation.WallTemplate{Scale: pose.Scale, Rotation: pose.Rotation, Translation: [3]float32{pose.Translation.X, pose.Translation.Y, pose.Translation.Z}}
	cv := func(vertices []nap.NIFVec3) [][3]float32 {
		result := make([][3]float32, len(vertices))
		for i, v := range vertices {
			result[i] = [3]float32{v.X, v.Y, v.Z}
		}
		return result
	}
	t.Vertices = cv(shape.Data.Vertices)
	t.Normals = cv(shape.Data.Normals)
	return shape, t, nil
}

func JoinWallParts(parts []presentation.WallPart, segment, post *nap.RestShape) ([]WallBatch, error) {
	return JoinBuilderParts(parts, func(i int) *nap.RestShape {
		if parts[i].Post {
			return post
		}
		return segment
	})
}

func JoinBuilderParts(parts []presentation.WallPart, source func(int) *nap.RestShape) ([]WallBatch, error) {
	var batches []WallBatch
	templates := make([]*nap.RestShape, len(parts))
	start, vertices, indices := 0, 0, 0
	flush := func(end int) {
		batches = append(batches, joinBuilderBatch(parts[start:end], templates[start:end], vertices, indices))
		start, vertices, indices = end, 0, 0
	}
	for idx, part := range parts {
		shape := source(idx)
		if shape == nil || len(part.Vertices) == 0 || len(part.Vertices) > math.MaxUint16 || len(shape.Data.TriangleIndices) == 0 || len(shape.Data.TriangleIndices)%3 != 0 || len(shape.Data.TriangleIndices)/3 > math.MaxUint16 {
			return nil, errors.New("invalid builder source or placement topology")
		}
		if len(part.Vertices) != len(shape.Data.Vertices) || len(part.Normals) != len(shape.Data.Normals) || len(part.Normals) != 0 && len(part.Normals) != len(part.Vertices) || len(shape.Data.UVSets) != 1 || len(shape.Data.UVSets[0]) != len(part.Vertices) {
			return nil, errors.New("wall part has a different source geometry or UV channel")
		}

		raw := shape.Data.TriangleIndices
		if vertices+len(part.Vertices) > math.MaxUint16 || (indices+len(raw))/3 > math.MaxUint16 {
			flush(idx)
		}

		for tri := range len(raw) / 3 {
			v := raw[3*tri : 3*tri+3]
			for _, i := range v {
				if int(i) >= len(part.Vertices) {
					return nil, fmt.Errorf("builder template index %d outside %d vertices", i, len(part.Vertices))
				}
			}
			if distinctTriangle(v) {
				indices += 3
			}
		}
		vertices += len(part.Vertices)
		templates[idx] = shape
	}
	if start < len(parts) {
		flush(len(parts))
	}
	return batches, nil
}

func distinctTriangle(v []uint16) bool {
	return v[0] != v[1] && v[0] != v[2] && v[1] != v[2]
}

func joinBuilderBatch(parts []presentation.WallPart, templates []*nap.RestShape, vertices, indices int) WallBatch {
	batch := WallBatch{
		Vertices: make([][3]float32, 0, vertices),
		Normals:  make([][3]float32, 0, vertices),
		UV:       make([][2]float32, 0, vertices),
		Circles:  make([][2]float32, 0, len(parts)),
	}
	if indices != 0 {
		batch.Indices = make([]int32, 0, indices)
	}
	for idx, part := range parts {
		shape := templates[idx]
		base := int32(len(batch.Vertices))
		raw := shape.Data.TriangleIndices
		for tri := range len(raw) / 3 {
			v := raw[3*tri : 3*tri+3]
			if distinctTriangle(v) {
				batch.Indices = append(batch.Indices, base+int32(v[0]), base+int32(v[1]), base+int32(v[2]))
			}
		}
		batch.Vertices = append(batch.Vertices, part.Vertices...)
		for i := range part.Vertices {
			normal := [3]float32{0, 0, 1}
			if len(part.Normals) > 0 {
				normal = part.Normals[i]
			}
			batch.Normals = append(batch.Normals, normal)
			v := shape.Data.UVSets[0][i]
			batch.UV = append(batch.UV, [2]float32{v.X, v.Y})
		}
		batch.Circles = append(batch.Circles, [2]float32{part.Center[0], part.Center[1]})
	}

	batch.boundCircles()
	return batch
}
