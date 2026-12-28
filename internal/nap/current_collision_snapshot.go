// SPDX-License-Identifier: MIT
package nap

func (c *currentCollisionData) snapshot(memo map[*currentCollisionData]*currentCollisionData, avs map[*plotCurrentAV]*plotCurrentAV) (*currentCollisionData, error) {
	if c == nil {
		return nil, nil
	}
	if copy := memo[c]; copy != nil {
		return copy, nil
	}
	if memo == nil || !c.auxiliaryKnownNull || !c.buffersKnownNull {
		return nil, unsupportedCurrent("CURRENT collision snapshot requires its qualified cache storage")
	}
	if !c.boundsKnownNull && (c.modelVolume == nil || c.worldVolume == nil || c.modelVolume == c.worldVolume) {
		return nil, unsupportedCurrent("CURRENT collision snapshot lacks typed Model/World bounds")
	}
	var target *plotCurrentAV
	if c.target != nil {
		target = avs[c.target]
		if target == nil {
			return nil, unsupportedCurrent("CURRENT collision snapshot Target is outside its copied AV closure")
		}
	}
	copy := *c
	copy.life = currentAnimationLifetime{kind: c.life.kind, snapshot: true}
	copy.target = target
	if !c.boundsKnownNull {
		var err error
		copy.modelVolume, err = c.modelVolume.snapshot()
		if err != nil {
			return nil, err
		}
		copy.worldVolume, err = c.worldVolume.snapshot()
		if err != nil {
			return nil, err
		}
	}
	memo[c] = &copy
	return &copy, nil
}

func (s *CurrentTree) updateCurrentAVCollision(id int) error {
	if !s.valid(id) {
		return unsupportedCurrent("CURRENT collision World has no current AV receiver")
	}
	node := s.nodes[id]
	collision := node.collision
	if collision == nil {
		if node.effectLifetime != nil && !node.effectLifetime.collisionKnownNull {
			return unsupportedCurrent("CURRENT collision World has unqualified AV+A8 storage")
		}
		return nil
	}
	if node.effectSnapshot {
		if err := s.requirePlotExecutionUpdateAV(id); err != nil {
			return err
		}
		if !collision.life.snapshot || collision.life.references != 0 {
			return unsupportedCurrent("Plot collision World cannot use a live physical owner")
		}
		if target := collision.target; target != nil && (!target.effectSnapshot || target.effectLifetime != nil || target.origin == nil || target.origin.tree != s) {
			return unsupportedCurrent("Plot collision World Target is outside its detached execution")
		}
	} else if collision.life.snapshot {
		return unsupportedCurrent("physical AV collision World cannot consume a detached observation")
	}
	return collision.updateWorld()
}
