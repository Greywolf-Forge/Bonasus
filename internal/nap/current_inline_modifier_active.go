// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

type currentModifierActiveSource struct {
	name       string
	inputIssue error
}

func bindCurrentModifierActive(records []NIFRecordRange, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: -1, property: -1}
	if id < 0 || int(id) >= len(records) {
		return ch, errors.New("ModifierActive controller outside source")
	}
	r := &records[id]
	c := r.Clock
	if r.Type != "NiPSysModifierActiveCtlr" || c == nil || r.Animation == nil || r.Animation.Control == nil ||
		c.Target < -1 || int(c.Target) >= len(records) || c.Interpolator < -1 || int(c.Interpolator) >= len(records) {
		return ch, fmt.Errorf("invalid CURRENT ModifierActive #%d source/links", id)
	}
	if !finite32(c.Frequency) || !finite32(c.Phase) || !finite32(c.Start) || !finite32(c.Stop) {
		return ch, errors.New("nonfinite CURRENT ModifierActive clock")
	}
	ch.node, ch.clock = int(c.Target), *c
	ch.modifierActive = &currentModifierActiveSource{name: r.Animation.Control.ExtraDataName}
	version := r.Animation.Version
	loaded, err := currentControllerLoadFlags(version, c.Flags, 0x8c, c.Backwards)
	if err != nil {
		return ch, err
	}
	ch.clock.Flags, err = currentInterpControllerLoadFlags(version, loaded.flags, c.ManagerControlledByte)
	if err != nil {
		return ch, err
	}
	if version < 0x0a010068 {
		ch.modifierActive.inputIssue = unsupportedCurrent("CURRENT ModifierActive #%d requires its legacy input Link", id)
		return ch, nil
	}
	if c.Interpolator >= 0 {
		ch.boolInput, err = bindCurrentBoolSource(records, c.Interpolator)
		if err != nil {
			var pending *UnsupportedCurrent
			if !errors.As(err, &pending) {
				return ch, err
			}

			ch.modifierActive.inputIssue = err
		}
	}
	return ch, nil
}

func (s *InlineRig) InstanceCurrentParticleControls(records []NIFRecordRange) (*InlinePlayback, error) {
	combined := &InlineRig{stateOnly: true}
	if s != nil {
		*combined = *s
		combined.channels = slices.Clone(s.channels)
	}
	hasEmitter := false
	present := make(map[int32]bool, len(combined.channels))
	for _, c := range combined.channels {
		present[c.controller] = true
	}
	for i := range records {
		hasEmitter = hasEmitter || records[i].Type == "NiPSysEmitterCtlr"
		if records[i].Type != "NiPSysModifierActiveCtlr" || present[int32(i)] {
			continue
		}
		ch, err := bindCurrentModifierActive(records, int32(i))
		if err != nil {
			return nil, err
		}
		combined.channels = append(combined.channels, ch)
	}
	if s == nil && len(combined.channels) == 0 && !hasEmitter {
		return nil, nil
	}
	return combined.Instance(), nil
}

func (p *InlinePlayback) addCurrentNamedModifier(id int32, name string) *currentNamedModifier {
	if p.namedModifiers == nil {
		p.namedModifiers = make(map[int32]*currentNamedModifier)
	}
	if found := p.namedModifiers[id]; found != nil {
		return found
	}
	v := &currentNamedModifier{name: name, namePresent: len(name) != 0}
	p.namedModifiers[id] = v
	return v
}

func (p *InlinePlayback) prepareCurrentModifierActives() {
	for _, c := range p.source.channels {
		if c.modifierActive != nil {
			p.addCurrentNamedModifier(c.controller, c.modifierActive.name)
		}
	}
}

