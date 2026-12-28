// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentCollisionData struct {
	life                                                  currentAnimationLifetime
	record                                                int
	issuer                                                *EffectIssuer
	target                                                *plotCurrentAV
	velocity, worldVelocity                               NIFVec3
	propagationMode, collisionMode                        uint32
	dirty48, dirty49                                      bool
	loaded                                                bool
	modelVolume, worldVolume                              *currentCollisionVolume
	volumeDeleteStep                                      uint8
	boundsKnownNull, auxiliaryKnownNull, buffersKnownNull bool
	targetRef                                             int32
	targetRefRead                                         bool
}

func newCurrentCollisionData(issuer *EffectIssuer) (*currentCollisionData, error) {
	if issuer == nil || issuer.next.Load() < 1 {
		return nil, errors.New("NiCollisionData constructor has no initialized process")
	}
	origin := issuer.ConstructionProfile().AVOrigin
	return &currentCollisionData{
		life:   currentAnimationLifetime{kind: "NiCollisionData"},
		record: -1, issuer: issuer, velocity: origin, worldVelocity: origin,
		propagationMode: 2, collisionMode: 3,
		boundsKnownNull: true, auxiliaryKnownNull: true, buffersKnownNull: true,
		targetRef: -1,
	}, nil
}

func (d *currentCollisionData) physical() error {
	if d == nil || d.life.snapshot || d.life.terminal || d.life.retired {
		return unsupportedCurrent("CURRENT collision requires its live physical NiCollisionData")
	}
	return nil
}
func (d *currentCollisionData) retain() error {
	if d == nil {
		return nil
	}
	return d.life.retain()
}
func (d *currentCollisionData) release() error {
	if d == nil {
		return nil
	}
	return d.life.release(func() error {

		if d.life.phase == 0 {
			if !d.buffersKnownNull {
				return unsupportedCurrent("collision terminal requires its physical +40/+44 buffers")
			}
			d.life.phase = 1
		}
		if d.life.phase == 1 {
			if err := d.deleteVolumes(); err != nil {
				return err
			}
			d.life.phase = 2
		}
		if d.life.phase == 2 {
			if !d.auxiliaryKnownNull {
				return unsupportedCurrent("collision terminal requires its physical +34 auxiliary delete")
			}
			d.life.phase = 3
		}
		d.life.retired = true
		return nil
	})
}

func (p *EffectIssuer) readCurrentCollisionVelocityInheritance() (uint8, error) {
	if p == nil || p.next.Load() < 1 {
		return 0, errors.New("collision World has no initialized process byte")
	}
	p.profileMu.RLock()
	defer p.profileMu.RUnlock()
	return p.collisionVelocityInheritance, nil
}

func (d *currentCollisionData) updateWorld() error {
	if d == nil || d.life.terminal || d.life.retired ||
		!d.loaded || (!d.life.snapshot && d.life.references == 0) {
		return unsupportedCurrent("collision World lacks its reached live or detached body")
	}
	if !d.boundsKnownNull {
		if d.modelVolume == nil || d.worldVolume == nil || d.modelVolume == d.worldVolume || d.target == nil {
			return unsupportedCurrent("collision World requires typed Model/World ABV at its borrowed Target")
		}
		if err := d.worldVolume.transform(d.modelVolume, d.target.world); err != nil {
			return err
		}
	}
	inherit, err := d.issuer.readCurrentCollisionVelocityInheritance()
	if err != nil {
		return err
	}
	if inherit != 0 {
		return unsupportedCurrent("collision World velocity-inheritance branch is not qualified")
	}
	d.dirty48, d.dirty49 = true, true
	return nil
}

func finishCurrentAVCollisionRetain(node *plotCurrentAV) error {
	if node.effectLifetime.collisionRetainPending {
		if err := node.collision.retain(); err != nil {
			return err
		}
		node.effectLifetime.collisionRetainPending = false
	}
	return nil
}

func setCurrentAVCollision(node *plotCurrentAV, value *currentCollisionData) error {
	life, err := currentAVLifetimeOf(node)
	if err != nil {
		return err
	}
	if life.terminal {
		return unsupportedCurrent("collision owner store reached terminal AV")
	}
	if err := finishCurrentAVCollisionRetain(node); err != nil {
		return err
	}
	if node.collision == value {
		if value == nil && !life.collisionKnownNull {
			return unsupportedCurrent("collision owner identity has unknown AV+A8")
		}
		return nil
	}
	if node.collision == nil && !life.collisionKnownNull {
		return unsupportedCurrent("collision owner replacement lacks its old physical AV+A8")
	}
	if err := node.collision.release(); err != nil {
		return err
	}
	node.collision = value
	life.collisionKnownNull = value == nil
	life.collisionRetainPending = value != nil
	return finishCurrentAVCollisionRetain(node)
}

func setNativeAVCollision(node *plotCurrentAV, value *currentCollisionData) error {
	if err := setCurrentAVCollision(node, value); err != nil {
		return err
	}
	if node.collision != nil && node.collision.target != node {
		return node.collision.setTarget(node)
	}
	return nil
}

func (d *currentCollisionData) setTarget(target *plotCurrentAV) error {
	if err := d.physical(); err != nil {
		return err
	}
	d.target = target
	if target != nil && target.collision != d {
		if err := setNativeAVCollision(target, d); err != nil {
			return err
		}
	}
	return d.updateGeometryKeepFlags()
}

