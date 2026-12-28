// SPDX-License-Identifier: MIT
package nap

import "fmt"

func isCurrentLegacyParticleModifierKind(kind string) bool {
	switch kind {
	case "NiParticleRotation", "NiParticleGrowFade", "NiParticleColorModifier", "NiGravity", "NiParticleBomb":
		return true
	}
	return false
}

type currentLegacyParticleModifier struct {
	life                                     currentAnimationLifetime
	record                                   int
	next                                     *currentLegacyParticleModifier
	controller                               *currentTimeController
	nextRef, controllerRef, colorRef         int32
	rotation                                 *NIFLegacyParticleRotation
	growFade                                 *NIFLegacyParticleGrowFade
	color                                    *currentLegacyParticleColor
	gravity                                  *NIFLegacyParticleGravity
	bomb                                     *NIFLegacyParticleBomb
	rawRandom                                byte
	loadStarted, loaded, linkStarted, linked bool
	nextRetainPending                        bool
}

type currentLegacyModifierLink struct {
	modifier *currentLegacyParticleModifier
	cause    error
}

func (f *currentLegacyModifierLink) Error() string {
	return fmt.Sprintf("SOURCE old Modifier Link record%d retains its interrupted owning Next prefix: %v", f.modifier.record, f.cause)
}
func (f *currentLegacyModifierLink) Unwrap() error { return f.cause }

func newCurrentLegacyParticleModifier(kind string, profile EffectConstructionProfile) (*currentLegacyParticleModifier, error) {
	p := &currentLegacyParticleModifier{life: currentAnimationLifetime{kind: kind}, record: -1, nextRef: -1, controllerRef: -1}
	switch kind {
	case "NiParticleRotation":

		p.rotation = &NIFLegacyParticleRotation{Axis: profile.PlaneNormal}
	case "NiParticleGrowFade":

		p.growFade = new(NIFLegacyParticleGrowFade)
	case "NiParticleColorModifier":
		p.color = new(currentLegacyParticleColor)
	case "NiGravity":
		p.gravity = &NIFLegacyParticleGravity{Force: 1, Position: profile.AVOrigin, Direction: profile.AVOrigin}
	case "NiParticleBomb":
		p.bomb = &NIFLegacyParticleBomb{Symmetry: new(uint32), Position: profile.AVOrigin, Direction: profile.AVOrigin}
	default:
		return nil, unsupportedCurrent("old Modifier factory %s is not qualified", kind)
	}
	return p, nil
}
func (p *currentLegacyParticleModifier) retain() error {
	if p == nil {
		return nil
	}
	return p.life.retain()
}
func (p *currentLegacyParticleModifier) release() error {
	if p == nil {
		return nil
	}
	if p.nextRetainPending {
		return unsupportedCurrent("old Modifier terminal cannot unwind a stored Next before its retain")
	}
	return p.life.release(func() error {
		if p.color != nil {
			if err := p.color.data.Release(); err != nil {
				return err
			}
		}

		if p.life.phase == 0 {
			if err := p.next.release(); err != nil {
				return err
			}
			p.next = nil
			p.life.phase = 1
		}

		p.life.retired = true
		return nil
	})
}
func (p *currentLegacyParticleModifier) setNext(value *currentLegacyParticleModifier) error {
	if p == nil || p.life.terminal || p.life.snapshot || p.nextRetainPending {
		return unsupportedCurrent("old Modifier Next requires its live completed owning receiver")
	}
	if p.next == value {
		return nil
	}
	if err := p.next.release(); err != nil {
		return err
	}
	p.next = value
	if value != nil {
		p.nextRetainPending = true
		if err := value.retain(); err != nil {
			return err
		}
		p.nextRetainPending = false
	}
	return nil
}
func (s *currentSourceStream) constructLegacyParticleModifier(record int, kind string) error {
	if !isCurrentLegacyParticleControllerVersion(s.version) {
		return unsupportedCurrent("SOURCE old Modifier factory requires its qualified layout")
	}
	p, err := newCurrentLegacyParticleModifier(kind, s.issuer.ConstructionProfile())
	if err != nil {
		return err
	}
	p.record = record
	if err = p.retain(); err != nil {
		return err
	}
	s.records[record].legacyModifier = p
	if err = p.retain(); err != nil {
		return err
	}
	return p.release()
}
func (r *nifRecordReader) readCurrentLegacyParticleModifier(kind string) error {
	s := r.sourceStream
	if s == nil || r.sourceRecord < 0 || r.sourceRecord >= len(s.records) {
		return unsupportedCurrent("SOURCE old Modifier Load has no factory receiver")
	}
	p := s.records[r.sourceRecord].legacyModifier
	if p == nil || p.life.kind != kind || p.life.terminal || p.life.snapshot || p.loadStarted || p.loaded || !isCurrentLegacyParticleControllerVersion(r.version) {
		return unsupportedCurrent("SOURCE old Modifier Load requires its fresh receiver")
	}
	p.loadStarted = true
	c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}, version: r.version, recordCount: r.recordCount}
	defer func() { r.cursor.offset = c.offset; r.references = append(r.references, c.references...) }()

	id := c.refRole("next-particle-modifier")
	if c.err != nil {
		return c.err
	}
	p.nextRef = id
	id = c.refRole("particle-controller")
	if c.err != nil {
		return c.err
	}
	p.controllerRef = id
	if p.rotation != nil {
		raw := c.byte()
		if c.err != nil {
			return c.err
		}
		p.rawRandom = raw
		p.rotation.RandomAxis = legacyParticleSetNE(raw)
		for _, dst := range []*float32{&p.rotation.Axis.X, &p.rotation.Axis.Y, &p.rotation.Axis.Z, &p.rotation.Speed} {
			if !legacyParticleReadFloat(&c, dst) {
				return c.err
			}
		}
	} else if p.growFade != nil {
		if !legacyParticleReadFloat(&c, &p.growFade.Grow) || !legacyParticleReadFloat(&c, &p.growFade.Fade) {
			return c.err
		}
	} else if p.color != nil {
		id = c.refRole("particle-color-data")
		if c.err != nil {
			return c.err
		}
		p.colorRef = id
	} else if err := p.readLegacyParticleForce(&c); err != nil {
		return err
	}
	p.loaded = true
	view := &NIFLegacyParticle{Next: p.nextRef, Controller: p.controllerRef, ColorData: -1}
	if p.color != nil {
		view.ColorData = p.colorRef
	}
	if p.gravity != nil {
		v := *p.gravity
		view.Gravity = &v
	}
	if p.bomb != nil {
		v := *p.bomb
		symmetry := *v.Symmetry
		v.Symmetry = &symmetry
		view.Bomb = &v
	}
	if p.rotation != nil {
		v := *p.rotation
		v.RandomAxis = p.rawRandom
		view.Rotation = &v
	}
	if p.growFade != nil {
		v := *p.growFade
		view.GrowFade = &v
	}
	r.legacyParticle = view
	return nil
}

