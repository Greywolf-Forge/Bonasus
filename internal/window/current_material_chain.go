//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/silvestris"
)

func currentDecalEnvironmentLayout(sh *nap.RestShape, part *spatialPart) error {
	chain := part.currentDecals
	if chain == nil || len(sh.TextureFiles) <= 3 || sh.TextureFiles[3] == "" {
		return nil
	}
	if sh.Texturing == nil || len(sh.Texturing.Textures) <= 3 {
		return unboundCurrentEnvironment("GLOSS has no source descriptor")
	}
	base := chain.base.UVSet
	if sh.Texturing.Textures[0].UVSet != base || sh.Texturing.Textures[3].UVSet != base {
		return unboundCurrentEnvironment("combined GLOSS needs the qualified shared UV set")
	}
	for _, pass := range chain.passes {
		if pass.descriptor.UVSet != base {
			return unboundCurrentEnvironment("combined DECAL needs the qualified shared UV set")
		}
	}
	return nil
}

type currentDecalLinks struct {
	base, decal, fog, environment, glow nodeRef
	active                              bool
}

func (part *spatialPart) decalLinks(environment bool) (currentDecalLinks, bool) {
	chain := part.currentDecals
	if chain == nil || chain.baseSource == nil || len(chain.passes) != 1 {
		return currentDecalLinks{}, false
	}
	pass := &chain.passes[0]
	if pass.slot != 6 || (pass.enabled && pass.material == nil) {
		return currentDecalLinks{}, false
	}
	next := currentDecalLinks{base: part.material, decal: pass.material, fog: chain.fog.material, active: pass.enabled}
	if environment {
		next.environment = part.currentEnvironment.material
		if g := part.currentEnvironment.glow; g != nil {
			next.glow = g.material
		}
	}
	return next, true
}

func linkCurrentMaterialPasses(s *scene, part *spatialPart, environment bool) error {
	if part.material == nil {
		return errors.New("CURRENT material chain has no native BASE")
	}
	if environment && (part.currentEnvironment == nil || part.currentEnvironment.material == nil) {
		return errors.New("CURRENT material chain has no native ENV")
	}
	var next currentDecalLinks
	if chain := part.currentDecals; chain != nil {
		if silvestris.X2() && s.err == nil && s.nativeGuard == nil {
			if links, ok := part.decalLinks(environment); ok {
				if links == chain.links {
					if part.currentEnvironment != nil {
						part.currentEnvironment.linked = environment
					}
					return nil
				}
				next = links
			}
		}

		chain.links = currentDecalLinks{}
	}
	previous := part.material
	if chain := part.currentDecals; chain != nil {
		active := 0
		for i := range chain.passes {
			pass := &chain.passes[i]
			if !pass.enabled {
				continue
			}
			if pass.material == nil {
				return errors.New("CURRENT material chain has no native DECAL")
			}
			active++
			s.set(previous, "set_next_pass", pass.material)
			previous = pass.material
		}
		if chain.fog.material != nil && active != 0 {
			s.set(previous, "set_next_pass", chain.fog.material)
			previous = chain.fog.material
		}
		s.set(part.material, "set_shader_parameter", "current_split_fog", active != 0 || chain.fog.material == nil)
	}
	if environment {
		s.set(previous, "set_next_pass", part.currentEnvironment.material)
		previous = part.currentEnvironment.material
		if g := part.currentEnvironment.glow; g != nil && g.tail.code != "" {
			if g.material == nil {
				return errors.New("CURRENT pass chain lost its GLOW material")
			}
			s.set(previous, "set_next_pass", g.material)
			previous = g.material
		}
	}
	s.set(previous, "set_next_pass", nodeRef(nil))
	if s.err != nil {
		return s.err
	}
	if part.currentEnvironment != nil {
		part.currentEnvironment.linked = environment
	}
	if part.currentDecals != nil {
		part.currentDecals.links = next
	}
	return nil
}
