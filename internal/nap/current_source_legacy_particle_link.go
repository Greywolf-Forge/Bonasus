// SPDX-License-Identifier: MIT
package nap

import "fmt"

type currentLegacyParticleCall struct {
	controller                     *currentTimeController
	operation, phase               string
	modifier, local                *currentLegacyParticleModifier
	localHeld, localReleaseReached bool
	cause                          error
}

func (f *currentLegacyParticleCall) Error() string {
	return fmt.Sprintf("SOURCE old ParticleSystemController record%d %s stopped at %s: %v", f.controller.record, f.operation, f.phase, f.cause)
}
func (f *currentLegacyParticleCall) Unwrap() error { return f.cause }
func (s *currentSourceStream) holdLegacyParticleLink(c *currentTimeController, phase string, err error) error {
	f := &currentLegacyParticleCall{controller: c, operation: "link particle controller", phase: phase, cause: err}
	s.legacyParticleCall = f
	return f
}

func (c *currentTimeController) setLegacyParticleModifier(index int, value *currentLegacyParticleModifier) error {
	if c == nil || c.legacyParticle == nil || c.life.terminal || c.life.snapshot || index < 0 || index >= 3 {
		return unsupportedCurrent("old ParticleSystemController modifier assignment lacks its live receiver")
	}
	p := c.legacyParticle
	if p.memberRetainPending != 0 {
		return unsupportedCurrent("old ParticleSystemController modifier assignment cannot replay a pending retain")
	}
	if p.modifiers[index] == value {
		return nil
	}
	if err := p.modifiers[index].release(); err != nil {
		return err
	}
	p.modifiers[index] = value
	if value != nil {
		p.memberRetainPending |= 1 << index
		if err := value.retain(); err != nil {
			return err
		}
		p.memberRetainPending &^= 1 << index
	}
	return nil
}

func currentLegacyParticleTargetData(c *currentTimeController) (*CurrentGeometryData, error) {
	if c.target == nil {
		if c.propertyTarget != nil {
			return nil, unsupportedCurrent("old ParticleSystemController Target is not a physical Geometry receiver")
		}
		return nil, nil
	}
	n := c.target
	if n.effectSnapshot || n.record == nil || n.geometry == nil {
		return nil, unsupportedCurrent("old ParticleSystemController Target lacks physical Geometry members")
	}
	switch n.record.Type {
	case "NiParticles", "NiAutoNormalParticles", "NiRotatingParticles", "NiParticleMeshes", "NiTriShape", "NiTriStrips":
	default:
		return nil, unsupportedCurrent("old ParticleSystemController Target RTTI %s is not qualified", n.record.Type)
	}
	d := n.geometry.data
	if d != nil {
		if err := d.live(); err != nil {
			return nil, err
		}
	}
	return d, nil
}
func (s *currentSourceStream) legacyParticleModifierForLink(id int32, role string) (*currentLegacyParticleModifier, error) {
	if id == -1 {
		return nil, nil
	}
	if id < 0 || int(id) >= len(s.records) {
		return nil, unsupportedCurrent("old ParticleSystemController %s reference is outside its SOURCE table", role)
	}
	p := s.records[id].legacyModifier
	if p == nil || p.life.terminal || p.life.snapshot || !p.loaded {
		return nil, unsupportedCurrent("old ParticleSystemController %s requires its loaded physical old Modifier receiver", role)
	}

	return p, nil
}
func (s *currentSourceStream) linkLegacyParticleController(c *currentTimeController) error {
	if s.legacyParticleCall != nil {
		return s.legacyParticleCall
	}
	if c == nil || c.legacyParticle == nil || c.life.terminal || c.life.snapshot || !c.loaded || !isCurrentLegacyParticleControllerVersion(s.version) {
		return unsupportedCurrent("SOURCE old ParticleSystemController Link requires complete live Load")
	}
	if c.linked {
		return nil
	}
	p := c.legacyParticle
	if p.linkStarted {
		return unsupportedCurrent("SOURCE old ParticleSystemController Link cannot replay its reached prefix")
	}
	p.linkStarted = true

	var next *currentTimeController
	if c.clock.Next != -1 {
		if c.clock.Next < 0 || int(c.clock.Next) >= len(s.records) || s.records[c.clock.Next].controller == nil {
			return unsupportedCurrent("SOURCE old ParticleSystemController Next requires its physical controller")
		}
		next = s.records[c.clock.Next].controller
	}
	old := c.next
	if err := setCurrentController(&c.next, next); err != nil {
		p.nextRetainPending = next != nil && old != next && c.next == next
		return s.holdLegacyParticleLink(c, "set next controller", err)
	}
	if c.clock.Target == -1 {
		c.target, c.propertyTarget = nil, nil
	} else {
		if c.clock.Target < 0 || int(c.clock.Target) >= len(s.records) {
			return unsupportedCurrent("SOURCE old ParticleSystemController Target outside table")
		}
		entry := &s.records[c.clock.Target]
		if entry.av == nil && entry.property == nil {
			return unsupportedCurrent("SOURCE old ParticleSystemController Target lacks its physical receiver")
		}
		c.target, c.propertyTarget = entry.av, entry.property
	}
	d, err := currentLegacyParticleTargetData(c)
	if err != nil {
		return err
	}
	if c.target != nil && d == nil {
		return unsupportedCurrent("legacy time controller has null target data")
	}

	linkCurrentMorphGeometry(s.version, d)
	if c.target == nil {
		return unsupportedCurrent("legacy particle controller target is null")
	}
	if d == nil || d.value == nil {
		return unsupportedCurrent("SOURCE old ParticleSystemController derived Link lacks actual Data capacity")
	}

	capacity := d.value.VertexCount
	if capacity != p.values.NumParticles {
		p.resizeOldBufferDeleted = true
		capacity = d.value.VertexCount
		p.values.NumParticles = capacity
		rows := make([]currentLegacyParticleDescription, int(capacity))
		p.rows, p.allocated = rows, true
		p.values.NumValid = 0
	}

	if d.legacyParticles == nil {
		return unsupportedCurrent("legacy particle link needs compatible particle data")
	}
	if err := legacyParticleSetActive(d, p.values.NumValid); err != nil {
		return err
	}

	var emitter *plotCurrentAV
	if p.values.Emitter != -1 {
		id := p.values.Emitter
		if id < 0 || int(id) >= len(s.records) || s.records[id].av == nil || s.records[id].av.effectSnapshot {
			return unsupportedCurrent("SOURCE old ParticleSystemController Emitter requires its physical AV borrow")
		}
		emitter = s.records[id].av
	}
	p.emitter = emitter
	ids := [3]int32{p.values.EmitterModifier, p.values.ParticleModifier, p.values.ParticleCollider}
	roles := [3]string{"BC", "C0", "C4"}
	for index, id := range ids {
		value, err := s.legacyParticleModifierForLink(id, roles[index])
		if err != nil {
			return err
		}
		if err := c.setLegacyParticleModifier(index, value); err != nil {
			return s.holdLegacyParticleLink(c, roles[index]+" owning setter", err)
		}
	}
	c.linked = true
	s.records[c.record].linked = true
	return nil
}
