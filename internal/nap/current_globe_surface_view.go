// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

type GlobeSurface struct {
	Land, Sky                   GlobeMesh
	Caps                        [2]GlobeMesh
	Night                       []GlobeMesh
	Width, Height               float32
	TextureWidth, TextureHeight uint32
	WrapX, WrapY                bool
	Curvature                   float32
	grid                        currentGlobeGrid
}

type GlobeMesh struct {
	Positions, Normals []NIFVec3
	UV, Fog            []NIFVec2
	Indices            []uint16
	Texture            *CurrentSourceTextureObservation
	Filter, Clamp      uint32
}

func (g *CurrentGlobe) ObserveSurface(morph float64, stars, flying bool) (*GlobeSurface, error) {
	if e := g.Ready(); e != nil {
		return nil, e
	}
	if math.IsNaN(morph) || morph < 0 || morph > 1 {
		return nil, errors.New("globe morph outside active grid range")
	}
	curvature := float32(morph * float64(g.fields.capCurvature))
	if !flying && math.Abs(float64(curvature-g.parameters.curvature)) >= .0005 {
		g.parameters.curvature = curvature
		if e := g.Reload(); e != nil {
			return nil, e
		}
	}
	if g.parameters.curvature == 0 && !stars {
		return nil, nil
	}
	if g.surfaceView != nil && (len(g.surfaceView.Night) > 0) == stars {
		return g.surfaceView, nil
	}
	q := g.parameters
	out := &GlobeSurface{Width: q.width, Height: q.height, TextureWidth: q.textureWidth, TextureHeight: q.textureHeight, Curvature: q.curvature}
	var e error
	if out.WrapX, e = g.inputs.WrapX(); e != nil {
		return nil, e
	}
	if out.WrapY, e = g.inputs.WrapY(); e != nil {
		return nil, e
	}
	for _, part := range []struct {
		grid *currentGlobeGrid
		mesh *GlobeMesh
	}{{g.terrain, &out.Land}, {g.sky, &out.Sky}} {
		d := part.grid.data
		if len(d.UVSets) == 0 || len(d.UVSets[0]) != len(d.Vertices) || len(d.Vertices) == 0 || len(d.Normals) != len(d.Vertices) {
			return nil, errors.New("missing globe grid coordinates")
		}
		part.mesh.Positions = slices.Clone(d.Vertices)
		part.mesh.Normals = slices.Clone(d.Normals)
		part.mesh.UV = slices.Clone(d.UVSets[0])
		part.mesh.Indices = slices.Clone(d.TriangleIndices)
	}
	out.grid = currentGlobeGrid{segments: g.terrain.segments, extent: g.terrain.extent, spacing: g.terrain.spacing, curvature: q.curvature, wrapRotation: g.terrain.wrapRotation, edgeX: g.terrain.edgeX, edgeY: g.terrain.edgeY, data: &NIFTriShapeDataRaw{NIFGeometryDataRaw: NIFGeometryDataRaw{Vertices: out.Land.Positions}}}
	if q.curvature > 0 {
		for i, c := range g.caps {
			if out.Caps[i], e = c.tree.globeMesh(c.overlay, true); e != nil {
				return nil, fmt.Errorf("globe cap %d: %w", i, e)
			}
		}
	}
	if stars {
		if g.night == nil || g.night.Origin == nil || g.nightOwner.Borrow().IsNull() {
			return nil, errors.New("globe night lost its owner")
		}
		tree := g.night.Origin.tree
		var visit func(int) error
		visit = func(id int) error {
			if !tree.valid(id) {
				return errors.New("retired globe night node")
			}
			n := tree.nodes[id]
			if n.flags&1 != 0 {
				return nil
			}
			if n.shape != nil {
				m, err := tree.globeMesh(id, false)
				if err != nil {
					return fmt.Errorf("globe night: %w", err)
				}
				out.Night = append(out.Night, m)
			}
			for _, child := range n.children {
				if child >= 0 {
					if err := visit(child); err != nil {
						return err
					}
				}
			}
			return nil
		}
		if e = visit(g.night.Origin.root); e != nil {
			return nil, e
		}
		if len(out.Night) == 0 {
			return nil, errors.New("empty globe night")
		}
	}
	g.surfaceView = out
	return out, nil
}

