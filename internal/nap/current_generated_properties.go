// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

type CurrentGeneratedProperty = CurrentPropertyReference

func cloneGeneratedTexturing(p *NIFTexturingPropertyRaw) *NIFTexturingPropertyRaw {
	if p == nil {
		return nil
	}
	v := *p
	v.Textures = slices.Clone(v.Textures)
	v.ShaderTextures = slices.Clone(v.ShaderTextures)
	return &v
}
func (s *CurrentTree) AttachGeneratedProperty(object int, p *CurrentGeneratedProperty) error {
	if p == nil {
		return errors.New("generated property attachment has no physical receiver")
	}
	return s.AttachPropertyReference(object, *p)
}

func (r currentUnitPropertyRef) rasterPayload() (*NIFPropertyRaw, error) {
	if r.generated != nil {
		p := r.generated
		return &NIFPropertyRaw{Type: p.kind, ZBuffer: p.depth, Stencil: p.stencil, Specular: p.specular}, nil
	}
	if r.physicalProperty() != nil || r.observation != nil {
		return r.defaultRasterPayload()
	}
	if r.origin == nil {
		return nil, nil
	}
	if value := r.origin.unitRasters[r.record]; value != nil {
		return value, nil
	}
	kind, err := r.kind()
	if err != nil {
		return nil, err
	}
	if kind != "NiZBufferProperty" && kind != "NiStencilProperty" && kind != "NiSpecularProperty" {
		return nil, errors.New("CURRENT raster getter has another physical type")
	}
	value, err := DecodeNIFPropertyRaw(r.origin.rig.sourceData, r.origin.rig.geometry.Header, r.origin.rig.geometry.Walk.Records[r.record])
	if err != nil {
		return nil, err
	}
	if r.origin.unitRasters == nil {
		r.origin.unitRasters = make(map[int32]*NIFPropertyRaw)
	}
	r.origin.unitRasters[r.record] = &value
	return &value, nil
}
func (r currentUnitPropertyRef) vertexPayload() (*VertexColorMode, error) {
	if r.generated != nil {
		if r.generated.vertex != nil {
			return r.generated.vertex, nil
		}
		if r.generated.kind == "NiVertexColorProperty" {
			return &VertexColorMode{Flags: r.generated.flags, Vertex: uint32(r.generated.flags>>3) & 3, Light: uint32(r.generated.flags) & 1}, nil
		}
		return nil, errors.New("generated VertexColor has another physical type")
	}
	if r.physicalProperty() != nil || r.observation != nil {
		value, err := r.propertyFlagObservation()
		if err != nil {
			return nil, err
		}
		if value.kind != "NiVertexColorProperty" || value.flagsKnown != 0xffff {
			return nil, unsupportedCurrent("default VertexColor has incomplete physical flags")
		}
		return &VertexColorMode{Flags: value.flags, Vertex: uint32(value.flags>>3) & 3, Light: uint32(value.flags) & 1}, nil
	}
	if r.origin == nil {
		return nil, nil
	}
	kind, err := r.kind()
	if err != nil || kind != "NiVertexColorProperty" {
		return nil, errors.New("CURRENT vertex property has another physical type")
	}
	return r.origin.rig.geometry.Walk.Records[r.record].VertexColor, nil
}

func (s *CurrentTree) DisableGeometryDepth(root int) error {
	return s.walkUnitProperties(root, func(id int, n *plotCurrentAV, state *currentUnitProperties) error {
		if n.shape == nil {
			return nil
		}
		_, ref, err := state.first("NiZBufferProperty")
		if err != nil {
			return err
		}
		if !ref.present() {
			p, err := s.effects.NewCurrentProperty("NiZBufferProperty")
			if err != nil {
				return err
			}
			if err = s.AttachGeneratedProperty(id, &p); err != nil {
				return keepGeneratedPropertyLocals(err, &p)
			}
			ref = p.ref
		}
		return (CurrentPropertyReference{ref: ref}).MaskFlags(0xfffc, 0)
	})
}
func cloneCurrentRaster(p *NIFPropertyRaw) *NIFPropertyRaw {
	if p == nil {
		return nil
	}
	v := *p
	if p.ZBuffer != nil {
		x := *p.ZBuffer
		v.ZBuffer = &x
	}
	if p.Stencil != nil {
		x := *p.Stencil
		v.Stencil = &x
	}
	if p.Specular != nil {
		x := *p.Specular
		v.Specular = &x
	}
	return &v
}

func projectCurrentRasterFields(shape *RestShape, state *currentUnitProperties) error {

	for _, slot := range []int{unitSpecular, unitDepth, unitStencil} {
		ref := state.reached(slot)
		if !ref.present() {
			continue
		}
		var raw NIFPropertyRaw
		if ref.generated == nil && (ref.physicalProperty() != nil || ref.observation != nil) {
			var err error
			raw, err = ref.defaultRasterValue()
			if err != nil {
				return err
			}
		} else {
			borrowed, err := ref.rasterPayload()
			if err != nil {
				return err
			}
			if borrowed == nil {
				return errors.New("CURRENT raster state has no payload")
			}
			raw = *borrowed
		}
		switch slot {
		case unitSpecular:
			shape.Specular = raw.Specular
		case unitDepth:
			shape.Raster.Depth = raw.ZBuffer
		case unitStencil:
			shape.Raster.Stencil = raw.Stencil
		}
	}
	if ref := state.reached(unitVertex); ref.present() {
		v, err := ref.vertexPayload()
		if err != nil {
			return err
		}
		shape.Raster.Vertex = v
	}
	return nil
}

func projectCurrentRaster(shape *RestShape, state *currentUnitProperties) error {
	if err := projectCurrentRasterFields(shape, state); err != nil {
		return err
	}
	if err := requireCurrentSmoothShade(state.reached(unitShade)); err != nil {
		return err
	}
	return nil
}

func requireCurrentSmoothShade(ref currentUnitPropertyRef) error {
	if !ref.present() {
		return nil
	}
	if ref.generated != nil {
		if ref.generated.flags&1 == 0 {
			return unsupportedCurrent("generated NiShadeProperty flat shading requires its actual CURRENT draw lowering")
		}
		return nil
	}
	value, err := ref.propertyFlagObservation()
	if err != nil {
		return err
	}
	if value.kind != "NiShadeProperty" || value.flagsKnown&1 == 0 {
		return unsupportedCurrent("Shade requires its known smooth-shading field")
	}
	if value.flags&1 == 0 {
		return unsupportedCurrent("NiShadeProperty flat shading requires its actual CURRENT draw lowering")
	}
	return nil
}
