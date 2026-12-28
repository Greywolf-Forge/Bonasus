// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type CurrentGeneratedTexturedDraw struct {
	Shape              RestShape
	Transform          [12]float64
	Positions, Normals []NIFVec3
	Colors             []NIFVec4
	UV                 []NIFVec2
	Indices            []int32
	ColorRevision      uint64
	Data               CurrentGeometryDataDrawBorrow
	trail              bool
}

func (d CurrentGeneratedTexturedDraw) IsUnitTrail() bool { return d.trail }

func (s *CurrentTree) GeneratedTexturedDraw(root, object int, eye NIFVec3, basis NIFMatrix3Raw, projections ...CurrentCullProjection) (CurrentGeneratedTexturedDraw, error) {
	return s.generatedTexturedDraw(root, object, eye, basis, nil, projections...)
}

func (s *CurrentTree) generatedTexturedDraw(root, object int, eye NIFVec3, basis NIFMatrix3Raw, textures *currentSourceTextureMemo, projections ...CurrentCullProjection) (CurrentGeneratedTexturedDraw, error) {
	var out CurrentGeneratedTexturedDraw
	if s == nil || !s.valid(root) || !s.valid(object) {
		return out, errors.New("generated textured draw has no live root/Geometry")
	}
	node := s.nodes[object]
	if node.origin != nil || node.shape == nil || node.skin != nil || node.shader != nil {
		return out, unsupportedCurrent("generated textured draw reached imported/selected/Skin geometry")
	}
	d := node.shape.currentData
	if d == nil || !d.private || d.sourceRecord != -1 {
		return out, unsupportedCurrent("generated textured draw requires its private physical Data")
	}
	var err error
	if out.Data, err = d.DrawBorrow(); err != nil {
		return out, err
	}
	if out.Data.data.current.kind != "NiTriShapeData" {
		return out, unsupportedCurrent("generated textured draw requires its triangle-list constructor")
	}
	state := node.unitProperties
	if state == nil || !state.prepared {
		return out, unsupportedCurrent("generated textured draw has no reached Properties state")
	}

	vertex, vertexErr := state.reached(unitVertex).propertyFlagObservation()
	out.trail = vertexErr == nil && vertex.kind == "NiVertexColorProperty" && vertex.flagsKnown == 0xffff && vertex.flags == 0x11
	if err = admitGeneratedTexturedDrawProperties(state, out.trail); err != nil {
		return out, err
	}
	if out.Transform, err = s.generatedDrawTransform(root, object, eye, basis, projections...); err != nil {
		return out, err
	}
	frozen := d
	if !d.snapshot {
		frozen = cloneCurrentGeometry(d, make(map[*CurrentGeometryData]*CurrentGeometryData))
	}
	v := frozen.Value()
	count, n := int(v.TriangleCount)*3, int(v.VertexCount)
	if v.SourceStrips != nil || count == 0 || count > math.MaxInt32 || len(v.TriangleIndices) < count ||
		!v.HasVertices || !v.HasVertexColors || len(v.Vertices) < n || len(v.VertexColors) < n ||
		v.DataFlags&0x3f != 1 || v.DataFlags&0xf000 != 0 || len(v.UVSets) != 1 || len(v.UVSets[0]) < n {
		return out, unsupportedCurrent("generated textured draw lacks its actual P/N/Color/UV0 and active triangle streams")
	}
	if out.trail {
		if v.HasNormals || v.Normals != nil {
			return out, unsupportedCurrent("Unit trail draw requires its actual NULL normal buffer")
		}
	} else if !v.HasNormals || len(v.Normals) < n {
		return out, unsupportedCurrent("motion blur draw requires its actual normal buffer")
	}
	out.Shape = node.currentShape()
	out.Shape.Object = uint32(object)
	out.Shape.currentData = frozen
	out.Shape.Data = v
	projected := []RestShape{out.Shape}
	var files [][]string
	if err = projectCurrentDrawProperties(s, projected, &files); err != nil {
		return out, err
	}
	out.Shape = projected[0]

	if textures == nil {
		textures = new(currentSourceTextureMemo)
	}
	memo := currentPropertyObservationMemo{textures: textures}
	material, err := memo.capture(state.reached(unitMaterial))
	if err != nil {
		return out, err
	}
	alpha, err := memo.capture(state.reached(unitAlpha))
	if err != nil {
		return out, err
	}
	texture, err := memo.capture(state.reached(unitTexturing))
	if err != nil {
		return out, err
	}
	if material == nil || alpha == nil || texture == nil {
		return out, unsupportedCurrent("generated textured draw lost a physical surface observation")
	}
	out.Shape.Material, out.Shape.Alpha, out.Shape.Texturing = material.material, alpha.alpha, texture.texturing
	out.Shape.unitMaterial = currentUnitPropertyRef{observation: material}
	if out.Shape.currentFog.observed {
		if _, _, err = out.Shape.CurrentFogProperty(); err != nil {
			return out, err
		}
		fog, fogErr := memo.capture(state.reached(unitFog))
		if fogErr != nil {
			return out, fogErr
		}
		out.Shape.currentFog = currentFogPropertyBinding{observed: true, ref: currentUnitPropertyRef{observation: fog}}
	}
	out.Positions, out.Colors, out.UV = v.Vertices[:n], v.VertexColors[:n], v.UVSets[0][:n]
	if !out.trail {
		out.Normals = v.Normals[:n]
	}
	out.Indices = make([]int32, count)
	for i, index := range v.TriangleIndices[:count] {
		if int(index) >= n {
			return CurrentGeneratedTexturedDraw{}, errors.New("active generated triangle index exceeds its physical vertex count")
		}
		out.Indices[i] = int32(index)
	}
	out.Shape.Positions, out.Shape.Normals = out.Positions, out.Normals
	out.ColorRevision = frozen.colorRevision
	return out, nil
}