func (s *CurrentTree) globeMesh(id int, cap bool) (GlobeMesh, error) {
	var m GlobeMesh
	data, e := s.GeometryData(id)
	if e != nil {
		return m, e
	}
	d := data.drawData()
	count := int(d.VertexCount)
	if count == 0 || len(d.Vertices) != count {
		return m, errors.New("globe geometry lacks positions")
	}
	world, e := s.World(id)
	if e != nil {
		return m, e
	}
	if cap {
		if len(d.Normals) != count {
			return m, errors.New("globe cap lacks normals")
		}
		m.Normals = make([]NIFVec3, count)
		for i, n := range d.Normals {
			m.Normals[i] = globeNIFVec(globeBatch(world, globeVecOf(n), true))
		}
	}
	m.Positions = make([]NIFVec3, count)
	for i, p := range d.Vertices {
		m.Positions[i] = globeNIFVec(globeBatch(world, globeVecOf(p), false))
	}
	if len(d.TriangleIndices) == int(d.TriangleCount)*3 && d.TriangleCount > 0 {
		m.Indices = slices.Clone(d.TriangleIndices)
	} else if data.stripPoints != nil && d.TriangleCount > 0 {
		m.Indices = make([]uint16, int(d.TriangleCount)*3)
		for i := range int(d.TriangleCount) {
			if e = data.TriStripsTriangle(uint32(i), (*[3]uint16)(m.Indices[3*i:])); e != nil {
				return m, e
			}
		}
	} else {
		return m, errors.New("globe mesh lacks topology")
	}
	for _, ix := range m.Indices {
		if int(ix) >= count {
			return m, errors.New("globe index outside its shape")
		}
	}
	state, e := s.nodes[id].unitLocalProperties()
	if e != nil {
		return m, e
	}
	_, r, e := state.first("NiTexturingProperty")
	if e != nil {
		return m, e
	}
	if !r.present() {
		return m, errors.New("missing globe mesh texture property")
	}
	prop, e := r.texturing()
	if e != nil {
		return m, e
	}
	mapUV := func(slot int) ([]NIFVec2, error) {
		if len(prop.Textures) <= slot {
			return nil, errors.New("missing globe mesh map")
		}
		desc := &prop.Textures[slot]
		set := desc.UVSet

		if cap && slot == 1 && set == 2 && len(d.UVSets) == 2 && prop.Textures[0].UVSet == 1 {
			set = prop.Textures[0].UVSet
		}
		if !desc.Enabled || int(set) >= len(d.UVSets) || len(d.UVSets[set]) != count {
			return nil, fmt.Errorf("globe map %d needs UV set %d of %d", slot, desc.UVSet, len(d.UVSets))
		}
		values := slices.Clone(d.UVSets[set])
		if desc.HasTransform {
			mat, err := desc.Transform.GetCurrentTextureMatrix()
			if err != nil {
				return nil, err
			}
			for i, p := range values {
				values[i] = NIFVec2{mat[0]*p.X + mat[1]*p.Y + mat[2], mat[3]*p.X + mat[4]*p.Y + mat[5]}
			}
		}
		return values, nil
	}
	if m.UV, e = mapUV(0); e != nil {
		return m, e
	}
	if cap {
		if m.Fog, e = mapUV(1); e != nil {
			return m, e
		}
	}
	var ok bool
	m.Filter, m.Clamp = prop.Textures[0].Filter, prop.Textures[0].Clamp
	m.Texture, ok, e = prop.Textures[0].ObserveCurrentSourceTexture()
	if e != nil {
		return m, e
	}
	if !ok || m.Texture == nil {
		return m, errors.New("globe mesh texture unavailable")
	}
	return m, nil
}

func (g *CurrentGlobe) SurfaceLight(sun *CurrentLightCapture, ambient, diffuse float32) (GlobeLight, error) {
	var light GlobeLight
	src, e := sun.Light()
	if e != nil {
		return light, e
	}
	if src.Kind != DynamicDirectionalLight {
		return light, errors.New("globe needs a directional sun")
	}
	ref, e := g.BorrowDrawLight()
	if e != nil {
		return light, e
	}
	tree, id, e := g.currentDrawEffect(ref)
	if e != nil {
		return light, e
	}
	dst, e := tree.CurrentLight(id)
	if e != nil {
		return light, e
	}
	if light.Ambient, e = currentLightProduct(ambient*dst.Value.Dimmer, src.State.Value.Ambient); e != nil {
		return light, e
	}
	light.Diffuse, e = currentLightProduct(diffuse*dst.Value.Dimmer, src.State.Value.Diffuse)
	return light, e
}

type GlobeLight struct{ Ambient, Diffuse NIFVec3 }
