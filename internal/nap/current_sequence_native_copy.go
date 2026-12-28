// SPDX-License-Identifier: MIT
package nap

import "errors"

func (p *EffectIssuer) cloneCurrentSequenceNative(source *currentControllerSequence) (fresh *currentControllerSequence, err error) {
	if p == nil || p.next.Load() < 1 {
		return nil, errors.New("native Sequence clone has no initialized process issuer")
	}
	c := newNativeCopyContext(p.nativeClonePolicy(), p)
	defer func() {
		if err != nil {
			err = &CurrentNativeCloneError{cause: err, sequencePrefix: fresh, context: c}
		}
	}()
	fresh, err = c.directSequence(source)
	if err != nil {
		return fresh, err
	}
	err = c.processSequence(source)
	return fresh, err
}

func (c *nativeInlineCopy) directSequence(source *currentControllerSequence) (*currentControllerSequence, error) {
	if c == nil || source == nil || source.life.terminal || source.life.snapshot {
		return nil, unsupportedCurrent("native Sequence copy requires its live physical source")
	}
	if source.legacy != nil && !source.postLinked {
		return nil, unsupportedCurrent("native legacy Sequence copy requires completed SOURCE PostLink")
	}
	fresh := newCurrentControllerSequence()
	fresh.bindNameProcess(c.process)
	c.sequenceCopies[source] = fresh
	fresh.record = source.record
	fresh.textRecord, fresh.managerRecord = source.textRecord, source.managerRecord
	if err := fresh.replaceName(false, source.nameOwner.borrow(source.namePresent)); err != nil {
		return fresh, err
	}
	fresh.count, fresh.grow = source.count, source.grow
	fresh.blocks = make([]currentSequenceBlock, int(fresh.count))
	fresh.blocksAllocated = true
	for j := range fresh.blocks {
		fresh.blocks[j].blendIndex = 0xff
	}
	fresh.descriptors = make([]currentSequenceDescriptor, int(fresh.count))
	fresh.descriptorsAllocated = true
	for j := range fresh.descriptors {
		fresh.descriptors[j].offsets = [5]uint16{0xffff, 0xffff, 0xffff, 0xffff, 0xffff}
	}
	for j := range fresh.blocks {
		if j >= len(source.blocks) {
			return fresh, unsupportedCurrent("native Sequence Copy reached an absent physical block")
		}
		old, next := &source.blocks[j], &fresh.blocks[j]
		if !old.input.value.isNull() {

			managed := source.manager != nil || !source.sourceManager.isNull()
			input, err := c.sequenceInput(old.input.value.root())
			if err != nil {
				return fresh, err
			}
			if err = next.input.Set(input); err != nil {
				return fresh, err
			}
			if managed {
				next.blendIndex = old.blendIndex
			} else if !old.controller.value.isNull() {
				controller := old.controller.value.controller
				if controller == nil {
					return fresh, unsupportedCurrent("sequence controller cannot create its clone")
				}
				copied, err := c.directController(controller)
				if err != nil {
					return fresh, err
				}
				if err = next.controller.Set(currentSourceRootReference{controller: copied}); err != nil {
					return fresh, err
				}
			}
		}

		if j >= len(source.descriptors) {
			return fresh, unsupportedCurrent("native Sequence Copy reached an absent physical descriptor")
		}
		oldDescriptor, nextDescriptor := &source.descriptors[j], &fresh.descriptors[j]
		if err := nextDescriptor.palette.Set(oldDescriptor.palette.value.root()); err != nil {
			return fresh, err
		}
		nextDescriptor.offsets = oldDescriptor.offsets
	}
	fresh.time.weight = source.time.weight
	if err := fresh.text.Set(source.text.value); err != nil {
		return fresh, err
	}
	fresh.cycle, fresh.frequency = source.cycle, source.frequency
	fresh.start, fresh.stop = source.start, source.stop
	if err := fresh.replaceName(true, source.targetNameOwner.borrow(source.targetNamePresent)); err != nil {
		return fresh, err
	}
	if err := fresh.palette.Set(source.palette.value.root()); err != nil {
		return fresh, err
	}

	fresh.wire = source.wire
	fresh.physicalSource = source.physicalSource
	fresh.loaded, fresh.linked, fresh.postLinked = source.loaded, source.linked, source.postLinked
	return fresh, nil
}

func (c *nativeInlineCopy) sequenceInput(source currentSourceRootReference) (currentSourceRootReference, error) {
	switch {
	case source.interpolator != nil:
		value, err := c.controllerInput(source.interpolator)
		return currentSourceRootReference{interpolator: value}, err
	case source.point3 != nil:
		value, err := c.point3Input(source.point3)
		return currentSourceRootReference{point3: value}, err
	case source.scalar != nil:
		value, err := c.controllerScalar(source.scalar, false)
		return currentSourceRootReference{scalar: value}, err
	default:
		return currentSourceRootReference{}, unsupportedCurrent("native Sequence input CreateClone lacks its qualified physical interpolator")
	}
}

