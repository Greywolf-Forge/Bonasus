// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type CurrentEffectSlot CurrentAVSlot

func (s *CurrentEffectSlot) Borrow() CurrentEffectReference {
	if s == nil {
		return CurrentEffectReference{}
	}
	return CurrentEffectReference{node: s.node}
}
func (s *CurrentEffectSlot) Set(ref CurrentEffectReference) error {
	if ref.observation != nil || ref.node != nil && ref.node.effectSnapshot {
		return unsupportedCurrent("an immutable effect observation cannot own a native effect")
	}
	if ref.node != nil {
		if _, err := ref.Kind(); err != nil {
			return err
		}
	}
	return (*CurrentAVSlot)(s).Set(CurrentAVReference{node: ref.node})
}
func (s *CurrentEffectSlot) Clear() error { return s.Set(CurrentEffectReference{}) }

func (p *EffectIssuer) SetEffectRetirement(retire func(CurrentEffectReference) error) {
	if p == nil {
		return
	}
	p.profileMu.Lock()
	p.retirement = retire
	p.profileMu.Unlock()
}

func (r CurrentEffectReference) Kind() (DynamicEffectKind, error) {
	if r.observation != nil || r.node != nil && r.node.effectSnapshot {
		return "", unsupportedCurrent("effect observation is not a native object")
	}
	return r.kind()
}

func (r CurrentEffectReference) Identity() (EffectIdentity, error) {
	if _, err := r.Kind(); err != nil {
		return EffectIdentity{}, err
	}
	return r.identity()
}

func (r CurrentEffectReference) IsNull() bool {
	return r.node == nil && r.observation == nil
}

func (r CurrentEffectReference) Retain() error {
	if r.observation != nil {
		return unsupportedCurrent("effect observation cannot be retained")
	}
	if _, err := r.Kind(); err != nil {
		return err
	}
	return retainCurrentAV(r.node)
}

func (r CurrentEffectReference) Release() error {
	if r.observation != nil {
		return unsupportedCurrent("effect observation cannot be released")
	}
	if r.node != nil && r.node.effectLifetime != nil && r.node.effectLifetime.retired {
		return errors.New("CURRENT effect has been destroyed")
	}
	return releaseCurrentEffect(r.node)
}

func (r CurrentEffectReference) ReferenceCount() (uint32, error) {
	if r.observation != nil {
		return 0, unsupportedCurrent("effect observation has no native reference count")
	}
	state, err := currentEffectLifetimeOf(r.node)
	if err != nil {
		return 0, err
	}
	return state.references, nil
}

func initializeCurrentEffectLifetime(node *plotCurrentAV) {
	initializeCurrentAVLifetime(node)
	kind, _ := dynamicEffectKind(node.record.Type)
	node.effectProvenance = &currentEffectProvenance{identity: node.effectIdentity, kind: kind}
}

func currentEffectLifetimeOf(node *plotCurrentAV) (*currentEffectLifetime, error) {
	if node == nil || node.record == nil {
		return nil, errors.New("CURRENT effect ownership has no physical object")
	}
	if _, ok := dynamicEffectKind(node.record.Type); !ok || node.effectIdentity.issuer == nil {
		return nil, errors.New("CURRENT strong reference is not a constructed DynamicEffect")
	}
	return currentAVLifetimeOf(node)
}

func retainCurrentEffect(node *plotCurrentAV) error  { return retainCurrentAV(node) }
func releaseCurrentEffect(node *plotCurrentAV) error { return releaseCurrentAV(node) }

func (r CurrentEffectReference) FinishRelease() error {
	if r.observation != nil {
		return unsupportedCurrent("effect observation has no terminal physical owner")
	}
	return (CurrentAVReference{node: r.node}).FinishRelease()
}

func destroyCurrentEffect(node *plotCurrentAV, state *currentEffectLifetime) error {
	ref := CurrentEffectReference{node: node}
	if state.phase == "renderer" {
		issuer := node.effectIdentity.issuer
		issuer.profileMu.RLock()
		retire := issuer.retirement
		issuer.profileMu.RUnlock()
		if retire == nil {
			return unsupportedCurrent("CURRENT effect terminal destruction lacks the actual renderer retirement receiver")
		}
		if err := retire(ref); err != nil {
			return fmt.Errorf("CURRENT effect renderer retirement: %w", err)
		}
		state.phase = "source-texture"
	}

	if state.phase == "source-texture" {
		if node.record.Type == string(DynamicTextureEffect) {
			texture := node.texture
			if texture == nil || !texture.sourceTextureObserved || texture.sourceTextureObservation != nil {
				return unsupportedCurrent("CURRENT TextureEffect terminal +13C owner is unknown")
			}
			if source := texture.sourceTexture.source; source != nil {

				if err := source.release(); err != nil {
					return fmt.Errorf("CURRENT TextureEffect source retirement: %w", err)
				}
			}
		}
		state.phase = "reverse-effects"
	}

	if state.phase == "reverse-effects" {
		for len(node.effectTargets) != 0 {
			target := node.effectTargets[0]
			node.effectTargets = node.effectTargets[1:]
			if err := detachCurrentEffect(target, ref); err != nil {
				return err
			}
		}
		state.phase = "exclusions"
	}
	if state.phase == "exclusions" {
		node.effectExclusions = nil
		state.phase = "properties"
	}
	return destroyCurrentAVBase(node, state)
}
