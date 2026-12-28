// SPDX-License-Identifier: MIT
package citylayout

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func identity() lsystem.DefinitionTransform {
	return lsystem.DefinitionTransform{Scale: 1, Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}}
}

func generatedRoot() source {
	return source{found: true, parts: []nap.CityPart{{Local: identity()}}}
}

type builderModel struct {
	shape    *nap.RestShape
	template presentation.WallTemplate
	art      nap.AssetRef
}

func (repo *Repository) builderModel(path string) (builderModel, error) {
	if m, ok := repo.builders[path]; ok {
		return m, nil
	}
	file, selector, err := nap.BuilderReference(path)
	if err != nil {
		return builderModel{}, err
	}
	rig, ref, err := repo.rig(file)
	if err != nil {
		return builderModel{}, err
	}
	shape, t, err := terrain.BuilderGeometry(rig, selector)
	if err != nil {
		return builderModel{}, err
	}
	if shape.Bones != 0 || shape.SkinIssue != "" {
		return builderModel{}, fmt.Errorf("nonstatic geometry on builder %q", path)
	}
	if repo.builders == nil {
		repo.builders = make(map[string]builderModel)
	}
	m := builderModel{shape, t, ref}
	repo.builders[path] = m
	return m, nil
}

func (repo *Repository) buildChain(plan presentation.BuilderPlan, segments, posts []string) (source, string, error) {
	path := func(post bool, id int) string {
		if post {
			return posts[id]
		}
		return segments[id]
	}
	if len(segments) != len(plan.Segments) || len(posts) != plan.PostTemplates {
		return source{}, "", errors.New("missing builder template paths")
	}
	plan.Acquire = func(post bool, id int) (presentation.WallTemplate, error) {
		key := path(post, id)
		m, err := repo.builderModel(key)
		if err != nil {
			return presentation.WallTemplate{}, fmt.Errorf("builder template %q: %w", key, err)
		}
		return m.template, nil
	}

	var rng Random
	placed, err := plan.Generate(presentation.WallBuilderSources{WorldUp: [3]float32{0, 0, 1}, ResetRotation: identity().Rotation, Draw: func(bound uint16) (uint16, error) { return rng.Draw(bound), nil }})
	if err != nil {
		return source{}, "", err
	}
	out := generatedRoot()
	if len(placed) == 0 {
		return out, "", nil
	}
	var parts []presentation.WallPart
	var templates []*nap.RestShape
	var key string
	for _, post := range []bool{false, true} {
		for _, p := range placed {
			if post != p.Post {
				continue
			}
			file := path(post, p.Ordinal)
			m := repo.builders[file]
			if len(parts) == 0 {
				key, out.art = file, m.art
			}
			part, err := p.Place(p.Center)
			if err != nil {
				return source{}, "", err
			}
			parts = append(parts, part)
			templates = append(templates, m.shape)
		}
	}
	joined, err := terrain.JoinBuilderParts(parts, func(i int) *nap.RestShape { return templates[i] })
	if err != nil {
		return source{}, "", err
	}
	for _, batch := range joined {
		sh := *templates[0]
		sh.Data = joinedData(batch, sh.Data.RecordIndex)
		sh.Positions, sh.Normals = nil, nil
		out.parts[0].Shapes = append(out.parts[0].Shapes, nap.CityShape{Shape: &sh, Local: identity()})
	}
	return out, key, nil
}

func joinedData(b terrain.WallBatch, id uint32) nap.NIFTriShapeDataRaw {
	vec := func(p [3]float32) nap.NIFVec3 { return nap.NIFVec3{X: p[0], Y: p[1], Z: p[2]} }
	var d nap.NIFTriShapeDataRaw
	d.RecordIndex = id
	d.VertexCount = uint16(len(b.Vertices))
	d.HasVertices, d.HasNormals, d.HasTriangles = true, true, true
	d.DataFlags, d.ConsistencyType, d.AdditionalGeometryData = 1, 0x4000, -1
	d.Vertices = make([]nap.NIFVec3, len(b.Vertices))
	d.Normals = make([]nap.NIFVec3, len(b.Normals))
	d.UVSets = [][]nap.NIFVec2{make([]nap.NIFVec2, len(b.UV))}
	for i, p := range b.Vertices {
		d.Vertices[i] = vec(p)
		d.Normals[i] = vec(b.Normals[i])
		d.UVSets[0][i] = nap.NIFVec2{X: b.UV[i][0], Y: b.UV[i][1]}
	}
	d.TriangleCount, d.TrianglePointCount = uint16(len(b.Indices)/3), uint32(len(b.Indices))
	d.TriangleIndices = make([]uint16, len(b.Indices))
	for i, index := range b.Indices {
		d.TriangleIndices[i] = uint16(index)
	}
	d.Bounds = nap.NIFBoundingSphere{Center: vec(b.Spatial.Bound.Center), Radius: b.Spatial.Bound.Radius}
	return d
}
