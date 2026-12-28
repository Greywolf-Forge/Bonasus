// SPDX-License-Identifier: MIT
package nap

func currentBoolTransformReceiver(track *trackBinding) (bool, error) {
	if track == nil {
		return false, nil
	}
	actual := track.physicalInput.root()
	if !actual.isNull() {
		p := actual.scalar
		if p == nil {
			if actual.interpolator != nil {
				return false, nil
			}
			return false, unsupportedCurrent("Transform overload lacks a qualified physical receiver")
		}
		if p.life.kind != "NiBoolInterpolator" {
			return false, unsupportedCurrent("Transform overload is not qualified for %s", p.life.kind)
		}
		if actual != (currentSourceRootReference{scalar: p}) || track.sourceInput.scalar != p ||
			p.life.terminal || !p.loaded || p.boolean == nil {
			return false, unsupportedCurrent("Bool Transform overload lost its live physical input")
		}

		return true, nil
	}
	id := track.sourceInput
	if id.scalar != nil {
		return false, unsupportedCurrent("Bool Transform overload lost its physical receiver")
	}
	if id.file == nil || id.record < 0 || int(id.record) >= len(id.file.Records) {
		return false, nil
	}
	record := &id.file.Records[id.record]
	if record.Type != "NiBoolInterpolator" {
		return false, nil
	}
	if record.Interpolator == nil || id.physical != nil || id.point3 != nil {
		return false, unsupportedCurrent("decoded Bool Transform overload lacks its typed input")
	}
	return true, nil
}

func currentSequenceBoolTransform(block *currentSequenceBlock, track *trackBinding) (bool, error) {
	if block == nil || block.blend == nil || block.controller.value.controller == nil ||
		block.controller.value.controller.multi == nil || block.input.value.scalar == nil ||
		block.input.value.scalar.life.kind != "NiBoolInterpolator" {
		return false, nil
	}
	return currentBoolTransformReceiver(track)
}
