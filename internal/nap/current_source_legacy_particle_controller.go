// SPDX-License-Identifier: MIT
package nap

import "slices"

func isCurrentLegacyParticleControllerVersion(v uint32) bool {
	return v >= 0x0303000f
}

type currentLegacyParticleController struct {
	values                                   NIFLegacyParticleSystem
	rows                                     []currentLegacyParticleDescription
	allocated, bufferDeleteReached           bool
	loadStarted                              bool
	linkStarted, postLinkStarted, postLinked bool
	resizeOldBufferDeleted                   bool
	emitter                                  *plotCurrentAV
	modifiers                                [3]*currentLegacyParticleModifier
	memberRetainPending                      uint8
	nextRetainPending                        bool
	byteLocals                               [2]byte
	byteLocalsKnown                          uint8
	rawReset, rawStatic                      byte
	runtime34, runtimeE0                     uint32
	runtimeB4                                uint16
	runtimeDC                                byte
	boundCenter                              NIFVec3
	boundRadius                              float32
}
type currentLegacyParticleDescription struct {
	description NIFParticleDescription
	axis        NIFVec3
	known       uint16
}

func newCurrentLegacyParticleController(profile EffectConstructionProfile) *currentTimeController {
	c := newCurrentTimeControllerBase("NiParticleSystemController")
	c.legacyParticle = &currentLegacyParticleController{
		values: NIFLegacyParticleSystem{
			InitialNormal: profile.PlaneNormal, InitialColor: profile.ParticleInitialColor,
			InitialSize: 1, SpawnGenerations: 1, PercentageSpawned: 1, StaticTargetBound: 1,
			Emitter: -1, EmitterModifier: -1, ParticleModifier: -1, ParticleCollider: -1,
		},
		runtimeDC: 1, boundCenter: profile.AVOrigin,
	}
	return c
}
func (p *currentLegacyParticleController) snapshot(m *currentAnimationSnapshot) *currentLegacyParticleController {
	if p == nil {
		return nil
	}
	v := *p
	v.rows = slices.Clone(p.rows)
	v.emitter = m.av(p.emitter)
	for index, modifier := range p.modifiers {
		v.modifiers[index] = m.legacyModifier(modifier)
	}
	return &v
}
func (p *currentLegacyParticleController) destroyPhysicalMembers() error {
	if p == nil {
		return nil
	}
	if p.memberRetainPending != 0 || p.nextRetainPending {
		return unsupportedCurrent("old ParticleSystemController terminal cannot unwind a stored member before retain")
	}

	if !p.bufferDeleteReached {
		p.bufferDeleteReached = true
	}
	for index := range p.modifiers {
		if err := p.modifiers[index].release(); err != nil {
			return err
		}
		p.modifiers[index] = nil
	}

	return nil
}
func legacyParticleReadFloat(r *kfReader, dst *float32) bool {
	v := r.f()
	if r.err != nil {
		return false
	}
	*dst = v
	return true
}
func legacyParticleReadHalf(r *kfReader, dst *uint16) bool {
	v := r.half()
	if r.err != nil {
		return false
	}
	*dst = v
	return true
}
func legacyParticleSetNE(v byte) byte {
	if v != 0 {
		return 1
	}
	return 0
}