func (c *nativeInlineCopy) processSequence(source *currentControllerSequence) error {
	if c == nil || source == nil {
		return errors.New("native Sequence Process has no source context")
	}
	c.processed[source] = true
	fresh := c.sequenceCopies[source]
	if fresh == nil {
		return unsupportedCurrent("native Sequence Process lacks its registered copy")
	}
	for j := 0; j < int(source.count); j++ {
		if j >= len(source.blocks) {
			return unsupportedCurrent("native Sequence Process reached an absent physical block")
		}
		old := &source.blocks[j]
		if old.input.value.isNull() {
			continue
		}
		if source.manager != nil || !source.sourceManager.isNull() {
			if j >= len(fresh.blocks) {
				return unsupportedCurrent("native managed Sequence Process lost its copied physical block")
			}
			next := &fresh.blocks[j]
			if source.time.phase == 0 {
				if err := c.processSequenceInput(old.input.value.root()); err != nil {
					return err
				}
			} else {
				input, err := c.mappedSequenceInput(old.input.value.root())
				if err != nil {
					return err
				}
				if err = next.input.Set(input); err != nil {
					return err
				}
			}
			controller := old.controller.value.root()
			if !controller.isNull() {
				if controller.controller == nil {
					return unsupportedCurrent("native managed Sequence controller remap lacks its typed body")
				}
				if mapped := c.controllerCopies[controller.controller]; mapped != nil {
					controller = currentSourceRootReference{controller: mapped}
				}
			}
			if err := next.controller.Set(controller); err != nil {
				return err
			}
			next.blend = old.blend
			if mapped := c.blendCopies[old.blend]; mapped != nil {
				next.blend = mapped
			}
			continue
		}
		switch input := old.input.value; {
		case input.interpolator != nil:
			if err := c.processTransformInput(input.interpolator); err != nil {
				return err
			}
		case input.point3 != nil:
			c.processed[input.point3] = true
		case input.scalar != nil:
			c.processed[input.scalar] = true
		default:
			return unsupportedCurrent("native Sequence input Process lacks its qualified physical interpolator")
		}
		if !old.controller.value.isNull() {
			controller := old.controller.value.controller
			if controller == nil {
				return unsupportedCurrent("sequence controller cannot resolve clone links")
			}
			if err := c.processController(controller); err != nil {
				return err
			}
		}
	}

	manager := source.sourceManager
	if source.manager != nil {
		physical := source.manager.physical
		if physical == nil || physical.manager != source.manager ||
			(!manager.isNull() && manager.controller != physical) {
			return unsupportedCurrent("native Sequence +3C has conflicting physical Manager aliases")
		}
		manager = currentSourceRootReference{controller: physical}
	}
	if !manager.isNull() {
		if manager.controller == nil || manager.controller.manager == nil || manager.controller.manager.physical != manager.controller {
			return unsupportedCurrent("native Sequence Manager remap lacks its typed header")
		}
		if mapped := c.controllerCopies[manager.controller]; mapped != nil {
			if mapped.manager == nil || mapped.manager.physical != mapped {
				return unsupportedCurrent("native Sequence Manager remap lost its canonical typed manager")
			}
			manager = currentSourceRootReference{controller: mapped}
		}
	}
	fresh.sourceManager, fresh.manager = manager, nil
	if manager.controller != nil {
		fresh.manager = manager.controller.manager
	}
	fresh.link = source.link
	if source.link != nil && source.link.physical != nil {
		if mapped := c.sequenceCopies[source.link.physical]; mapped != nil {
			fresh.link = &mapped.currentActorSequence
		}
	}
	fresh.reference = source.reference
	if mapped := c.sequenceCopies[source.reference]; mapped != nil {
		fresh.reference = mapped
	}
	return nil
}

func finishRawCurrentSequence(sequence *currentControllerSequence) error {
	if sequence == nil {
		return nil
	}
	if sequence.life.snapshot {
		return unsupportedCurrent("native Sequence raw cleanup reached a snapshot")
	}
	if !sequence.life.terminal {
		if sequence.life.references != 0 {
			return errors.New("native Sequence raw cleanup reached an owned allocation")
		}
		sequence.life.terminal = true
	}
	return sequence.release()
}

func (c *nativeInlineCopy) processSequenceInput(input currentSourceRootReference) error {
	switch {
	case input.interpolator != nil:
		return c.processTransformInput(input.interpolator)
	case input.scalar != nil:
		c.processed[input.scalar] = true
	case input.point3 != nil:
		c.processed[input.point3] = true
	default:
		return unsupportedCurrent("native managed Sequence input Process lacks its qualified physical interpolator")
	}
	return nil
}

func (c *nativeInlineCopy) mappedSequenceInput(input currentSourceRootReference) (currentSourceRootReference, error) {
	switch {
	case input.interpolator != nil:
		if mapped := c.transformCopies[input.interpolator]; mapped != nil {
			return currentSourceRootReference{interpolator: mapped}, nil
		}
	case input.scalar != nil:
		if mapped := c.scalarCopies[input.scalar]; mapped != nil {
			return currentSourceRootReference{scalar: mapped}, nil
		}
	case input.point3 != nil:
		if mapped := c.point3Copies[input.point3]; mapped != nil {
			return currentSourceRootReference{point3: mapped}, nil
		}
	default:
		return currentSourceRootReference{}, unsupportedCurrent("native managed Sequence input remap lacks its qualified physical interpolator")
	}
	return input, nil
}