func admitGeneratedTexturedDrawProperties(state *currentUnitProperties, trail bool) error {
	material, err := state.reached(unitMaterial).material()
	if err != nil {
		return err
	}
	if material == nil {
		return unsupportedCurrent("generated textured draw lacks the observed Material default")
	}
	value := *material
	value.current = nil
	vertexFlags, depthFlags, stencilFlags := uint16(8), uint16(0x000c), uint16(0x6c08)
	if trail {
		vertexFlags, depthFlags, stencilFlags = 0x11, 0x000d, 0x0c08

		if value.LegacyFlags != 0 || value.Specular != (NIFVec3{}) || value.Glossiness != 4 || value.Alpha != 1 {
			return unsupportedCurrent("Unit trail draw reached another Material constructor profile")
		}
		for _, v := range []NIFVec3{value.Ambient, value.Diffuse, value.Emissive} {
			for _, component := range []float32{v.X, v.Y, v.Z} {
				if math.IsNaN(float64(component)) || math.IsInf(float64(component), 0) {
					return unsupportedCurrent("Unit trail draw has a nonfinite physical Material")
				}
			}
		}
	} else if value != (NIFMaterialPropertyRaw{Ambient: NIFVec3{.5, .5, .5}, Diffuse: NIFVec3{.5, .5, .5}, Glossiness: 4, Alpha: 1}) {
		return unsupportedCurrent("generated textured draw reached another Material profile")
	}
	stencil, err := state.reached(unitStencil).propertyFlagObservation()
	if err != nil {
		return err
	}
	if stencil.stencilReference != 0 || stencil.stencilMask != 0xffffffff {
		return unsupportedCurrent("generated textured draw reached different Stencil reference/mask")
	}
	for _, want := range []struct {
		slot        int
		kind        string
		mask, value uint16
	}{
		{unitVertex, "NiVertexColorProperty", 0xffff, vertexFlags},
		{unitStencil, "NiStencilProperty", 0x7fff, stencilFlags},
		{unitDepth, "NiZBufferProperty", 0xffff, depthFlags},
		{unitTexturing, "NiTexturingProperty", 0x0fff, 4},
	} {
		got, err := state.reached(want.slot).propertyFlagObservation()
		if err != nil {
			return err
		}
		if got.kind != want.kind || got.flagsKnown&want.mask != want.mask || got.flags&want.mask != want.value {
			return unsupportedCurrent("generated textured draw has a different or unknown %s profile", want.kind)
		}
	}
	alpha, err := state.reached(unitAlpha).alpha()
	if err != nil {
		return err
	}
	if alpha == nil || alpha.Flags != 0x12ed || alpha.Threshold != 0 {
		return unsupportedCurrent("generated textured draw requires its actual motion Alpha")
	}
	p, err := state.reached(unitTexturing).texturing()
	if err != nil {
		return err
	}
	if p == nil || p.ApplyMode != 2 || len(p.Textures) != 7 || len(p.ShaderTextures) != 0 {
		return unsupportedCurrent("generated textured draw has no reached seven-slot Texturing profile")
	}
	for i, d := range p.Textures {
		if i != 0 && d.Enabled {
			return unsupportedCurrent("generated textured draw reached another active Map")
		}
	}
	d := p.Textures[0]
	if !d.Enabled || d.UVSet != 0 || d.HasTransform {
		return unsupportedCurrent("generated textured draw requires its actual Base Map/UV0")
	}
	flags, known := d.mapFlags, d.mapFlagsKnown
	if d.currentMap != nil {
		if d.currentMap.terminal {
			return unsupportedCurrent("generated textured draw reached terminal Base Map")
		}
		flags, known = d.currentMap.flags, d.currentMap.flagsKnown
	} else if !d.mapFlagsObserved {
		return unsupportedCurrent("generated textured draw lacks the observed Map packed word")
	}
	if known&0x01ff != 0x01ff || flags&0x01ff != 0x13 || d.Clamp != 3 || d.Filter != 1 {
		return unsupportedCurrent("generated textured draw has a different or unknown Base Map profile")
	}
	if !d.sourceObserved && d.currentSource == nil {
		return unsupportedCurrent("generated textured draw has no established source pointer")
	}
	return nil
}