func (d *currentCollisionData) updateGeometryKeepFlags() error {
	if d.target == nil || d.collisionMode > 1 {
		return nil
	}
	target := d.target
	if target.geometry == nil {
		if isShaderGeometry(target.record) || target.particle() || target.legacyParticle() {
			return unsupportedCurrent("collision Target Geometry lacks its physical B4 header")
		}
		return nil
	}
	if target.geometry.particleData != nil && !target.geometry.particleData.Borrow().IsNull() {
		return unsupportedCurrent("collision mode0/1 requires typed ParticleData+34 receiver")
	}
	if target.geometry.data != nil {
		target.geometry.data.OrKeepFlags(0x33)
	}
	return nil
}

func (s *currentSourceStream) constructCollisionData(record int) error {
	d, err := newCurrentCollisionData(s.issuer)
	if err != nil {
		return err
	}
	d.record = record
	if err := d.retain(); err != nil {
		return err
	}
	s.records[record].collision = d
	if err := d.retain(); err != nil {
		return err
	}
	return d.release()
}

func (r *nifRecordReader) readCurrentCollisionData() error {
	s := r.sourceStream
	if s == nil || s.closed || s.version != r.version || r.sourceRecord != s.loadIndex ||
		r.sourceRecord < 0 || r.sourceRecord >= len(s.records) {
		return errors.New("SOURCE collision Load lacks its reached table receiver")
	}
	if s.collisionVolumeLoad != nil {
		return s.collisionVolumeLoad
	}
	d := s.records[r.sourceRecord].collision
	if err := d.physical(); err != nil {
		return err
	}
	if d.loaded || d.life.references == 0 {
		return errors.New("SOURCE collision Load requires a fresh owned receiver")
	}
	legacy := r.version < 0x0a000106
	if r.version < 0x0a010072 && !r.collisionGroupResolved {
		return unsupportedCurrent("SOURCE NiCollisionData requires its reached inherited group resolver")
	}
	f := nifFields{r: r}
	v := &NIFCollisionData{Target: -1}
	r.sourceInfo().Collision = v
	ref := f.ref("collision-target")
	if f.err != nil {
		return f.err
	}
	d.targetRef, d.targetRefRead, v.Target = ref, true, ref
	mode := f.word()
	if f.err != nil {
		return f.err
	}
	d.propagationMode, v.PropagationMode = mode, mode
	if !legacy {
		mode = f.word()
		if f.err != nil {
			return f.err
		}
		d.collisionMode, v.CollisionMode, v.HasCollisionMode = mode, mode, true
	}
	hasBounds := f.byte()
	if f.err != nil {
		return f.err
	}
	v.HasBounds = hasBounds != 0
	if v.HasBounds {
		tag := f.word()
		if f.err != nil {
			return fmt.Errorf("SOURCE typed non-NULL bounding-volume tag: %w", f.err)
		}
		model, err := loadCurrentCollisionVolume(tag, r, d)
		if err != nil {
			return err
		}
		d.modelVolume, d.boundsKnownNull = model, false
		world, err := newCurrentCollisionVolume(tag, s.issuer)
		if err != nil {
			return err
		}
		d.worldVolume = world
		v.Bounds = model.source()
	}
	d.loaded = true
	return nil
}

func (s *currentSourceStream) linkCollisionData(record int) error {
	entry := &s.records[record]
	d := entry.collision
	if err := d.physical(); err != nil {
		return err
	}
	if !d.loaded || !d.targetRefRead {
		return errors.New("SOURCE collision Link precedes its complete Load queue")
	}
	var target *plotCurrentAV
	if d.targetRef != -1 {
		if d.targetRef < 0 || int(d.targetRef) >= len(s.records) ||
			s.records[d.targetRef].av == nil || !s.records[d.targetRef].avOwned {
			return unsupportedCurrent("SOURCE collision Target has no physical AV table receiver")
		}
		target = s.records[d.targetRef].av
	}
	d.target = target
	if s.version < 0x0a000110 {
		if err := d.updateGeometryKeepFlags(); err != nil {
			return err
		}
	}
	entry.linked = true
	return nil
}

func (s *currentSourceStream) linkAVCollision(node *plotCurrentAV) error {
	ref := recordLink(*node.record, "collision")
	var value *currentCollisionData
	if ref != -1 {
		if ref < 0 || int(ref) >= len(s.records) || s.records[ref].collision == nil {
			return unsupportedCurrent("SOURCE AV collision Link requires its physical NiCollisionData owner")
		}
		value = s.records[ref].collision
	}
	if err := setCurrentAVCollision(node, value); err != nil {
		return err
	}
	if value != nil {
		return value.migrateLegacyModes(s.version)
	}

	return nil
}

func (c *nativeInlineCopy) copyCollision(source *currentCollisionData) (*currentCollisionData, error) {
	if err := source.physical(); err != nil {
		return nil, err
	}
	if !source.loaded || source.life.references == 0 {
		return nil, unsupportedCurrent("native collision copy lacks its loaded physical owner")
	}
	if c.target == nil || c.target.tree == nil {
		return nil, errors.New("native collision copy has no destination process")
	}
	out, err := newCurrentCollisionData(c.target.tree.effects)
	if err != nil {
		return nil, err
	}
	if c.collisionCopies == nil {
		c.collisionCopies = make(map[*currentCollisionData]*currentCollisionData)
	}
	c.collisionCopies[source] = out
	out.propagationMode, out.collisionMode = source.propagationMode, source.collisionMode
	if !source.boundsKnownNull {
		if source.modelVolume == nil {
			return out, unsupportedCurrent("native collision copy requires typed Model ABV clone/install")
		}
		model, err := source.modelVolume.cloneModel()
		if err != nil {
			return out, err
		}
		if err := out.setModelVolume(model); err != nil {
			return out, err
		}
	}
	if !source.auxiliaryKnownNull {
		return out, unsupportedCurrent("native collision copy requires its physical auxiliary +34 suffix")
	}
	out.loaded = true
	return out, nil
}