func (p *currentLegacyParticleModifier) readLegacyParticleForce(c *kfReader) error {
	word := func(dst *uint32) bool {
		v := c.word()
		if c.err == nil {
			*dst = v
		}
		return c.err == nil
	}
	vector := func(dst *NIFVec3) bool {
		return legacyParticleReadFloat(c, &dst.X) && legacyParticleReadFloat(c, &dst.Y) && legacyParticleReadFloat(c, &dst.Z)
	}
	if g := p.gravity; g != nil {
		if !legacyParticleReadFloat(c, &g.Decay) || !legacyParticleReadFloat(c, &g.Force) || !word(&g.Type) ||
			!vector(&g.Position) || !vector(&g.Direction) {
			return c.err
		}
		return nil
	}
	b := p.bomb
	if !legacyParticleReadFloat(c, &b.Decay) || !legacyParticleReadFloat(c, &b.Duration) || !legacyParticleReadFloat(c, &b.DeltaV) ||
		!legacyParticleReadFloat(c, &b.Start) || !word(&b.DecayType) || !word(b.Symmetry) || !vector(&b.Position) || !vector(&b.Direction) {
		return c.err
	}
	return nil
}

func (s *currentSourceStream) linkLegacyParticleModifier(record int) error {
	if s.legacyModifierLink != nil {
		return s.legacyModifierLink
	}
	p := s.records[record].legacyModifier
	if p == nil || p.life.terminal || p.life.snapshot || !p.loaded {
		return unsupportedCurrent("SOURCE old Modifier Link requires complete live Load")
	}
	if p.linked {
		return nil
	}
	if p.linkStarted {
		return unsupportedCurrent("SOURCE old Modifier Link cannot replay its reached prefix")
	}
	p.linkStarted = true
	var next *currentLegacyParticleModifier
	if p.nextRef >= 0 {
		next = s.records[p.nextRef].legacyModifier
		if next == nil {
			return unsupportedCurrent("SOURCE old Modifier Next requires its typed physical receiver")
		}
	}
	if err := p.setNext(next); err != nil {
		frame := &currentLegacyModifierLink{modifier: p, cause: err}
		s.legacyModifierLink = frame
		return frame
	}

	var controller *currentTimeController
	if p.controllerRef >= 0 {
		controller = s.records[p.controllerRef].controller
		if controller == nil || controller.legacyParticle == nil {
			return unsupportedCurrent("SOURCE old Modifier Controller requires its physical old ParticleSystemController")
		}
	}
	p.controller = controller
	if p.color != nil {
		data, err := s.keyDataForRecord(p.colorRef)
		if err != nil {
			return err
		}
		if err := p.color.set(data); err != nil {
			return err
		}
	}
	p.linked = true
	s.records[record].linked = true
	return nil
}
func (m *currentAnimationSnapshot) legacyModifier(p *currentLegacyParticleModifier) *currentLegacyParticleModifier {
	if p == nil {
		return nil
	}
	if v := m.legacyModifiers[p]; v != nil {
		return v
	}
	v := *p
	m.legacyModifiers[p] = &v
	v.life.references = 0
	v.life.snapshot = true
	if p.rotation != nil {
		r := *p.rotation
		v.rotation = &r
	}
	if p.growFade != nil {
		g := *p.growFade
		v.growFade = &g
	}
	if p.color != nil {
		c := *p.color
		c.data = CurrentKeyDataSlot{data: m.keyData.Reference(p.color.data.Borrow()).data}
		v.color = &c
	}
	if p.gravity != nil {
		g := *p.gravity
		v.gravity = &g
	}
	if p.bomb != nil {
		b := *p.bomb
		symmetry := *b.Symmetry
		b.Symmetry = &symmetry
		v.bomb = &b
	}
	v.next = m.legacyModifier(p.next)
	v.controller = m.controller(p.controller)
	return &v
}
