// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

func (s *CurrentTree) RetireCurrentImport(wrapper int, origin *CurrentImport, retireRuntime func(CurrentRuntime) error) error {
	if s == nil || origin == nil || origin.tree != s || !s.valid(wrapper) || s.nodes[wrapper].parent >= 0 {
		return errors.New("CURRENT retirement lacks its detached physical root")
	}
	if wrapper == origin.root {
		if s.nodes[wrapper].origin != origin {
			return errors.New("CURRENT retirement root lost its actual import")
		}
	} else if !s.IsNode(wrapper) || s.nodes[wrapper].origin != nil {
		return errors.New("CURRENT retirement wrapper is not its generated physical Node")
	}
	imported := slices.Index(s.imports, origin)
	if imported < 0 || origin.actor != nil || origin.managed != nil {
		return unsupportedCurrent("CURRENT retirement requires the sole adopted import owner")
	}
	owned := make(map[int]bool)
	ownedNodes := make(map[*plotCurrentAV]bool)
	var admit func(int) error
	admit = func(id int) error {
		if !s.valid(id) || owned[id] {
			return errors.New("CURRENT retirement has an invalid/cyclic physical child")
		}
		n := s.nodes[id]
		if n.effectSnapshot {
			return unsupportedCurrent("CURRENT snapshot cannot retire a live physical import")
		}
		if id != wrapper && n.origin != origin {
			return unsupportedCurrent("CURRENT retirement reached a separately owned child")
		}
		owned[id] = true
		ownedNodes[n] = true
		for _, child := range n.children {
			if child >= 0 {
				if !s.valid(child) || s.nodes[child].parent != id {
					return errors.New("CURRENT retirement child has a different parent")
				}
				if err := admit(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := admit(wrapper); err != nil {
		return err
	}
	if !owned[origin.root] {
		return errors.New("CURRENT wrapper does not own its import root")
	}
	for id, n := range s.nodes {
		if n == nil {
			continue
		}
		if n.origin == origin && !owned[id] {
			return unsupportedCurrent("CURRENT retirement lacks ownership of a detached imported AV")
		}
		if owned[id] {
			for _, target := range n.effectTargets {
				if !ownedNodes[target] {
					return unsupportedCurrent("CURRENT retirement requires the full foreign DynamicEffect reference closure")
				}
			}
			continue
		}
		for _, child := range n.children {
			if owned[child] {
				return errors.New("CURRENT retirement has a second external parent")
			}
		}

		for _, ref := range n.effectLinks.references() {
			if ownedNodes[ref.node] {
				return unsupportedCurrent("CURRENT retirement requires a foreign Node effect-list owner")
			}
		}
		for _, object := range n.effectExclusions {
			if owned[object] {
				return unsupportedCurrent("CURRENT retirement requires a foreign exclusion-list owner")
			}
		}
		for _, ref := range n.lightBinding.objects {
			if ownedNodes[ref.node] {
				return unsupportedCurrent("CURRENT retirement has a retained foreign light-state reference")
			}
		}
		for _, list := range [][]CurrentEffectReference{n.lightBinding.projectedLights, n.lightBinding.projected, {n.lightBinding.fogMap}} {
			for _, ref := range list {
				if ownedNodes[ref.node] {
					return unsupportedCurrent("CURRENT retirement has a retained foreign texture-effect reference")
				}
			}
		}
		if n.environment.known && ownedNodes[n.environment.effect.node] {
			return unsupportedCurrent("CURRENT retirement has a retained foreign environment reference")
		}
	}
	var release func(int) error
	release = func(id int) error { return s.retireCurrentAV(id, release) }
	if err := release(wrapper); err != nil {
		return err
	}
	if origin.runtime != nil {
		if retireRuntime == nil {
			return unsupportedCurrent("retired CURRENT namespace lacks its typed runtime release")
		}
		if err := retireRuntime(origin.runtime); err != nil {
			return err
		}
	}
	s.imports = slices.Delete(s.imports, imported, imported+1)
	if s.root == wrapper {
		s.root = -1
	}
	*origin = CurrentImport{tree: s, root: -1}
	return nil
}

func (s *CurrentTree) retireCurrentAV(id int, release func(int) error) error {
	n := s.nodes[id]
	if n.textureEffect() {

		return unsupportedCurrent("reached NiTextureEffect destructor requires its actual SourceTexture terminal release")
	}
	if s.IsNode(id) {

		if !n.effectLinksObserved {
			return unsupportedCurrent("reached Node destructor has no observed physical effect list")
		}
		if err := clearCurrentNodeEffectLinks(n, func(ref CurrentEffectReference) error {
			if _, _, err := ref.Resolve(); err != nil {
				return err
			}
			return detachCurrentEffectTarget(ref, n)
		}); err != nil {
			return err
		}
		n.capturedLights = nil
		for slot := 0; slot < len(n.children); slot++ {
			child := n.children[slot]
			if child < 0 {
				continue
			}
			if err := s.Detach(child); err != nil {
				return err
			}
			if err := release(child); err != nil {
				return err
			}
		}
	}
	if n.dynamicLight() {

		for len(n.effectTargets) != 0 {
			if err := detachCurrentEffectTarget(CurrentEffectReference{node: n}, n.effectTargets[0]); err != nil {
				return err
			}
		}
		n.effectExclusions = nil
	}
	if n.skin != nil {
		if err := s.SetGeometrySkin(id, nil); err != nil {
			return err
		}
	}
	if n.shape != nil && n.shape.currentData != nil && n.shape.currentData.Resident() != nil {
		return unsupportedCurrent("reached Geometry destructor requires its actual resident renderer retirement")
	}

	if err := n.retirePropertyAdmission(); err != nil {
		return err
	}

	s.nodes[id] = nil
	return nil
}

func (n *plotCurrentAV) retirePropertyAdmission() error {
	state, err := n.unitLocalProperties()
	if err != nil {
		return err
	}
	for _, ref := range state.local {
		kind, err := ref.kind()
		if err != nil {
			return err
		}
		if kind != "NiTexturingProperty" {
			continue
		}
		p, err := ref.texturing()
		if err != nil {
			return err
		}
		if err := texturePropertyRetirementAdmission(p); err != nil {
			return err
		}
	}
	return nil
}

func texturePropertyRetirementAdmission(p *NIFTexturingPropertyRaw) error {
	if p == nil {
		return nil
	}
	reached := func(d NIFTextureDescriptorRaw) error {
		if !d.Enabled {
			return nil
		}
		if d.sourceObserved || d.currentSource == nil {
			return unsupportedCurrent("reached Map retirement has no established live source pointer")
		}
		if !d.currentSource.Borrow().IsNull() {
			return unsupportedCurrent("reached Texturing property retirement needs physical Map/reference terminal order")
		}
		return nil
	}
	for _, d := range p.Textures {
		if err := reached(d); err != nil {
			return err
		}
	}
	for _, d := range p.ShaderTextures {
		if err := reached(d.Texture); err != nil {
			return err
		}
	}
	return nil
}
