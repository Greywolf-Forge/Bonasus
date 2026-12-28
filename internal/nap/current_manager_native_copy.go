// SPDX-License-Identifier: MIT
package nap

import "math"

type currentNativeManagerState struct {
	copyTemp, processTemp           CurrentControllerSequenceSlot
	palettePendingRetain            bool
	copied, processed, aliasesReady bool
}

func (c *nativeInlineCopy) copyManager(source, fresh *currentActorManager) error {
	if source == nil || fresh == nil || source.physical == nil || fresh.physical == nil ||
		source.physical.manager != source || fresh.physical.manager != fresh || fresh.native != nil {
		return unsupportedCurrent("native Manager Copy lacks its actual default allocation")
	}
	state := new(currentNativeManagerState)
	fresh.native = state
	fresh.cumulative = source.cumulative
	for j := 0; j < len(source.sequences); j++ {
		old := source.sequences[j]
		if old == nil {
			continue
		}
		if old.physical == nil {
			return unsupportedCurrent("native Manager Copy reached a Sequence without its typed allocation")
		}
		next, err := c.directSequence(old.physical)
		if err != nil {
			return err
		}
		if next.manager != nil || !next.sourceManager.isNull() {
			continue
		}
		next.manager = fresh
		next.sourceManager = currentSourceRootReference{controller: fresh.physical}
		if !next.targetNamePresent {
			target := fresh.physical.target
			if target == nil || target.record == nil {
				return unsupportedCurrent("native Manager root-name fallback requires its actual copied Target")
			}
			if err := next.replaceName(true, target.nameOwner.borrow(target.namePresent)); err != nil {
				return err
			}
		}
		if err = state.copyTemp.Set(CurrentControllerSequenceReference{sequence: next}); err != nil {
			return err
		}
		if len(fresh.sequences) >= math.MaxUint16 {
			return unsupportedCurrent("native Manager Copy exceeds its physical WORD sequence array")
		}
		index := len(fresh.sequences)
		owner := new(CurrentControllerSequenceSlot)
		fresh.sequenceOwners = append(fresh.sequenceOwners, owner)
		fresh.sequences = append(fresh.sequences, nil)
		if err = owner.Set(state.copyTemp.Borrow()); err != nil {
			return err
		}
		fresh.sequences[index] = &next.currentActorSequence
		if !next.namePresent {
			return unsupportedCurrent("native Manager name index requires the actual non-NULL Sequence name")
		}
		fresh.sequenceNames[next.name] = index
		if err = state.copyTemp.Clear(); err != nil {
			return err
		}
	}
	if source.palette != nil {
		palette, err := c.directPalette(source.palette)
		if err != nil {
			return err
		}
		if fresh.palette != palette {
			if err = fresh.palette.release(); err != nil {
				return err
			}
			fresh.palette = palette
			state.palettePendingRetain = true
			if err = palette.retain(); err != nil {
				return err
			}
			state.palettePendingRetain = false
		}
	}
	state.copied = true
	return nil
}

func (c *nativeInlineCopy) processManager(source *currentActorManager) error {
	for j := 0; j < len(source.sequences); j++ {
		sequence := source.sequences[j]
		if sequence == nil {
			continue
		}
		if sequence.physical == nil {
			return unsupportedCurrent("native Manager Process reached an untyped Sequence")
		}
		if err := c.processSequence(sequence.physical); err != nil {
			return err
		}
		if source.currentControllerBank == nil || source.origin == nil ||
			source.physical.target == nil || !source.origin.tree.valid(source.master) ||
			source.origin.tree.nodes[source.master] != source.physical.target {
			return unsupportedCurrent("native Manager original Bind lacks its actual Target/bank")
		}
		if err := source.bindPhysicalSequenceBody(sequence, linkedPhysicalSequenceDescriptorCString,
			prepareNativeSequenceTransform); err != nil {
			return err
		}
	}
	header := c.controllerCopies[source.physical]
	if header == nil || header.manager == nil || header.manager.physical != header ||
		header.manager.native == nil || !header.manager.native.copied {
		return unsupportedCurrent("native Manager Process lacks its registered completed Copy")
	}
	fresh, state := header.manager, header.manager.native
	for j := uint32(0); j < source.activeVector.count; j++ {
		if j >= uint32(len(source.activeVector.cells)) {
			return unsupportedCurrent("native Manager active vector lost its physical backing")
		}
		old := source.activeVector.cells[j].Borrow().sequence
		value := old
		hit := false
		if mapped := c.sequenceCopies[old]; mapped != nil {
			value, hit = mapped, true
		}
		if hit {
			if err := state.processTemp.Set(CurrentControllerSequenceReference{sequence: value}); err != nil {
				return err
			}
		}
		if err := fresh.activeVector.appendNative(CurrentControllerSequenceReference{sequence: value}); err != nil {
			return err
		}
		if hit {
			if err := state.processTemp.Clear(); err != nil {
				return err
			}
		}
	}
	if source.palette != nil {
		if err := c.processPalette(source.palette); err != nil {
			return err
		}
	}
	state.processed = true
	if err := c.aliasNativeManager(fresh); err != nil {
		return err
	}
	state.aliasesReady = true
	return nil
}

func prepareNativeSequenceTransform(track *trackBinding) error {
	if track == nil || track.physicalInput.interpolator == nil {
		return unsupportedCurrent("native Sequence lacks its actual Transform input")
	}
	input := track.physicalInput.interpolator
	if input.lookAt != nil {
		return preparePhysicalSequenceLookAt(track)
	}
	if input.path != nil {
		return preparePhysicalSequencePath(track)
	}
	if input.compact != nil {
		return input.preparePhysicalCompactSampler()
	}

	return preparePhysicalSequenceTransform(input, nil, nil)
}
