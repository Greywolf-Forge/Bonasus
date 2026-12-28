// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentDirectEmitterSource struct {
	name      string
	rate      *currentFloatSource
	active    *currentBoolSource
	rateTrack *scalarTrack
}

func bindCurrentDirectEmitter(records []NIFRecordRange, id int32) (*currentDirectEmitterSource, error) {
	r := &records[id]
	if r.Animation != nil && r.Animation.Version < 0x0a010068 {
		return nil, unsupportedCurrent("CURRENT emitter #%d requires its constructed legacy input Link", id)
	}
	out := &currentDirectEmitterSource{name: r.Name}
	if r.Animation != nil && r.Animation.Control != nil {
		out.name = r.Animation.Control.ExtraDataName
	}
	if ref := r.Clock.Interpolator; ref >= 0 {
		var err error
		out.rate, err = bindCurrentFloat(records, ref)
		if err != nil {
			return nil, err
		}
		out.rateTrack = &scalarTrack{source: records[ref].FloatInterpolator, keys: out.rate.keys}
	}
	if ref := recordLink(*r, "particle-emitter-vis-interpolator"); ref >= 0 {
		var err error
		out.active, err = bindCurrentBoolSource(records, ref)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (plan *EmissionPlan) bindCurrentEmitterInputs(p *InlinePlayback) error {
	for i := range plan.ops {
		op := &plan.ops[i]
		if op.bindingIssue != nil || op.direct == nil {
			continue
		}
		if p == nil {
			return errors.New("emitter requires its caller's existing physical input bank")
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

func (p *InlinePlayback) directEmitterInputs(source *currentDirectEmitterSource) currentEmitterInputs {
	inputs := currentEmitterInputs{
		getFloat: func(track *trackBinding) (*currentFloatState, error) {
			if track.sourceInput.current != p || track.sourceInput.file != nil || track.sourceInput.constructed {
				return nil, errors.New("emitter Float belongs to a foreign physical input owner")
			}
			return p.floats[track.sourceInput.record], nil
		},
		getBool: func(track *trackBinding) (*currentBoolState, error) {
			if track.sourceInput.current != p || track.sourceInput.file != nil || track.sourceInput.constructed {
				return nil, errors.New("emitter Bool belongs to a foreign physical input owner")
			}
			return p.bools[track.sourceInput.record], nil
		},
	}
	if source.rate != nil {
		inputs.rate = currentEmitterInput{present: true, direct: emitterLeaf{track: &trackBinding{
			scalar:      source.rateTrack,
			sourceInput: currentKFInputIdentity{current: p, record: source.rate.record},
		}}}
	}
	if source.active != nil {
		inputs.active = currentEmitterInput{present: true, direct: emitterLeaf{track: &trackBinding{
			boolSource:  source.active,
			sourceInput: currentKFInputIdentity{current: p, record: source.active.record},
		}}}
	}
	return inputs
}

func (b *EmissionPlayback) updateCurrentDirectEmitter(op *emissionOp, state *emissionState, caller float32, cache *InlineTimeCache) error {
	if b.physicalSnapshotPending {
		return unsupportedCurrent("emission snapshot awaits its copied physical CURRENT head")
	}
	if c := state.physical; c != nil {
		current := *op
		if c.named.cached != nil {
			current.modifier = c.named.cached.record
		}

		return b.updateEmitter(&current, state, caller, cache, c.target != nil,
			c.named.cached != nil || c.named.cachedController != nil, b.inputs.physicalEmitterInputs(c))
	}
	if b.inputIssue != nil {
		return b.inputIssue
	}
	if b.inputs == nil || op.direct == nil {
		return unsupportedCurrent("emitter #%d lacks its physical direct input binding", op.record)
	}
	p := b.inputs
	named := p.namedModifiers[op.record]
	if named == nil || p.namedModifierPostLinkNext <= int(op.record) {
		return unsupportedCurrent("emitter #%d requires its reached physical named PostLink", op.record)
	}
	if named.ownerIssue != nil {
		return named.ownerIssue
	}
	current := *op
	if named.cached != nil {
		current.modifier = named.cached.record
	}
	return b.updateEmitter(&current, state, caller, cache, op.clock.Target >= 0, named.cached != nil, p.directEmitterInputs(op.direct))
}

func (b *EmissionPlayback) rebaseCurrentEmitterInputs(from, to *InlinePlayback, physicalSource ...*EmissionPlayback) error {
	if from != nil && (to == nil || to == from) || from == nil && to != nil {
		return errors.New("emission snapshot requires its distinct copied physical input owner")
	}
	checkFloat := func(id int32) error {
		if from.floats[id] == nil || to.floats[id] == nil {
			return fmt.Errorf("emission snapshot lacks retained Float #%d", id)
		}
		if from.floats[id] == to.floats[id] {
			return fmt.Errorf("emission snapshot aliases mutable Float #%d", id)
		}
		return nil
	}
	for i := range b.ops {
		id := b.ops[i].selectedFloat
		if id.current != nil {
			if id.current != from {
				return fmt.Errorf("emission snapshot cached Float #%d has a foreign physical owner", id.record)
			}
			if err := checkFloat(id.record); err != nil {
				return err
			}
		}
	}
	if from != nil {
		if from.namedModifierPostLinkNext != to.namedModifierPostLinkNext ||
			(from.namedModifierPostLinkIssue == nil) != (to.namedModifierPostLinkIssue == nil) {
			return errors.New("emission snapshot lost its reached named PostLink prefix")
		}
		for i := range b.source.ops {
			op := &b.source.ops[i]
			var physical *currentTimeController
			if len(physicalSource) != 0 && physicalSource[0] != nil && i < len(physicalSource[0].ops) {
				physical = physicalSource[0].ops[i].physical
			}
			var rate, active int32 = -1, -1
			if physical != nil {
				if physical.life.kind != "NiPSysEmitterCtlr" {
					continue
				}
				if physical.scalar != nil && physical.scalar.floating != nil {
					rate = int32(physical.scalar.record)
				}
				if physical.visibility != nil && physical.visibility.boolean != nil {
					active = int32(physical.visibility.record)
				}
			} else {
				source := op.direct
				if source == nil || op.bindingIssue != nil {
					continue
				}
				if source.rate != nil {
					rate = source.rate.record
				}
				if source.active != nil {
					active = source.active.record
				}
			}
			if rate >= 0 {
				if err := checkFloat(rate); err != nil {
					return err
				}
			}
			if active >= 0 {
				if from.bools[active] == nil || to.bools[active] == nil {
					return fmt.Errorf("emission snapshot lacks retained Bool #%d", active)
				}
				if from.bools[active] == to.bools[active] {
					return fmt.Errorf("emission snapshot aliases mutable Bool #%d", active)
				}
			}
			a, copied := from.namedModifiers[op.record], to.namedModifiers[op.record]
			if a == nil || copied == nil || a == copied || a.name != copied.name || a.namePresent != copied.namePresent {
				return errors.New("emission snapshot lacks its distinct copied named suffix")
			}
			if a.cached == nil {
				if copied.cached != nil {
					return errors.New("emission snapshot replaced a NULL named cache")
				}
			} else if copied.cached == nil || copied.cached == a.cached || copied.cached.record != a.cached.record ||
				copied.cached.owner == nil || copied.cached.owner == a.cached.owner || copied.ownerIssue != nil {
				return errors.New("emission snapshot named cache lacks its actual copied runtime owner")
			}
		}
	}
	for i := range b.ops {
		if b.ops[i].selectedFloat.current != nil {
			b.ops[i].selectedFloat.current = to
		}
	}
	b.inputs, b.inputIssue = to, nil
	return nil
}
