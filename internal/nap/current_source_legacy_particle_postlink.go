// SPDX-License-Identifier: MIT
package nap

func (f *currentLegacyParticleCall) removeRotation() error {
	self := f.modifier
	if self == nil || self.life.terminal || self.life.snapshot {
		return unsupportedCurrent("old Rotation removal requires its live physical receiver")
	}
	c := self.controller
	f.phase = "borrow rotation controller"
	if c == nil || c.legacyParticle == nil || c.life.terminal || c.life.snapshot {
		return unsupportedCurrent("legacy rotation removal has no controller")
	}
	head := c.legacyParticle.modifiers[1]
	if head == nil {
		return nil
	}
	var previous *currentLegacyParticleModifier
	if head != self {
		seen := make(map[*currentLegacyParticleModifier]bool)
		for candidate := head; candidate != nil; candidate = candidate.next {
			if candidate.life.terminal || candidate.life.snapshot {
				return unsupportedCurrent("old Rotation predecessor search reached unavailable physical modifier")
			}
			if seen[candidate] {
				return unsupportedCurrent("old Rotation predecessor cycle has no qualified terminating traversal")
			}
			seen[candidate] = true
			if candidate.next == self {
				previous = candidate
				break
			}
		}
		if previous == nil {
			return nil
		}
	}
	f.phase = "retain local modifier"
	if err := self.retain(); err != nil {
		return err
	}
	f.local, f.localHeld = self, true
	next := self.next
	f.phase = "set controller modifier"
	var err error
	if previous == nil {
		err = c.setLegacyParticleModifier(1, next)
	} else {
		f.phase = "link previous modifier"
		err = previous.setNext(next)
	}
	if err != nil {
		return err
	}
	f.phase, f.localReleaseReached = "release local modifier", true
	before := self.life.references
	err = self.release()

	f.localHeld = self.life.references == before
	if err != nil {
		return err
	}
	f.local, f.localHeld, f.localReleaseReached = nil, false, false
	return nil
}

func (s *currentSourceStream) postLinkLegacyParticleController(c *currentTimeController) error {
	if s.legacyParticleCall != nil {
		return s.legacyParticleCall
	}
	if c == nil || c.legacyParticle == nil || c.life.terminal || c.life.snapshot || !s.linkComplete || !c.linked || !isCurrentLegacyParticleControllerVersion(s.version) {
		return unsupportedCurrent("SOURCE old ParticleSystemController PostLink requires the complete live Link pass")
	}
	p := c.legacyParticle
	if p.postLinked {
		return nil
	}
	if p.postLinkStarted {
		return unsupportedCurrent("SOURCE old ParticleSystemController PostLink cannot replay its callbacks")
	}
	p.postLinkStarted = true
	f := &currentLegacyParticleCall{controller: c, operation: "finish particle link", phase: "Target RTTI"}
	s.legacyParticleCall = f
	stop := func(err error) error { f.cause = err; return f }

	if c.target != nil && (c.target.effectSnapshot || c.target.record == nil) {
		return stop(unsupportedCurrent("old ParticleSystemController PostLink Target RTTI lacks its qualified physical receiver"))
	}

	if c.target == nil || c.target.record.Type != "NiParticleMeshes" {
		seen := make(map[*currentLegacyParticleModifier]bool)
		for f.modifier = p.modifiers[1]; f.modifier != nil; {
			m := f.modifier
			f.phase = "identify modifier"
			if m.life.terminal || m.life.snapshot || !m.linked {
				return stop(unsupportedCurrent("old ParticleSystemController PostLink modifier is not live and linked"))
			}
			if seen[m] {
				return stop(unsupportedCurrent("old ParticleSystemController PostLink cycle has no qualified terminating traversal"))
			}
			seen[m] = true
			switch {
			case m.rotation != nil && m.life.kind == "NiParticleRotation":
				if err := f.removeRotation(); err != nil {
					return stop(err)
				}
			case isCurrentLegacyParticleModifierKind(m.life.kind):

			default:
				return stop(unsupportedCurrent("old ParticleSystemController PostLink modifier RTTI is not qualified"))
			}
			f.phase = "read next modifier after callback"
			if m.life.terminal {
				return stop(unsupportedCurrent("old ParticleSystemController PostLink Next read lost its actual table owner"))
			}
			f.modifier = m.next
		}
	}
	f.phase = "callbacks-complete: Bound branch"
	d, err := currentLegacyParticleTargetData(c)
	if err != nil {
		return stop(err)
	}
	if c.target == nil {
		return stop(unsupportedCurrent("legacy bound copy has no target"))
	}
	if d == nil {
		return stop(unsupportedCurrent("old ParticleSystemController PostLink Bound read reaches NULL B4"))
	}
	bound, err := d.Bound()
	if err != nil {
		return stop(err)
	}

	if p.values.StaticTargetBound != 0 && bound.Radius == 0 {
		f.phase = "prepare initial bounds"
		return stop(unsupportedCurrent("legacy particles need an initial update for a zero radius"))
	}
	p.boundCenter, p.boundRadius = bound.Center, bound.Radius
	p.postLinked = true
	s.legacyParticleCall = nil
	return nil
}
