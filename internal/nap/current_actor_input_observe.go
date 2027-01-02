// SPDX-License-Identifier: MIT
package nap

import "fmt"

type CurrentSequenceInputs struct {
	Blocks, Attached, LookAt int
	SourceBlocks             []int                 `json:",omitempty"`
	NullInputs               []int                 `json:",omitempty"`
	Unbound                  []CurrentUnboundInput `json:",omitempty"`
	MissingAims              []int                 `json:",omitempty"`
	ExtendedTransforms       []int                 `json:",omitempty"`
	ZeroFilledIDs            []int                 `json:",omitempty"`
	CaseTransforms           []int                 `json:",omitempty"`
	CaseAlpha                []int                 `json:",omitempty"`
	ConstructedSingles       []int                 `json:",omitempty"`
}

func (s *currentActorSequence) sourceBlockOrder() ([]int, error) {
	if s.clip == nil || len(s.clip.bindings) != len(s.bindings) {
		return nil, unsupportedCurrent("input observation lost its original controlled blocks")
	}
	positions := make(map[*trackBinding]int, len(s.bindings))
	for i := range s.clip.bindings {
		positions[&s.clip.bindings[i]] = i
	}
	order := make([]int, len(s.bindings))
	for i := range s.bindings {
		source := s.bindings[i].source
		index, ok := positions[source]
		if !ok {
			return nil, unsupportedCurrent("input observation lost the original block for slot %d", i)
		}
		order[i] = index
		delete(positions, source)
	}
	return order, nil
}

type CurrentUnboundInput struct {
	Block                        int
	Target, Property, Controller string
	ControllerID                 *string `json:",omitempty"`
	InterpolatorID               *string `json:",omitempty"`
	Retained                     bool
	Reason                       string
}

type currentBindingMiss uint8

const (
	bindUnobserved currentBindingMiss = iota
	bindMissingTarget
	bindMissingProperty
	bindMissingController
	bindControllerID
	bindTransformCapacity
	bindMissingAim
	bindEmitterChannel
	bindMorphChannel
	bindMultiChannel
	bindReleased
)

func (m currentBindingMiss) reason() string {
	return [...]string{
		bindUnobserved:        "unobserved",
		bindMissingTarget:     "target absent from AV palette",
		bindMissingProperty:   "no matching local property or AV controller",
		bindMissingController: "no controller of the requested type",
		bindControllerID:      "controller identifier mismatch",
		bindTransformCapacity: "transform array full and no matching single controller",
		bindMissingAim:        "unresolved LookAt aim",
		bindEmitterChannel:    "unresolved emitter channel",
		bindMorphChannel:      "unresolved morph channel",
		bindMultiChannel:      "unresolved retained transform channel",
		bindReleased:          "binding released",
	}[m]
}

func (a *CurrentActor) ObserveSequenceInputs(id uint16) (CurrentSequenceInputs, error) {
	var out CurrentSequenceInputs
	s := a.sequence(id)
	if s == nil {
		return out, fmt.Errorf("%w %d", ErrAbsentAction, id)
	}
	p := s.physical
	if a.terminal || p == nil || p.life.terminal || p.life.retired || p.life.snapshot {
		return out, unsupportedCurrent("input observation requires a live physical sequence")
	}
	if len(p.descriptors) != len(p.blocks) || len(s.bindings) != len(p.blocks) {
		return out, unsupportedCurrent("input observation lost its physical descriptors or binding order")
	}
	order, err := s.sourceBlockOrder()
	if err != nil {
		return out, err
	}
	out.SourceBlocks = order
	out.Blocks, out.Attached = len(p.blocks), len(s.attachments)
	for i := range p.blocks {
		block := &p.blocks[i]
		if block.input.value.isNull() {
			out.NullInputs = append(out.NullInputs, i)
			continue
		}
		if block.blend == nil {
			u := CurrentUnboundInput{Block: i, Retained: !block.controller.value.isNull(), Reason: s.bindings[i].miss.reason()}
			for j, field := range [...]*string{&u.Target, &u.Property, &u.Controller} {
				text, _, err := physicalSequenceDescriptorString(&p.descriptors[i], j)
				if err != nil {
					return out, err
				}
				*field = text
			}
			for j, field := range [...]**string{&u.ControllerID, &u.InterpolatorID} {
				text, present, err := physicalSequenceDescriptorString(&p.descriptors[i], j+3)
				if err != nil {
					return out, fmt.Errorf("unbound block %d descriptor %d: %w", i, j+3, err)
				}
				if present {
					*field = &text
				}
			}
			out.Unbound = append(out.Unbound, u)
		} else if s.bindings[i].zeroFilledID {
			out.ZeroFilledIDs = append(out.ZeroFilledIDs, i)
		} else if c := block.controller.value.controller; c != nil && c.kfSingle {
			out.ConstructedSingles = append(out.ConstructedSingles, i)
		} else if c := block.controller.value.controller; c != nil && c.multi != nil && c.multi.additional != 0 {
			slot := s.bindings[i].target
			if slot < 0 || slot >= len(c.multi.blends) || c.multi.blends[slot] != block.blend || c.multi.additional > c.multi.count {
				return out, unsupportedCurrent("input observation lost the extended transform slot")
			}
			if slot >= int(c.multi.count-c.multi.additional) {
				out.ExtendedTransforms = append(out.ExtendedTransforms, i)
			}
		}
		if block.blend != nil && s.bindings[i].caseTransform {
			out.CaseTransforms = append(out.CaseTransforms, i)
		}
		if block.blend != nil && s.bindings[i].caseAlpha {
			out.CaseAlpha = append(out.CaseAlpha, i)
		}
		if input := block.input.value.interpolator; input != nil && input.lookAt != nil {
			look, err := input.liveLookAtBody()
			if err != nil {
				return out, err
			}
			out.LookAt++
			if look.aim == nil {
				out.MissingAims = append(out.MissingAims, i)
			}
		}
	}
	return out, nil
}
