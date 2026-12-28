// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
)

type CurrentEffectReference struct {
	node        *plotCurrentAV
	observation *CurrentEffectObservation
}

func (s *CurrentTree) EffectReference(object int) (CurrentEffectReference, error) {
	if _, err := s.EffectKind(object); err != nil {
		return CurrentEffectReference{}, err
	}
	ref := CurrentEffectReference{node: s.nodes[object]}
	if _, _, err := ref.Resolve(); err != nil {
		return CurrentEffectReference{}, err
	}
	return ref, nil
}

func (r CurrentEffectReference) Resolve() (*CurrentTree, int, error) {
	if r.observation != nil || r.node != nil && r.node.effectSnapshot {
		return nil, -1, unsupportedCurrent("CURRENT effect snapshot is not a live physical reference")
	}
	if _, err := r.kind(); err != nil {
		return nil, -1, err
	}
	tree, object, err := r.retainedOwner()
	if err != nil {
		return nil, -1, err
	}
	identity, err := r.identity()
	if err != nil {
		return nil, -1, err
	}
	if tree.effects != identity.issuer {
		return nil, -1, errors.New("CURRENT effect reference has a foreign process owner")
	}
	return tree, object, nil
}

func (r CurrentEffectReference) Observe() (*CurrentEffectObservation, error) {
	if _, _, err := r.Resolve(); err != nil {
		return nil, err
	}
	return observeCurrentEffect(r)
}

func (s *CurrentTree) CurrentNodeEffectReferences(object int) ([]CurrentEffectReference, error) {
	links, err := s.currentNodeEffects(object)
	if err != nil {
		return nil, err
	}
	if len(s.nodes[object].capturedLights) != 0 {
		return nil, unsupportedCurrent("CURRENT Node has captured physical lights; use CurrentCapturedLights")
	}
	result := make([]CurrentEffectReference, 0, len(links))
	for _, ref := range links {
		if _, _, err := ref.Resolve(); err != nil {
			return nil, err
		}
		result = append(result, ref)
	}
	return result, nil
}

func (s *CurrentTree) CurrentNodeEffectObservations(object int) ([]*CurrentEffectObservation, error) {
	links, err := s.currentNodeEffects(object)
	if err != nil {
		return nil, err
	}
	if len(s.nodes[object].capturedLights) != 0 {
		return nil, unsupportedCurrent("CURRENT Node has captured physical lights; use CurrentCapturedLights")
	}
	result := make([]*CurrentEffectObservation, 0, len(links))
	memo := make(map[CurrentEffectReference]*CurrentEffectObservation)
	textures := new(currentSourceTextureMemo)
	for _, ref := range links {
		value := memo[ref]
		if value == nil {
			value, err = observeCurrentEffectWithTextures(ref, textures)
			if err != nil {
				return nil, err
			}
			memo[ref] = value
		}
		result = append(result, value)
	}
	return result, nil
}

func (s *CurrentTree) localEffectObject(ref CurrentEffectReference) int {
	if s == nil || ref.node == nil || ref.observation != nil {
		return -1
	}
	for object, node := range s.nodes {
		if node == ref.node {
			return object
		}
	}
	return -1
}

func (r CurrentEffectReference) retainedOwner() (*CurrentTree, int, error) {
	if r.node == nil || r.node.origin == nil || r.node.origin.tree == nil {
		return nil, -1, errors.New("CURRENT effect reference has no retained import owner")
	}
	origin := r.node.origin
	if origin.rig == nil || origin.rig.geometry == nil {
		return nil, -1, errors.New("CURRENT effect reference has an unknown source owner")
	}
	occurrence := r.node.occurrence
	if occurrence < 0 || occurrence >= len(origin.occurrences) {
		return nil, -1, errors.New("CURRENT effect reference has an invalid occurrence")
	}
	object := origin.occurrences[occurrence]
	if !origin.tree.valid(object) || origin.tree.nodes[object] != r.node {
		return nil, -1, errors.New("CURRENT effect reference does not name its physical AV")
	}
	return origin.tree, object, nil
}

func (r CurrentEffectReference) kind() (DynamicEffectKind, error) {
	if r.observation != nil {
		return r.observation.kind, nil
	}
	if r.node == nil || r.node.replaced || r.node.record == nil || r.node.effectLifetime != nil && r.node.effectLifetime.retired {
		return "", errors.New("invalid CURRENT effect reference")
	}
	if kind, ok := dynamicEffectKind(r.node.record.Type); ok {
		return kind, nil
	}
	return "", errors.New("CURRENT effect reference does not name a DynamicEffect")
}

func (r CurrentEffectReference) identity() (EffectIdentity, error) {
	if r.observation != nil {
		return r.observation.identity, nil
	}
	if r.node == nil || r.node.effectIdentity.issuer == nil || r.node.effectIdentity.index < 2 {
		return EffectIdentity{}, unsupportedCurrent("CURRENT effect reference has no qualified construction")
	}
	return r.node.effectIdentity, nil
}

func (r CurrentEffectReference) light() (CurrentLightState, error) {
	if r.observation != nil {
		return r.observation.Light()
	}
	tree, object, err := r.retainedOwner()
	if err != nil {
		return CurrentLightState{}, err
	}
	return tree.CurrentLight(object)
}

func (r CurrentEffectReference) texture() (CurrentTextureEffectState, error) {
	if r.observation != nil {
		return r.observation.TextureEffect()
	}
	tree, object, err := r.retainedOwner()
	if err != nil {
		return CurrentTextureEffectState{}, err
	}
	return tree.CurrentTextureEffect(object)
}

func (r CurrentEffectReference) world() (lsystem.DefinitionTransform, error) {
	if r.observation != nil {
		return r.observation.World()
	}
	if r.node == nil || r.node.replaced {
		return lsystem.DefinitionTransform{}, errors.New("CURRENT effect has no stored World")
	}
	return r.node.world, nil
}

func (r CurrentEffectReference) excludes(receiver *plotCurrentAV) (bool, error) {
	if r.observation != nil {
		for _, target := range r.observation.exclusions {
			if target == nil {
				return false, errors.New("CURRENT effect snapshot has an unknown exclusion")
			}
			if target == receiver {
				return true, nil
			}
		}
		return false, nil
	}
	if r.node == nil {
		return false, errors.New("CURRENT effect has no exclusion owner")
	}
	if len(r.node.effectExclusions) == 0 {
		return false, nil
	}
	tree, _, err := r.retainedOwner()
	if err != nil {
		return false, err
	}
	for _, target := range r.node.effectExclusions {
		if target < 0 || target >= len(tree.nodes) {
			return false, fmt.Errorf("invalid CURRENT effect exclusion %d", target)
		}

		if !tree.valid(target) {
			continue
		}
		if tree.nodes[target] == receiver {
			return true, nil
		}
	}
	return false, nil
}

func (s *CurrentTree) checkAdoptEffectReference(ref CurrentEffectReference) error {
	if _, err := ref.kind(); err != nil {
		return err
	}
	if ref.observation != nil {
		if ref.observation.identity.issuer != s.effects {
			return errors.New("CURRENT transfer has a foreign effect observation issuer")
		}
		return nil
	}
	if s.localEffectObject(ref) >= 0 {
		return nil
	}
	if _, _, err := ref.Resolve(); err != nil {
		return err
	}
	if ref.node.effectIdentity.issuer != s.effects {
		return errors.New("CURRENT transfer has a foreign effect issuer")
	}
	return nil
}