func (p *InlinePlayback) sampleCurrentModifierActive(c *inlineChannel, state *inlineState, caller float32, cache *InlineTimeCache) error {
	if c.physicalController != nil && c.physicalController.life.terminal {
		return unsupportedCurrent("CURRENT ModifierActive borrow refers to a terminal controller")
	}
	named := p.namedModifiers[c.controller]
	if named == nil {
		return fmt.Errorf("missing physical CURRENT ModifierActive #%d", c.controller)
	}
	if issue := c.modifierActive.inputIssue; issue != nil {

		if c.clock.Flags&0x20 != 0 {
			state.scaled = -math.MaxFloat32
		} else if _, _, err := state.checkTime(c.clock, caller, cache); err != nil {
			return err
		}
		return issue
	}
	var sample func(float32) (byte, bool, error)
	if c.boolInput != nil {
		sample = func(at float32) (byte, bool, error) {
			memo := p.bools[c.boolInput.record]
			if memo == nil {
				return 0, false, errors.New("ModifierActive lacks its shared physical Bool input")
			}
			value, valid, err := memo.sample(c.boolInput.keys, at)
			var output byte
			if value {
				output = 1
			}
			return output, valid, err
		}
	}
	return named.updateActive(state, c.clock, caller, cache, sample)
}

func (p *InlinePlayback) PostLinkCurrentParticleControllers(origin *CurrentImport) error {
	if p == nil || len(p.namedModifiers) == 0 {
		return nil
	}
	if p.namedModifierPostLinkIssue != nil {
		return p.namedModifierPostLinkIssue
	}
	if origin == nil || origin.controls != p || origin.rig == nil {
		return errors.New("named particle PostLink lacks its existing CURRENT controls/import owner")
	}
	records := origin.rig.geometry.Walk.Records
	owner, supported := origin.runtime.(CurrentParticleModifierLookup)
	for p.namedModifierPostLinkNext < len(records) {
		id := int32(p.namedModifierPostLinkNext)
		if c := p.namedModifiers[id]; c != nil {

			if origin.hasPhysicalNamedController(id, c) {
				p.namedModifierPostLinkNext++
				continue
			}
			clock := records[id].Clock
			if clock == nil {
				p.namedModifierPostLinkIssue = errors.New("named particle PostLink lost its loaded controller")
				return p.namedModifierPostLinkIssue
			}
			err := c.postLink(func() (currentParticleModifierTarget, error) {
				if clock.Target == -1 {
					return currentParticleModifierTarget{}, nil
				}
				if !supported {
					return currentParticleModifierTarget{}, unsupportedCurrent("named particle Target has no current System lookup owner")
				}
				occurrence, err := origin.RecordOccurrence(int(clock.Target))
				if err != nil {
					return currentParticleModifierTarget{}, err
				}
				return currentParticleModifierTarget{owner: owner, occurrence: occurrence, present: true}, nil
			})
			if err != nil {
				p.namedModifierPostLinkIssue = err
				return err
			}
		}
		p.namedModifierPostLinkNext++
	}
	return nil
}

func (p *InlinePlayback) cloneCurrentNamedModifiers(source *InlinePlayback) {
	p.namedModifierPostLinkNext, p.namedModifierPostLinkIssue = source.namedModifierPostLinkNext, source.namedModifierPostLinkIssue
	p.namedModifiers = make(map[int32]*currentNamedModifier, len(source.namedModifiers))
	for id, c := range source.namedModifiers {
		v := *c
		v.rawName = nil
		if c.cached != nil {
			ref := *c.cached
			v.cached = &ref
			v.ownerIssue = unsupportedCurrent("named particle snapshot requires its actual runtime owner remap")
		}
		p.namedModifiers[id] = &v
	}
}

func (p *InlinePlayback) RebaseCurrentParticleModifierOwner(from, to CurrentParticleModifierLookup) error {
	if p == nil || len(p.namedModifiers) == 0 {
		return nil
	}
	if from == nil || to == nil {
		return errors.New("named particle snapshot lacks its runtime owner mapping")
	}
	for id, c := range p.namedModifiers {
		v, err := c.snapshot(func(owner CurrentParticleModifierLookup) (CurrentParticleModifierLookup, error) {
			if owner != from {
				return nil, errors.New("named particle snapshot reached another runtime namespace")
			}
			return to, nil
		})
		if err != nil {
			return err
		}
		p.namedModifiers[id] = v
	}
	return nil
}
