// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentControllerSequence struct {
	currentActorSequence
	life    currentAnimationLifetime
	record  int
	binding *currentPhysicalSequenceBinding
	legacy  *currentLegacySequenceSource

	name, targetName                      string
	nameOwner, targetNameOwner            currentNameOwner
	namePresent, targetNamePresent        bool
	nameFreed, targetNameFreed            bool
	count, grow                           uint16
	blocks                                []currentSequenceBlock
	descriptors                           []currentSequenceDescriptor
	blocksAllocated, descriptorsAllocated bool
	blocksFreed, descriptorsFreed         bool
	blockDelete, descriptorDelete         int
	blockDeletePhase                      uint8

	text                       currentSourceRootSlot
	palette                    sequencePaletteSlot
	sourceManager              currentSourceRootReference
	reference                  *currentControllerSequence
	textRecord, managerRecord  int32
	cycle                      uint32
	frequency, start, stop     float32
	loaded, linked, postLinked bool
}

type currentSequenceBlock struct {
	input      currentSequenceSlot
	controller sequenceControllerSlot
	blend      *currentBlend
	blendIndex uint8
}

type currentSequenceDescriptor struct {
	palette sequencePaletteSlot
	offsets [5]uint16
}

func newCurrentControllerSequence() *currentControllerSequence {
	s := &currentControllerSequence{
		life: currentAnimationLifetime{kind: "NiControllerSequence"}, record: -1,
		textRecord: -1, managerRecord: -1,
		frequency: 1, start: math.MaxFloat32, stop: -math.MaxFloat32,
	}
	s.physical = s
	s.time.construct()
	return s
}

func (s *currentControllerSequence) retain() error {
	if s == nil {
		return nil
	}
	return s.life.retain()
}
func (s *currentControllerSequence) release() error {
	if s == nil {
		return nil
	}
	return s.life.release(func() error {

		if s.life.phase == 0 {
			if !s.nameFreed {
				if _, _, err := s.nameOwner.physicalValue(s.namePresent); err != nil {
					return err
				}
				if err := s.nameOwner.release(); err != nil {
					return err
				}
				s.nameFreed = s.namePresent
			}
			if !s.targetNameFreed {
				if _, _, err := s.targetNameOwner.physicalValue(s.targetNamePresent); err != nil {
					return err
				}
				if err := s.targetNameOwner.release(); err != nil {
					return err
				}
				s.targetNameFreed = s.targetNamePresent
			}
			s.blockDelete = len(s.blocks)
			s.life.phase = 1
		}
		if s.life.phase == 1 {
			for s.blockDelete > 0 {
				b := &s.blocks[s.blockDelete-1]

				if s.blockDeletePhase == 0 {
					if err := b.controller.releaseMember(); err != nil {
						return err
					}
					s.blockDeletePhase = 1
				}
				if err := b.input.releaseMember(); err != nil {
					return err
				}
				s.blockDelete--
				s.blockDeletePhase = 0
			}
			s.blocksFreed = s.blocksAllocated
			s.descriptorDelete = len(s.descriptors)
			s.life.phase = 2
		}
		if s.life.phase == 2 {
			for s.descriptorDelete > 0 {
				d := &s.descriptors[s.descriptorDelete-1]
				if err := d.palette.releaseMember(); err != nil {
					return err
				}
				s.descriptorDelete--
			}
			s.descriptorsFreed = s.descriptorsAllocated
			s.life.phase = 3
		}
		if s.life.phase == 3 {
			if err := s.palette.releaseMember(); err != nil {
				return err
			}
			s.life.phase = 4
		}
		if s.life.phase == 4 {
			if err := s.text.releaseMember(); err != nil {
				return err
			}
			s.life.phase = 5
		}
		s.life.retired = true
		return nil
	})
}

type CurrentControllerSequenceReference struct{ sequence *currentControllerSequence }

func (r CurrentControllerSequenceReference) IsNull() bool   { return r.sequence == nil }
func (r CurrentControllerSequenceReference) Retain() error  { return r.sequence.retain() }
func (r CurrentControllerSequenceReference) Release() error { return r.sequence.release() }
func (r CurrentControllerSequenceReference) ReferenceCount() (uint32, error) {
	if r.sequence == nil {
		return 0, nil
	}
	if r.sequence.life.snapshot {
		return 0, unsupportedCurrent("sequence snapshot has no native count")
	}
	return r.sequence.life.references, nil
}

type CurrentSequenceTiming struct {
	Frequency float32
	Start     float32
	Stop      float32
}

