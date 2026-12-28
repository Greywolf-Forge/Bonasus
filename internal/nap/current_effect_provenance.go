// SPDX-License-Identifier: MIT
package nap

import "sync/atomic"

type CurrentEffectProvenance struct {
	owner *currentEffectProvenance
}

type currentEffectProvenance struct {
	identity EffectIdentity
	kind     DynamicEffectKind
	terminal atomic.Bool
}

func (r CurrentEffectReference) Provenance() CurrentEffectProvenance {
	if r.observation != nil {
		return r.observation.provenance
	}
	if r.node == nil {
		return CurrentEffectProvenance{}
	}
	return CurrentEffectProvenance{owner: r.node.effectProvenance}
}

func (p CurrentEffectProvenance) IsNull() bool { return p.owner == nil }

func (p CurrentEffectProvenance) Identity() EffectIdentity {
	if p.owner == nil {
		return EffectIdentity{}
	}
	return p.owner.identity
}

func (p CurrentEffectProvenance) Kind() DynamicEffectKind {
	if p.owner == nil {
		return ""
	}
	return p.owner.kind
}

func (p CurrentEffectProvenance) Matches(ref CurrentEffectReference) bool {
	return p.owner != nil && p.owner == ref.Provenance().owner
}

func (p CurrentEffectProvenance) Admit() error {
	if p.owner == nil {
		return unsupportedCurrent("CURRENT effect has no physical provenance")
	}
	if p.owner.terminal.Load() {
		return unsupportedCurrent("CURRENT effect physical owner is terminal")
	}
	return nil
}

func (o *CurrentEffectObservation) Provenance() CurrentEffectProvenance {
	if o == nil {
		return CurrentEffectProvenance{}
	}
	return o.provenance
}

func (l CurrentBoundLight) Provenance() CurrentEffectProvenance { return l.provenance }

func (l CurrentBoundLight) Matches(ref CurrentEffectReference) bool {
	return l.provenance.Matches(ref)
}

func (l CurrentBoundLight) Admit() error {
	if l.provenance.IsNull() {
		return l.provenance.Admit()
	}
	if l.Identity != l.provenance.Identity() || l.Kind != l.provenance.Kind() {
		return unsupportedCurrent("CURRENT bound light metadata differs from its physical owner")
	}
	switch l.Kind {
	case DynamicAmbientLight, DynamicDirectionalLight, DynamicPointLight, DynamicSpotLight:
		return l.provenance.Admit()
	default:
		return unsupportedCurrent("CURRENT bound light provenance is not a NiLight")
	}
}

func (c *CurrentLightCapture) Provenance() CurrentEffectProvenance {
	if c == nil {
		return CurrentEffectProvenance{}
	}
	return c.value.provenance
}

func (c *CurrentLightCapture) Matches(ref CurrentEffectReference) bool {
	return c.Provenance().Matches(ref)
}

func (c *CurrentLightCapture) Admit() error {
	if c == nil {
		return unsupportedCurrent("missing CURRENT light capture")
	}
	return c.value.Admit()
}
