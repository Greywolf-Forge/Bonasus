// SPDX-License-Identifier: MIT
package nap

import "errors"

func (b *EmissionPlayback) bindPhysicalControllers(find func(int32) (*currentTimeController, error)) error {
	if b == nil {
		return nil
	}
	if b.source == nil || len(b.ops) != len(b.source.ops) {
		return errors.New("physical emission lacks its existing plan/state")
	}
	for j, op := range b.source.ops {
		c, err := find(op.record)
		if err != nil {
			return err
		}
		if c == nil || c.particle == nil || c.life.terminal || c.life.snapshot {
			return unsupportedCurrent("emission controller #%d lacks its live physical typed body", op.record)
		}
		b.ops[j] = *c.particle
		b.ops[j].physical = c
		c.particle = &b.ops[j]
		c.state = &b.ops[j].clock
		if b.inputs != nil && (c.life.kind == "NiPSysEmitterCtlr" || isCurrentPhysicalEmitterFloatController(c.life.kind)) {
			if err := b.inputs.aliasPhysicalParticleInputs(c, true); err != nil {
				return err
			}
		}
	}
	return nil
}
func (v CurrentSourceView) BindEmissionPlayback(b *EmissionPlayback) error {
	if v.stream == nil {
		return errors.New("SOURCE emission has no active factory table")
	}
	return b.bindPhysicalControllers(func(id int32) (*currentTimeController, error) {
		if id < 0 || int(id) >= len(v.stream.records) {
			return nil, errors.New("SOURCE emission controller outside table")
		}
		c := v.stream.records[id].controller
		if c == nil || !c.loaded {
			return nil, unsupportedCurrent("SOURCE emission controller #%d lacks actual factory/Load", id)
		}
		return c, nil
	})
}
func (i *CurrentImport) BindNativeEmissionPlayback(occurrence int, b *EmissionPlayback) error {
	if i == nil || i.tree == nil || occurrence < 0 || occurrence >= len(i.occurrences) {
		return errors.New("native emission owner outside namespace")
	}
	object := i.occurrences[occurrence]
	if !i.tree.valid(object) {
		return errors.New("native emission owner not constructed")
	}
	head := i.tree.nodes[object].controller
	if err := b.bindPhysicalControllers(func(id int32) (*currentTimeController, error) {
		seen := make(map[*currentTimeController]bool)
		for c := head; c != nil && !seen[c]; c = c.next {
			seen[c] = true
			if c.record == int(id) {
				return c, nil
			}
		}
		return nil, unsupportedCurrent("native emission controller #%d is not owned by this System", id)
	}); err != nil {
		return err
	}
	if i.controls != nil {
		return b.BindCurrentInputs(i.controls)
	}
	return nil
}

func (b *EmissionPlayback) BeginNativeSystemTime(current *float32) (*EmissionPlayback, error) {
	if b == nil {
		return nil, nil
	}
	if b.source == nil || current == nil || current == b.systemTime || b.first != nil || b.issue != nil || b.actions != nil {
		return nil, unsupportedCurrent("native emission view reached an invalid/suspended source")
	}
	next := b.source.instanceWithSystemTime(current)
	if b.emitterFlag != nil {
		flag := *b.emitterFlag
		next.emitterFlag = &flag
	}
	return next, nil
}
func (s *emissionState) currentOperation(source emissionOp) (emissionOp, error) {
	c := s.physical
	if c == nil {
		return source, nil
	}
	if c.life.terminal || !c.loaded || !c.linked {
		return source, unsupportedCurrent("emission controller is not live and linked")
	}
	source.clock = c.clock

	return source, nil
}

func (s *emissionState) currentModifier(fallback int32) (int32, error) {
	c := s.physical
	if c == nil {
		return fallback, nil
	}
	if c.named.cachedController != nil {
		return 0, unsupportedCurrent("Emitter cached +3C contains a controller after native clone-map miss")
	}
	if c.named.cached == nil {
		return 0, unsupportedCurrent("Emitter reached NULL cached Modifier +3C")
	}
	if c.named.ownerIssue != nil {
		return 0, c.named.ownerIssue
	}
	if c.target == nil || c.target.origin == nil {
		return 0, unsupportedCurrent("Emitter cached Modifier has no actual Target runtime")
	}
	owner, ok := c.target.origin.runtime.(CurrentParticleModifierLookup)
	if !ok || c.named.cached.owner != owner {
		return 0, unsupportedCurrent("Emitter cached Modifier belongs to a different physical runtime")
	}
	return c.named.cached.record, nil
}
