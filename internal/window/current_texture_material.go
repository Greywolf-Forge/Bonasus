//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "texture.h"
*/
import "C"

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

type currentMapTextureMaterial struct {
	pool          *GeometryResidency
	effect        *nap.CurrentEffectObservation
	frame         currentTexturePositionFrame
	binding       *currentProjectedTextureBinding
	native        *C.x5_texture
	width, height int
}

func (p *GeometryResidency) prepareCurrentMapTextureMaterial(effect *nap.CurrentEffectObservation,
	frame currentTexturePositionFrame) (*currentMapTextureMaterial, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	binding, err := currentMapTextureAdmission(effect, frame, p.CurrentSourceTextureFormat)
	if err != nil {
		return nil, err
	}
	prepared := &currentMapTextureMaterial{pool: p, effect: effect, frame: frame, binding: binding}
	if binding == nil {
		return prepared, nil
	}
	prepared.native, err = p.currentSourceTextureNative(binding.source)
	if err != nil {
		return nil, err
	}
	resident, ok := binding.source.Resident().(interface {
		SourceTextureWidth() uint32
		SourceTextureHeight() uint32
	})
	if !ok {
		return nil, &nap.UnsupportedCurrent{Operation: "map texture resident has no actual allocation extent"}
	}
	width, height := resident.SourceTextureWidth(), resident.SourceTextureHeight()
	if width == 0 || height == 0 || width > math.MaxInt32 || height > math.MaxInt32 {
		return nil, errors.New("invalid actual map texture allocation extent")
	}
	prepared.width, prepared.height = int(width), int(height)
	return prepared, nil
}

func (p *GeometryResidency) bindCurrentType1Texture(part *spatialPart,
	effect *nap.CurrentEffectObservation, frame currentTexturePositionFrame) error {

	if skip, err := p.currentType1NonConsumer(part); err != nil || skip {
		return err
	}
	prepared, err := p.prepareCurrentMapTextureMaterial(effect, frame)
	if err != nil {
		return err
	}
	return p.w.bindCurrentMapTextureMaterial(part, prepared, frame)
}

func (p *GeometryResidency) currentType1NonConsumer(part *spatialPart) (bool, error) {
	if err := p.check(); err != nil {
		return false, err
	}
	if part == nil {
		return false, errors.New("Type1 receiver requires its actual draw part")
	}
	program := part.currentProgram
	if program == nil {
		return false, nil
	}
	if program.pool != p {
		return false, errors.New("Type1 receiver program belongs to another geometry owner")
	}
	if err := program.check(); err != nil {
		return false, err
	}
	if !program.same(part) {
		return false, errors.New("Type1 receiver lost its actual bound Shader lease")
	}
	return program.hasType1NonConsumerSelection(), nil
}

func (program *currentUnitProgram) hasType1NonConsumerSelection() bool {
	if program == nil || program.rawSkin == nil {
		return false
	}
	profile := program.rawSkin
	selection := profile.selection
	return selection.Shader != nil && selection.Technique != nil &&
		selection.Initialized && selection.Declaration != nil && profile.rows > 0
}

func (m *currentMapTextureMaterial) sameWrites(next *currentMapTextureMaterial, frame currentTexturePositionFrame) bool {
	if m == nil || next == nil {
		return false
	}
	if m == next {
		return true
	}
	if m.pool != next.pool || m.native != next.native || m.width != next.width || m.height != next.height || m.frame != frame || next.frame != frame {
		return false
	}
	a, b := m.binding, next.binding
	if a == nil || b == nil {
		return a == b
	}
	return a.source.SameSource(b.source) && a.format == b.format && a.filter == b.filter && a.clamp == b.clamp && a.uv == b.uv
}

func (w *Window) bindCurrentMapTextureMaterial(part *spatialPart,
	prepared *currentMapTextureMaterial, frame currentTexturePositionFrame) error {
	if err := w.check(); err != nil {
		return err
	}
	if part == nil || prepared == nil {
		return errors.New("map texture binding requires its actual material and prepared effect")
	}
	if prepared.pool != nil {
		if prepared.pool.w != w {
			return errors.New("map texture preparation belongs to a different Window")
		}
		if err := prepared.pool.check(); err != nil {
			return err
		}
	}
	binding, err := currentMapTextureBindingInFrame(prepared.binding, prepared.frame, frame)
	if err != nil {
		return err
	}

	if part.currentProgram != nil {
		if binding != nil {
			return &nap.UnsupportedCurrent{Operation: "selected RAW Unit program has no source-qualified Type1 receiver"}
		}
		return nil
	}
	if part.mesh == nil || part.material == nil {
		return errors.New("map texture receiver has no actual mesh/material")
	}
	if binding != nil {
		if prepared.pool == nil || prepared.native == nil {
			return errors.New("active map texture preparation has no actual renderer borrow")
		}
		native, err := prepared.pool.currentSourceTextureNative(binding.source)
		if err != nil {
			return err
		}
		if native != prepared.native {
			return errors.New("map texture preparation no longer names its actual native allocation")
		}
	}
	var tail nodeRef
	if chain := part.currentDecals; chain != nil {
		tail = chain.fog.material
	}
	if part.fixed != nil && part.fixed.shadow != part.material {
		tail = part.fixed.shadow
	}
	if part.mapFogBound && part.mapFogFrame == frame &&
		part.mapFogMaterial == part.material && part.mapFogTail == tail &&
		part.mapFogState.sameWrites(prepared, frame) {

		part.mapFogState = prepared
		return nil
	}
	part.invalidateWaterGround()

	part.mapFogBound = false
	if binding != nil {
		if err := bindSpatialTexture(part, "map_fog", cachedTexture{ref: prepared.native}); err != nil {
			return err
		}
		if tail != nil {
			if err := bindSpatialMaterialTexture(part, tail, "map_fog", "map_fog", cachedTexture{ref: prepared.native}); err != nil {
				return err
			}
		}
	}
	s := scene{w: w}
	if err := currentMapTextureUniforms(binding, func(name string, value float64) error {

		s.set(part.material, "set_shader_parameter", name, value)
		if tail != nil {
			s.set(tail, "set_shader_parameter", name, value)
		}
		return s.err
	}); err != nil {
		return err
	}
	part.mapFogBound, part.mapFogState, part.mapFogFrame = true, prepared, frame
	part.mapFogMaterial, part.mapFogTail = part.material, tail
	return nil
}
