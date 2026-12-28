// SPDX-License-Identifier: MIT
package nap

import "errors"

func newCurrentScalarProperty(issuer *EffectIssuer, kind string) (*currentPropertyLifetime, error) {
	p := &currentPropertyLifetime{kind: kind, issuer: issuer, phase: "constructed",
		controllerRef: -1, extras: currentExtraList{physical: true}}
	switch kind {
	case "NiMaterialProperty":
		if issuer == nil {
			return nil, errors.New("CURRENT Material constructor requires its process issuer")
		}
		p.material = &NIFMaterialPropertyRaw{current: p,
			Ambient: NIFVec3{X: .5, Y: .5, Z: .5}, Diffuse: NIFVec3{X: .5, Y: .5, Z: .5}, Glossiness: 4, Alpha: 1}
		p.materialIdentity = issuer.nextMaterial.Add(1)
		p.materialRevision, p.materialCacheKnown = 1, true
	case "NiAlphaProperty":
		p.alpha = &NIFAlphaPropertyRaw{current: p, Flags: 0xec}
	default:
		return nil, unsupportedCurrent("CURRENT scalar property constructor %s is not qualified", kind)
	}
	return p, nil
}

func (p *EffectIssuer) SetMaterialRetirement(retire func(*NIFMaterialPropertyRaw) error) {
	if p == nil {
		return
	}
	p.profileMu.Lock()
	p.materialRetirement = retire
	p.profileMu.Unlock()
}

func RetireColdCurrentMaterial(material *NIFMaterialPropertyRaw) error {
	if material == nil || material.current == nil || material.current.material != material {
		return unsupportedCurrent("CURRENT material retirement has no physical receiver")
	}
	p := material.current
	if !p.materialCacheKnown || p.materialCache != nil {
		return unsupportedCurrent("CURRENT material retirement needs its actual warm renderer cache")
	}
	return nil
}

func destroyCurrentMaterialProperty(p *currentPropertyLifetime) error {
	if p.material == nil || p.material.current != p || p.issuer == nil {
		return errors.New("CURRENT Material lost its physical payload or process")
	}
	if p.phase == "material-renderer" {
		p.issuer.profileMu.RLock()
		retire := p.issuer.materialRetirement
		p.issuer.profileMu.RUnlock()
		if retire == nil {
			return unsupportedCurrent("CURRENT Material terminal requires its actual renderer receiver")
		}
		if err := retire(p.material); err != nil {
			return err
		}
		p.phase = "name"
	}
	return destroyCurrentPropertyBase(p)
}

func cloneNativeScalarProperty(source *currentPropertyLifetime,
	copyBase func(*currentPropertyLifetime, *currentPropertyLifetime) error) (*currentPropertyLifetime, error) {
	if source == nil || source.terminal || source.retired {
		return nil, unsupportedCurrent("native scalar property has no live physical source")
	}
	fresh, err := newCurrentScalarProperty(source.issuer, source.kind)
	if err != nil {
		return nil, err
	}
	if copyBase != nil {
		if err := copyBase(source, fresh); err != nil {
			return nil, err
		}
	} else {
		if source.namePresent || len(source.extras.slots) != 0 || source.controllerRef != -1 {
			return nil, unsupportedCurrent("native scalar property needs its actual ObjectNET clone context")
		}
		fresh.baseLinked = true
	}
	switch source.kind {
	case "NiMaterialProperty":
		if source.material == nil {
			return nil, errors.New("native Material lacks its physical payload")
		}
		*fresh.material = *source.material
		fresh.material.current = fresh
	case "NiAlphaProperty":
		if source.alpha == nil {
			return nil, errors.New("native Alpha lacks its physical payload")
		}
		*fresh.alpha = *source.alpha
		fresh.alpha.current = fresh
	}
	return fresh, nil
}