func (r CurrentControllerSequenceReference) Timing() (CurrentSequenceTiming, error) {
	p := r.sequence
	if p == nil || p.life.terminal || p.life.snapshot {
		return CurrentSequenceTiming{}, unsupportedCurrent("Sequence timing requires a live physical allocation")
	}
	return CurrentSequenceTiming{Frequency: p.frequency, Start: p.start, Stop: p.stop}, nil
}

func (r CurrentControllerSequenceReference) TextKeys() ([]NIFTextKey, error) {
	if r.sequence == nil {
		return nil, nil
	}
	p := r.sequence
	if p.life.terminal {
		return nil, unsupportedCurrent("terminal Sequence has no readable TextKeys owner")
	}
	value := p.text.value
	if value.isNull() {
		return nil, nil
	}
	e := value.extra
	if e == nil || e.kind != "NiTextKeyExtraData" || e.current == nil || e.current.terminal {
		return nil, unsupportedCurrent("Sequence TextKeys slot has no qualified live ExtraData")
	}
	return e.TextKeys(), nil
}

func (r CurrentControllerSequenceReference) Input(index int) (CurrentInterpolatorReference, error) {
	if r.sequence == nil || index < 0 || index >= len(r.sequence.blocks) {
		return CurrentInterpolatorReference{}, errors.New("sequence block index outside its physical array")
	}
	value := r.sequence.blocks[index].input.value
	if !value.isNull() && value.interpolator == nil && value.scalar == nil && value.point3 == nil {
		return CurrentInterpolatorReference{}, unsupportedCurrent("sequence block input has no qualified interpolator view")
	}
	return CurrentInterpolatorReference{transform: value.interpolator, scalar: value.scalar, point3: value.point3}, nil
}
func (r CurrentControllerSequenceReference) Controller(index int) (CurrentControllerReference, error) {
	if r.sequence == nil || index < 0 || index >= len(r.sequence.blocks) {
		return CurrentControllerReference{}, errors.New("sequence block index outside its physical array")
	}
	value := r.sequence.blocks[index].controller.value
	if !value.isNull() && value.controller == nil {
		return CurrentControllerReference{}, unsupportedCurrent("sequence block controller has no qualified TimeController view")
	}
	return CurrentControllerReference{controller: value.controller}, nil
}

type CurrentControllerSequenceSlot struct{ slot currentSourceRootSlot }

func (s *CurrentControllerSequenceSlot) Borrow() CurrentControllerSequenceReference {
	if s == nil {
		return CurrentControllerSequenceReference{}
	}
	return CurrentControllerSequenceReference{sequence: s.slot.value.sequence}
}
func (s *CurrentControllerSequenceSlot) Set(value CurrentControllerSequenceReference) error {
	if s == nil {
		return errors.New("nil Sequence owner slot")
	}
	return s.slot.Set(currentSourceRootReference{sequence: value.sequence})
}
func (s *CurrentControllerSequenceSlot) Clear() error {
	return s.Set(CurrentControllerSequenceReference{})
}

func (s *currentControllerSequence) bindNameProcess(p *EffectIssuer) {
	s.nameOwner = currentNameOwner{manager: p.currentNames()}
	s.targetNameOwner = currentNameOwner{manager: p.currentNames()}
}

func (s *currentControllerSequence) loadName(target bool, value string, present bool) error {
	owner := &s.nameOwner
	if target {
		owner = &s.targetNameOwner
	}
	if err := owner.manager.load(owner, currentNameLiteral(value, present)); err != nil {
		return err
	}
	return s.observeName(target)
}

func (s *currentControllerSequence) replaceName(target bool, input currentNameInput) error {
	if s == nil || s.life.snapshot || s.life.terminal {
		return unsupportedCurrent("Sequence name requires a live physical receiver")
	}
	owner, present := &s.nameOwner, s.namePresent
	if target {
		owner, present = &s.targetNameOwner, s.targetNamePresent
	}
	if _, _, err := owner.physicalValue(present); err != nil {
		return err
	}
	if err := owner.manager.replace(owner, input); err != nil {
		return err
	}
	return s.observeName(target)
}

func (s *currentControllerSequence) observeName(target bool) error {
	owner := &s.nameOwner
	if target {
		owner = &s.targetNameOwner
	}
	value, present, err := owner.value()
	if err != nil {
		return err
	}
	if target {
		s.targetName, s.targetNamePresent = value, present
	} else {
		s.name, s.namePresent = value, present
	}
	return nil
}
