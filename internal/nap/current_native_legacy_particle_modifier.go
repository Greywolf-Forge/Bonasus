// SPDX-License-Identifier: MIT
package nap

func (c *nativeInlineCopy) legacyParticleIssuer() (*EffectIssuer, error) {
	if c == nil || c.source == nil || c.source.tree == nil || c.source.tree.effects == nil {
		return nil, unsupportedCurrent("native old Particle copy lacks its actual process constructor profile")
	}
	return c.source.tree.effects, nil
}

func (c *nativeInlineCopy) directLegacyParticleModifier(source *currentLegacyParticleModifier) (*currentLegacyParticleModifier, error) {
	if source == nil {
		return nil, nil
	}
	if c == nil || source.life.terminal || source.life.snapshot || source.nextRetainPending {
		return nil, unsupportedCurrent("native old Modifier Copy requires its live physical source")
	}
	if c.legacyParticleCopying[source] {
		return nil, unsupportedCurrent("native old Modifier direct Copy reached a cyclic Next")
	}
	issuer, err := c.legacyParticleIssuer()
	if err != nil {
		return nil, err
	}
	fresh, err := newCurrentLegacyParticleModifier(source.life.kind, issuer.ConstructionProfile())
	if err != nil {
		return nil, err
	}
	fresh.record = source.record
	c.legacyParticleCopying[source] = true
	defer delete(c.legacyParticleCopying, source)
	c.legacyModifierCopies[source] = fresh
	if source.controller != nil {

		mapped, found := c.controllerCopies[source.controller]
		if !found {
			return fresh, unsupportedCurrent("legacy particle copy: modifier controller has no clone mapping")
		}
		fresh.controller = mapped
	}
	if source.next != nil {
		next, err := c.directLegacyParticleModifier(source.next)
		if err != nil {
			return fresh, err
		}
		if err := fresh.setNext(next); err != nil {
			return fresh, err
		}
	}
	if fresh.rotation != nil {
		if source.rotation == nil {
			return fresh, unsupportedCurrent("native Rotation Copy lacks its physical suffix")
		}
		*fresh.rotation = *source.rotation
	} else if fresh.growFade != nil {
		if source.growFade == nil {
			return fresh, unsupportedCurrent("native GrowFade Copy lacks its physical suffix")
		}
		*fresh.growFade = *source.growFade
	} else if fresh.color != nil {
		if source.color == nil {
			return fresh, unsupportedCurrent("native Color Modifier Copy lacks its physical suffix")
		}
		if err := fresh.color.set(source.color.data.Borrow()); err != nil {
			return fresh, err
		}
	} else if fresh.gravity != nil {
		if source.gravity == nil {
			return fresh, unsupportedCurrent("native Gravity Copy lacks its physical suffix")
		}
		*fresh.gravity = *source.gravity
	} else {
		if source.bomb == nil {
			return fresh, unsupportedCurrent("native Bomb Copy lacks its physical suffix")
		}
		symmetry := *source.bomb.Symmetry
		*fresh.bomb = *source.bomb
		fresh.bomb.Symmetry = &symmetry
	}
	fresh.loaded, fresh.linked = true, true
	return fresh, nil
}

func (c *nativeInlineCopy) processLegacyParticleModifier(source *currentLegacyParticleModifier) error {
	if source == nil {
		return nil
	}
	if c == nil || source.life.terminal || source.life.snapshot || !isCurrentLegacyParticleModifierKind(source.life.kind) {
		return unsupportedCurrent("native old Modifier Process lacks its live typed receiver")
	}
	if c.legacyModifierProcessing[source] {
		return unsupportedCurrent("native old Modifier direct Process reached a cyclic Next")
	}
	c.legacyModifierProcessing[source] = true
	defer delete(c.legacyModifierProcessing, source)
	c.processed[source] = true
	return c.processLegacyParticleModifier(source.next)
}
