// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type CurrentGeneratedColorDraw struct {
	Shape     RestShape
	Transform [12]float64
	Positions []NIFVec3
	Colors    []NIFVec4
	Indices   []int32
}

func (s *CurrentTree) GeneratedColorDraw(root, object int, eye NIFVec3, basis NIFMatrix3Raw, projections ...CurrentCullProjection) (CurrentGeneratedColorDraw, error) {
	var out CurrentGeneratedColorDraw
	if s == nil || !s.valid(root) || !s.valid(object) {
		return out, errors.New("generated draw has no live CURRENT root/Geometry")
	}
	n := s.nodes[object]
	if n.origin != nil || n.shape == nil || n.skin != nil || n.shader != nil {
		return out, unsupportedCurrent("generated color draw reached an imported/selected/Skin geometry")
	}
	d := n.shape.currentData
	if d == nil || !d.private || d.sourceRecord != -1 || d.Resident() != nil {
		return out, unsupportedCurrent("generated color draw requires its private dynamic Data owner")
	}
	state := n.unitProperties
	if state == nil || !state.prepared {
		return out, unsupportedCurrent("generated color draw has no reached Properties state")
	}
	_, shade, err := state.first("NiShadeProperty")
	if err != nil {
		return out, err
	}
	_, color, err := state.first("NiVertexColorProperty")
	if err != nil {
		return out, err
	}
	shadeFlags, err := shade.propertyFlagObservation()
	if err != nil {
		return out, err
	}
	colorFlags, err := color.propertyFlagObservation()
	if err != nil {
		return out, err
	}
	if shadeFlags.kind != "NiShadeProperty" || shadeFlags.flagsKnown != 0xffff || shadeFlags.flags != 0 ||
		colorFlags.kind != "NiVertexColorProperty" || colorFlags.flagsKnown != 0xffff || colorFlags.flags != 8 {
		return out, unsupportedCurrent("generated color draw requires actual flat/unlit vertex-color properties")
	}
	if err = generatedColorDefaultConsumers(state); err != nil {
		return out, err
	}
	out.Shape = n.currentShape()
	out.Shape.Object = uint32(object)

	if err = projectCurrentRasterFields(&out.Shape, state); err != nil {
		return out, err
	}
	if out.Shape.Alpha, err = state.reached(unitAlpha).alpha(); err != nil {
		return out, err
	}
	if out.Shape.Alpha == nil {
		return out, errors.New("generated color draw lost its physical Alpha property")
	}
	out.Transform, err = s.generatedDrawTransform(root, object, eye, basis, projections...)
	if err != nil {
		return out, err
	}
	data := out.Shape.Data
	count := len(data.TriangleIndices)
	if count == 0 || count%3 != 0 || count > math.MaxInt32 || len(data.VertexColors) != len(data.Vertices) {
		return out, errors.New("generated flat draw has incomplete streams or exceeds native index ABI")
	}
	out.Positions = make([]NIFVec3, count)
	out.Colors = make([]NIFVec4, count)
	out.Indices = make([]int32, count)
	for triangle := 0; triangle < count; triangle += 3 {
		first := int(data.TriangleIndices[triangle])
		if first >= len(data.Vertices) {
			return CurrentGeneratedColorDraw{}, errors.New("generated flat first index is outside Data")
		}
		color := data.VertexColors[first]
		for corner := range 3 {
			at := triangle + corner
			index := int(data.TriangleIndices[at])
			if index >= len(data.Vertices) {
				return CurrentGeneratedColorDraw{}, errors.New("generated flat index is outside Data")
			}
			out.Positions[at], out.Colors[at], out.Indices[at] = data.Vertices[index], color, int32(at)
		}
	}
	out.Shape.Positions = out.Positions
	return out, nil
}

func generatedColorDefaultConsumers(state *currentUnitProperties) error {
	material, err := state.reached(unitMaterial).material()
	if err != nil {
		return err
	}
	if material == nil {
		return unsupportedCurrent("generated color draw has no observed Material default")
	}
	value := *material
	value.current = nil
	if value != (NIFMaterialPropertyRaw{Ambient: NIFVec3{.5, .5, .5}, Diffuse: NIFVec3{.5, .5, .5}, Glossiness: 4, Alpha: 1}) {
		return unsupportedCurrent("generated color draw reached a nondefault Material consumer")
	}
	ref := state.reached(unitTexturing)
	texturing, err := ref.texturing()
	if err != nil {
		return err
	}
	flags, err := ref.propertyFlagObservation()
	if err != nil {
		return err
	}
	if texturing == nil || flags.kind != "NiTexturingProperty" || flags.flagsKnown&0x0fff != 0x0fff ||
		flags.flags&0x0fff != 4 || texturing.ApplyMode != 2 || len(texturing.Textures) != 7 || len(texturing.ShaderTextures) != 0 {
		return unsupportedCurrent("generated color draw has no observed empty Texturing default")
	}
	for _, texture := range texturing.Textures {
		if texture.Enabled {
			return unsupportedCurrent("generated color draw reached an active texture Map")
		}
	}
	return nil
}