func (s *currentSourceStream) loadLegacyParticleController(r *kfReader, c *currentTimeController) (*KFController, *NIFLegacyParticle, error) {
	if c == nil || c.legacyParticle == nil || !isCurrentLegacyParticleControllerVersion(r.version) ||
		c.life.terminal || c.life.snapshot || c.loaded || c.legacyParticle.loadStarted {
		return nil, nil, unsupportedCurrent("SOURCE old ParticleSystemController Load requires its fresh receiver")
	}
	p := c.legacyParticle
	p.loadStarted = true
	wire, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return nil, nil, err
	}
	v := &p.values
	for _, dst := range []*float32{
		&v.Speed, &v.SpeedVariation, &v.Declination, &v.DeclinationVariation, &v.PlanarAngle, &v.PlanarAngleVariation,
		&v.InitialNormal.X, &v.InitialNormal.Y, &v.InitialNormal.Z,
		&v.InitialColor.X, &v.InitialColor.Y, &v.InitialColor.Z, &v.InitialColor.W,
		&v.InitialSize, &v.EmitStart, &v.EmitStop,
	} {
		if !legacyParticleReadFloat(r, dst) {
			return nil, nil, r.err
		}
	}
	raw := r.byte()
	if r.err != nil {
		return nil, nil, r.err
	}
	p.rawReset = raw
	v.Reset = legacyParticleSetNE(raw)
	for _, dst := range []*float32{&v.BirthRate, &v.Lifetime, &v.LifetimeVariation} {
		if !legacyParticleReadFloat(r, dst) {
			return nil, nil, r.err
		}
	}
	raw = r.byte()
	if r.err != nil {
		return nil, nil, r.err
	}
	p.byteLocals[0] = raw
	p.byteLocalsKnown = 1
	raw = r.byte()
	if r.err != nil {
		return nil, nil, r.err
	}
	p.byteLocals[1] = raw
	p.byteLocalsKnown = 3
	v.SpawnOnDeath = legacyParticleSetNE(p.byteLocals[1])
	v.UseBirthRate = legacyParticleSetNE(p.byteLocals[0])
	for _, dst := range []*float32{&v.EmitterDimensions.X, &v.EmitterDimensions.Y, &v.EmitterDimensions.Z} {
		if !legacyParticleReadFloat(r, dst) {
			return nil, nil, r.err
		}
	}
	id := r.refRole("legacy-particle-emitter")
	if r.err != nil {
		return nil, nil, r.err
	}
	v.Emitter = id
	if !legacyParticleReadHalf(r, &v.SpawnGenerations) || !legacyParticleReadFloat(r, &v.PercentageSpawned) ||
		!legacyParticleReadHalf(r, &v.SpawnMultiplier) || !legacyParticleReadFloat(r, &v.SpawnSpeedChaos) ||
		!legacyParticleReadFloat(r, &v.SpawnDirectionChaos) || !legacyParticleReadHalf(r, &v.NumParticles) ||
		!legacyParticleReadHalf(r, &v.NumValid) {
		return nil, nil, r.err
	}

	p.rows = make([]currentLegacyParticleDescription, int(v.NumParticles))
	p.allocated = true
	for j := range p.rows {
		row := &p.rows[j]
		for k, dst := range []*float32{
			&row.description.Velocity.X, &row.description.Velocity.Y, &row.description.Velocity.Z,
			&row.axis.X, &row.axis.Y, &row.axis.Z,
			&row.description.Age, &row.description.Lifespan, &row.description.LastUpdate,
		} {
			if !legacyParticleReadFloat(r, dst) {
				return nil, nil, r.err
			}
			row.known |= 1 << k
		}
		if !legacyParticleReadHalf(r, &row.description.Generation) {
			return nil, nil, r.err
		}
		row.known |= 1 << 9
		if !legacyParticleReadHalf(r, &row.description.Code) {
			return nil, nil, r.err
		}
		row.known |= 1 << 10
	}
	for _, ref := range []struct {
		role string
		dst  *int32
	}{
		{"legacy-emitter-modifier", &v.EmitterModifier}, {"legacy-particle-modifier", &v.ParticleModifier}, {"legacy-particle-collider", &v.ParticleCollider},
	} {
		id = r.refRole(ref.role)
		if r.err != nil {
			return nil, nil, r.err
		}
		*ref.dst = id
	}
	raw = r.byte()
	if r.err != nil {
		return nil, nil, r.err
	}
	p.rawStatic = raw
	v.StaticTargetBound = legacyParticleSetNE(raw)
	*c.state = newInlineState(c.clock)
	c.loaded = true

	view := *v
	view.Reset = p.rawReset
	view.UseBirthRate = p.byteLocals[0]
	view.SpawnOnDeath = p.byteLocals[1]
	view.StaticTargetBound = p.rawStatic
	view.Particles = make([]NIFParticleDescription, len(p.rows))
	view.RotationAxes = make([]NIFVec3, len(p.rows))
	for j, row := range p.rows {
		view.Particles[j] = row.description
		view.RotationAxes[j] = row.axis
	}
	return wire, &NIFLegacyParticle{Next: -1, Controller: -1, ColorData: -1, System: &view}, nil
}
