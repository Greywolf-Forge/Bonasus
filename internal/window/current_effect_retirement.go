//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

func (p *GeometryResidency) RetireCurrentEffect(effect nap.CurrentEffectReference) error {
	if err := p.check(); err != nil {
		return err
	}
	kind, err := effect.Kind()
	if err != nil {
		return err
	}
	if kind == nap.DynamicTextureEffect {
		return nil
	}
	if err := p.w.releaseCurrentLightEffect(effect); err != nil {
		return err
	}

	s := scene{w: p.w}
	err = p.w.retireCurrentLightMaterials(effect, func(part *spatialPart, name string, value vec3) error {
		part.currentParameter(&s, name, value)
		return s.err
	})
	if err != nil {
		p.w.invalidateCurrentLightHistory(err)
		return err
	}
	p.w.completeCurrentLightEffectRetirement(effect)
	return nil
}

func (w *Window) retireCurrentLightMaterials(effect nap.CurrentEffectReference, write func(*spatialPart, string, vec3) error) error {
	kind, err := effect.Kind()
	if err != nil {
		return err
	}
	switch kind {
	case nap.DynamicDirectionalLight, nap.DynamicAmbientLight, nap.DynamicPointLight, nap.DynamicSpotLight:
	default:
		return &nap.UnsupportedCurrent{Operation: "CURRENT Window has no qualified material receiver for this NiLight kind"}
	}
	if effect.Provenance().IsNull() {
		return &nap.UnsupportedCurrent{Operation: "CURRENT light retirement has no physical provenance"}
	}
	return w.visitCurrentLightParts(func(part *spatialPart) error {
		current := part.currentLight
		if !current.owner.Matches(effect) && !current.pending.Matches(effect) {
			return nil
		}

		if kind != nap.DynamicDirectionalLight {
			return &nap.UnsupportedCurrent{Operation: "CURRENT Window has no qualified material receiver for this NiLight kind"}
		}
		current.initialized = false
		prefix := "current_light_"
		if part.currentProgram != nil {
			prefix = "unit_light_"
		}
		for _, suffix := range []string{"ambient", "diffuse"} {
			if err := write(part, prefix+suffix, vec3{}); err != nil {
				return err
			}
		}
		if current.specularProgram && part.currentProgram == nil {
			if err := write(part, "current_light_specular", vec3{}); err != nil {
				return err
			}
		}

		current.owner, current.pending = nap.CurrentEffectProvenance{}, nap.CurrentEffectProvenance{}
		return nil
	})
}

func (w *Window) visitCurrentLightParts(visit func(*spatialPart) error) error {
	visitFigure := func(figure *spatialFigure) error {
		for i := range figure.parts {
			part := &figure.parts[i]
			if part.material != nil && part.currentLight != nil {
				if err := visit(part); err != nil {
					return err
				}
			}
		}
		return nil
	}
	var visitModel func(*plotModelFigure) error
	visitModel = func(model *plotModelFigure) error {
		if err := visitFigure(&model.spatialFigure); err != nil {
			return err
		}
		if model.alternate != nil {
			return visitModel(model.alternate)
		}
		return nil
	}
	for land := range w.liveLands {
		if land.units == nil {
			continue
		}
		for _, figure := range land.units.figures {
			if err := visitFigure(figure); err != nil {
				return err
			}
		}
		for _, city := range land.units.structures {
			if len(city.secondary) > 0 {
				if err := visitFigure(&city.figure); err != nil {
					return err
				}
			}
		}
		for _, nodes := range land.units.plotOwners {
			if nodes.current != nil {
				if err := visitFigure(&nodes.current.effects); err != nil {
					return err
				}
			}
			for _, model := range nodes.models {
				if err := visitModel(model); err != nil {
					return err
				}
			}
		}

		for _, flag := range land.units.flags {
			if err := visitFigure(&flag.body); err != nil {
				return err
			}
		}
	}

	for _, target := range w.privateSceneTargets {
		if err := visitFigure(&target.figure); err != nil {
			return err
		}
	}
	return nil
}
