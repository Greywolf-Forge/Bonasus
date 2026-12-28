//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "math"

type rigidMaterialUniforms struct {
	unitBase                          *residentUnitBase
	clip                              [4]uint32
	hasClip                           bool
	material, decal, fog, environment nodeRef
	opacity                           uint32
	emission                          [3]uint32
	hasOpacity, hasEmission           bool
	lights                            []rigidLightUniforms
}

type rigidLightUniforms struct {
	direction, ambient, diffuse [3]float32
	valid                       bool
}

func (l *rigidLightUniforms) matches(direction, ambient, diffuse [3]float32) bool {
	return l.valid && l.direction == direction && l.ambient == ambient && l.diffuse == diffuse
}

func (part *spatialPart) selectRigidUniforms(enabled bool) {
	var decal, fog, environment nodeRef
	if chain := part.currentDecals; chain != nil {
		if chain.published && chain.baseSource != nil && len(chain.passes) == 1 {
			decal, fog = chain.passes[0].material, chain.fog.material
		} else {
			enabled = false
		}
	}
	if pass := part.currentEnvironment; pass != nil {
		environment = pass.material
		enabled = enabled && pass.published
	}
	if !enabled || part.material == nil || part.currentProgram != nil {
		part.rigidUniforms = nil
		return
	}

	if h := part.rigidUniforms; h == nil || h.material != part.material || h.decal != decal || h.fog != fog || h.environment != environment {
		part.rigidUniforms = &rigidMaterialUniforms{material: part.material, decal: decal, fog: fog, environment: environment}
	}

	if part.currentLight != nil {
		part.rigidUniforms.hasEmission = false
	}
}

func (part *spatialPart) publishRigidOpacity(s *scene, alpha float32) {
	h, word := part.rigidUniforms, math.Float32bits(alpha)
	if h != nil && h.hasOpacity && h.opacity == word {
		return
	}
	part.currentParameter(s, "opacity", float64(alpha))
	if h != nil {
		h.opacity, h.hasOpacity = word, s.err == nil
	}
}

func (part *spatialPart) publishRigidEmission(s *scene, value vec3) {
	h := part.rigidUniforms
	words := [3]uint32{math.Float32bits(value.X), math.Float32bits(value.Y), math.Float32bits(value.Z)}
	if h != nil && h.hasEmission && h.emission == words {
		return
	}
	part.currentParameter(s, "current_emissive", value)
	if h != nil {
		h.emission, h.hasEmission = words, s.err == nil
	}
}
