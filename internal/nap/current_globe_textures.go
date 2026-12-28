// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

func (c *currentGlobeCap) texturing() (*NIFTexturingPropertyRaw, error) {
	if c == nil || c.tree == nil || !c.tree.valid(c.overlay) {
		return nil, errors.New("cap has no physical overlay")
	}
	state, e := c.tree.nodes[c.overlay].unitLocalProperties()
	if e != nil {
		return nil, e
	}
	_, ref, e := state.first("NiTexturingProperty")
	if e != nil {
		return nil, e
	}
	if !ref.present() {
		return nil, errors.New("cap overlay has no local Texturing property")
	}
	return ref.texturing()
}
func (c *currentGlobeCap) assignIce(p CurrentGlobeInputs) error {
	if p.WrapY == nil {
		return unsupportedCurrent("globe textures: need vertical wrapping")
	}
	wy, e := p.WrapY()
	if e != nil {
		return e
	}
	tag := "ART_GLOBEVIEW_ICECAP_SOUTH"
	if wy {
		tag = "ART_GLOBEVIEW_ICECAP_EAST"
		if c.first {
			tag = "ART_GLOBEVIEW_ICECAP_WEST"
		}
	} else if c.first {
		tag = "ART_GLOBEVIEW_ICECAP_NORTH"
	}
	if p.MiscPath == nil {
		return unsupportedCurrent("globe textures: missing art path")
	}
	path, e := p.MiscPath(tag)
	if e != nil {
		return e
	}
	property, e := c.texturing()
	if e != nil {
		return e
	}
	if len(property.Textures) == 0 || !property.Textures[0].Enabled {
		return errors.New("globe textures: missing base map")
	}
	if p.FileTexture == nil {
		return unsupportedCurrent("globe textures: missing file texture loader")
	}
	texture, e := p.FileTexture(path)
	if e != nil {
		return e
	}
	return property.Textures[0].SetCurrentSourceTexture(texture)
}
func globeMap(ref CurrentSourceTextureReference, uv, clamp, filter uint32, transform *NIFTextureTransformRaw) (NIFTextureDescriptorRaw, error) {
	return NewCurrentTextureMap(ref, uv, clamp, filter, transform)
}
func replaceGlobeMap(p *NIFTexturingPropertyRaw, slot int, value NIFTextureDescriptorRaw) error {
	return p.ReplaceCurrentTextureMap(slot, &value)
}
func (c *currentGlobeCap) assignFog(p CurrentGlobeInputs) (err error) {
	var transform NIFTextureTransformRaw
	var fog, base NIFTextureDescriptorRaw
	var property *NIFTexturingPropertyRaw
	defer func() {
		err = keepGlobeMapLocals(err, []*NIFTexturingPropertyRaw{property},
			[]*NIFTextureDescriptorRaw{&base, &fog}, []*NIFTextureTransformRaw{&transform})
	}()
	if p.FogTexture == nil || p.TextureDimension == nil {
		return unsupportedCurrent("globe textures: missing fog texture dimensions")
	}
	ref, e := p.FogTexture()
	if e != nil {
		return e
	}
	width, e := p.TextureDimension(ref, false)
	if e != nil {
		return e
	}
	fw := float32(width)
	ref, e = p.FogTexture()
	if e != nil {
		return e
	}
	height, e := p.TextureDimension(ref, true)
	if e != nil {
		return e
	}
	fh := float32(height)
	if p.MapWidth == nil {
		return unsupportedCurrent("globe textures: missing map width")
	}
	w, e := p.MapWidth()
	if e != nil {
		return e
	}
	mw := float32(int32(uint32(w) * 4))
	if p.MapHeight == nil {
		return unsupportedCurrent("globe textures: missing map height")
	}
	h, e := p.MapHeight()
	if e != nil {
		return e
	}
	mh := float64(int32(uint32(h) * 4))
	invx := pc24.Div(1, float64(fw))
	invy := float32(pc24.Div(1, float64(fh)))
	rx := float32(pc24.Mul(invx, float64(mw)))
	ry := float32(pc24.Mul(float64(invy), mh))
	if p.WrapX == nil {
		return unsupportedCurrent("globe textures: need horizontal wrapping")
	}
	wx, e := p.WrapX()
	if e != nil {
		return e
	}
	raw := NIFTextureTransformRaw{Scale: NIFVec2{1, 1}}
	if wx {
		if c.first {
			raw.Scale = NIFVec2{rx, invy}
		} else {
			raw.Scale = NIFVec2{-rx, -invy}
			raw.Offset = NIFVec2{rx, ry}
		}
	} else {
		raw.Rotation = math.Float32frombits(0x3fc90fdb)
		if c.first {
			raw.Scale = NIFVec2{ry, float32(invx)}
			raw.Offset.Y = float32(pc24.Sub(1, float64(rx)))
		} else {
			raw.Scale = NIFVec2{-ry, -float32(invx)}
			raw.Offset.X = ry
		}
	}
	transform, e = newCurrentTextureTransform(raw)
	if e != nil {
		return e
	}
	property, e = c.texturing()
	if e != nil {
		return e
	}

	ref, e = p.FogTexture()
	if e != nil {
		return e
	}
	fog, e = globeMap(ref, 2, 3, 1, &transform)
	if e != nil {
		return e
	}
	base, e = globeMap(c.originalTexture.Borrow(), 1, 3, 1, nil)
	if e != nil {
		return e
	}
	if e = replaceGlobeMap(property, 0, base); e != nil {
		return e
	}
	return replaceGlobeMap(property, 1, fog)
}
