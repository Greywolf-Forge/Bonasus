// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/assets"
)

func (p *EffectIssuer) SceneSkinTechnique(mounted *assets.EffectLibrary, name string, request uint32, validate func(*CurrentShaderTechnique) (bool, error)) (*CurrentShaderTechnique, error) {
	group, err := p.mountedShaderGroup(mounted, name)
	if err != nil || group == nil {
		return nil, err
	}
	return group.sceneSkinTechnique(request, validate)
}

func (group *currentShaderGroup) sceneSkinTechnique(request uint32, validate func(*CurrentShaderTechnique) (bool, error)) (*CurrentShaderTechnique, error) {
	t, err := group.sceneTechnique(request, validate)
	if err != nil {
		return nil, err
	}
	if !t.description.usesRenderState || t.description.usesLightState || t.description.bonesPerPartition == 0 {
		return nil, unsupportedCurrent("scene Skin requires a partitioned stage with inherited render state and named lighting")
	}
	return t, nil
}

func (group *currentShaderGroup) sceneTechnique(request uint32, validate func(*CurrentShaderTechnique) (bool, error)) (*CurrentShaderTechnique, error) {
	if validate == nil {
		return nil, errors.New("scene effect lacks its renderer validation")
	}
	candidates := group.implementations
	if uint64(request) < uint64(len(candidates)) && candidates[request] != nil {
		candidates = candidates[request : request+1]
	}
	for _, d := range candidates {
		if d == nil || d.technique == nil {
			continue
		}
		t := d.technique
		if t.description.softwareRequired || t.description.softwareFallback {
			return nil, unsupportedCurrent("scene effect requires a software processing transition")
		}
		ok, err := validate(t)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		return t, nil
	}
	return nil, unsupportedCurrent("scene effect has no supported implementation for request %#x", request)
}

type SceneSkinSelector func(name string, request uint32) (*CurrentShaderTechnique, error)

func (r *Rig) WithSceneSkins(selectStage SceneSkinSelector) (*Rig, error) {
	if r == nil || selectStage == nil {
		return nil, errors.New("scene Skin selection lacks its rig or stage reader")
	}
	out := r
	for i, skin := range r.skins {
		sh := &r.shapes[i]
		if skin == nil || sh.Shader == "" {
			continue
		}
		t, err := selectStage(sh.Shader, uint32(sh.ShaderImplementation))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", sh.Name, err)
		}
		if t == nil {
			continue
		}
		idx := skin.indexed
		if idx == nil {
			if r.geometry == nil || r.sourceData == nil {
				return nil, errors.New("named scene Skin lost the authored geometry")
			}
			idx, err = plotPartition(r.sourceData, r.geometry, skin.instance, sh)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", sh.Name, err)
			}
		}
		for _, block := range idx.source.Partitions {
			if uint32(len(block.Bones)) > t.description.bonesPerPartition {
				return nil, fmt.Errorf("scene partition has %d bones, technique admits %d", len(block.Bones), t.description.bonesPerPartition)
			}
		}
		if out == r {
			view := *r
			view.skins = slices.Clone(r.skins)
			out = &view
		}
		selected := *idx
		selected.technique = t
		bound := *skin
		bound.indexed = &selected
		out.skins[i] = &bound
	}
	return out, nil
}

func (r *InlineRig) WithSceneSkins(selectStage SceneSkinSelector) (*InlineRig, error) {
	view, err := r.rig.WithSceneSkins(selectStage)
	if err != nil || view == r.rig {
		return r, err
	}
	channels := *r
	channels.rig = view
	return &channels, nil
}

func (p *Pose) SceneSkin(index int) *CurrentShaderTechnique {
	if p == nil || p.current != nil || p.rig == nil || index < 0 || index >= len(p.rig.skins) {
		return nil
	}
	if skin := p.rig.skins[index]; skin != nil && skin.indexed != nil {
		return skin.indexed.technique
	}
	return nil
}
