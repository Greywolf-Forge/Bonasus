// SPDX-License-Identifier: MIT
package nap

import "errors"

func (p *InlinePlayback) aliasPhysicalParticleInputs(c *currentTimeController, replace bool) error {
	if p == nil || c == nil || (c.life.kind != "NiPSysEmitterCtlr" && !isCurrentPhysicalEmitterFloatController(c.life.kind)) {
		return errors.New("physical particle Float/name alias lacks its existing owner")
	}
	if input := c.scalar; input != nil && input.floating != nil {
		id := int32(input.record)
		if old := p.floats[id]; old != nil && old != input.floating && !replace {
			return unsupportedCurrent("native Float #%d names distinct physical inputs", id)
		}
		if p.floats == nil {
			p.floats = make(map[int32]*currentFloatState)
		}
		p.floats[id] = input.floating
	}
	if input := c.visibility; input != nil && input.boolean != nil {
		id := int32(input.record)
		if old := p.bools[id]; old != nil && old != input.boolean && !replace {
			return unsupportedCurrent("native Bool #%d names distinct direct physical inputs", id)
		}
		if p.bools == nil {
			p.bools = make(map[int32]*currentBoolState)
		}
		p.bools[id] = input.boolean
	}
	id := int32(c.record)
	if old := p.namedModifiers[id]; old != nil && old != &c.named && !replace {
		return unsupportedCurrent("native emitter #%d names distinct physical controllers", id)
	}
	if p.namedModifiers == nil {
		p.namedModifiers = make(map[int32]*currentNamedModifier)
	}
	p.namedModifiers[id] = &c.named
	return nil
}

func (b *EmissionPlayback) BindCurrentInputs(p *InlinePlayback) error {
	if b == nil {
		return nil
	}
	if p == nil || b.source == nil || len(b.ops) != len(b.source.ops) {
		return errors.New("emission inputs lack their existing playback/plan")
	}
	if b.inputs != nil && b.inputs != p {
		return errors.New("emission inputs already belong to another runtime")
	}
	b.inputs = p
	for j := range b.source.ops {
		if c := b.ops[j].physical; c != nil {
			if c.life.kind == "NiPSysEmitterCtlr" || isCurrentPhysicalEmitterFloatController(c.life.kind) {
				if err := p.aliasPhysicalParticleInputs(c, true); err != nil {
					return err
				}
			}
			continue
		}
		op := &b.source.ops[j]
		if op.bindingIssue != nil || op.direct == nil {
			continue
		}
		p.addCurrentFloat(op.direct.rate)
		if input := op.direct.active; input != nil {
			if p.bools == nil {
				p.bools = make(map[int32]*currentBoolState)
			}
			if p.bools[input.record] == nil {
				p.bools[input.record] = newCurrentBoolState(input)
			}
		}
		p.addCurrentNamedModifier(op.record, op.direct.name)
	}
	return nil
}

func (p *InlinePlayback) physicalEmitterInputs(c *currentTimeController) currentEmitterInputs {
	borrow := func(input *currentScalarInterpolator, blend *currentBlend, kind string) currentEmitterInput {
		if blend == nil {
			return currentEmitterInput{present: input != nil, direct: emitterLeaf{input: input}}
		}
		v := currentEmitterInput{present: true}
		if blend.life != nil && blend.life.kind == kind {
			v.blend = blend
		}
		return v
	}
	return currentEmitterInputs{owner: p, physical: c,
		rate:   borrow(c.scalar, c.singleBlend, "NiBlendFloatInterpolator"),
		active: borrow(c.visibility, c.visibilityBlend, "NiBlendBoolInterpolator")}
}

func (in *currentEmitterInputs) boolState(v emitterLeaf) (*currentBoolState, *KFTrack, error) {
	p, c := in.owner, in.physical
	if c == nil {
		state, err := in.getBool(v.track)
		return state, v.track.boolSource.keys, err
	}
	if blend := in.active.blend; blend != nil {
		if c.visibilityBlend != blend {
			return nil, nil, errors.New("Emitter Bool lost its owning +40")
		}
		input, err := currentPhysicalEmitterScalar(blend, v.track)
		if err != nil {
			return nil, nil, err
		}
		if input.boolean == nil {
			return nil, nil, unsupportedCurrent("Emitter managed input lacks its actual Bool body")
		}
		return input.boolean, v.track.boolSource.keys, nil
	}
	active := v.input
	if active == nil || active.life.terminal || !active.loaded || active.boolean == nil {
		return nil, nil, unsupportedCurrent("Emitter Bool input is not live and loaded")
	}
	if p == nil || c.visibility != active || p.bools[int32(active.record)] != active.boolean || p.namedModifiers[int32(c.record)] != &c.named {
		return nil, nil, errors.New("Emitter Bool/name does not alias its actual physical input bank")
	}
	keys, err := active.data.Borrow().Track()
	if err != nil {
		return nil, nil, err
	}
	return active.boolean, keys, nil
}

func (in *currentEmitterInputs) floatState(v emitterLeaf) (*currentFloatState, error) {
	p, c := in.owner, in.physical
	if c == nil {
		return in.getFloat(v.track)
	}
	if blend := in.rate.blend; blend != nil {
		if c.singleBlend != blend {
			return nil, errors.New("Emitter Float lost its owning +34")
		}
		input, err := currentPhysicalEmitterScalar(blend, v.track)
		if err != nil {
			return nil, err
		}
		if input.floating == nil {
			return nil, unsupportedCurrent("Emitter managed input lacks its actual Float body")
		}

		return input.floating, nil
	}
	rate := v.input
	if rate == nil || rate.life.terminal || !rate.loaded || rate.floating == nil {
		return nil, unsupportedCurrent("Emitter Float input is not live and loaded")
	}
	if p == nil || c.scalar != rate || p.floats[int32(rate.record)] != rate.floating {
		return nil, errors.New("Emitter Float does not alias its actual physical input bank")
	}
	keys, err := rate.data.Borrow().Track()
	if err != nil {
		return nil, err
	}
	if source := rate.floating.source; source == nil || source.keys != keys {
		if err := rate.prepare(); err != nil {
			return nil, err
		}
	}
	return rate.floating, nil
}

func currentPhysicalEmitterScalar(blend *currentBlend, track *trackBinding) (*currentScalarInterpolator, error) {
	if blend == nil || blend.life == nil || blend.life.terminal || track == nil {
		return nil, unsupportedCurrent("Emitter selected a retired physical Blend/input")
	}
	input := track.physicalInput.scalar
	if input == nil || track.physicalInput != (currentSequenceReference{scalar: input}) ||
		track.sourceInput.scalar != input || input.life.terminal || !input.loaded {
		return nil, unsupportedCurrent("Emitter managed input lost its owning KF scalar")
	}
	owned := false
	for _, slot := range blend.slots {
		if slot.track == track && slot.physicalInput.value == track.physicalInput {
			owned = true
			break
		}
	}
	if !owned {
		return nil, errors.New("Emitter selected input is outside its actual owning Blend slots")
	}
	return input, nil
}

func (i *CurrentImport) hasPhysicalNamedController(record int32, named *currentNamedModifier) bool {
	if i == nil || i.tree == nil || named == nil {
		return false
	}
	for _, id := range i.occurrences {
		if !i.tree.valid(id) {
			continue
		}
		seen := make(map[*currentTimeController]bool)
		for c := i.tree.nodes[id].controller; c != nil && !seen[c]; c = c.next {
			seen[c] = true
			if c.record == int(record) && isCurrentPhysicalNamedController(c.life.kind) && named == &c.named {
				return true
			}
		}
	}
	return false
}
