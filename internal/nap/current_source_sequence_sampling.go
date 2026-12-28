// SPDX-License-Identifier: MIT
package nap

func (b *currentControllerBank) sampleSequenceTransform(track *trackBinding, at float32, object int) (KFTransform, bool, error) {
	out := currentBlendInvalidTransform()
	var owner *plotCurrentAV
	if b != nil && b.origin != nil && b.origin.tree != nil && b.origin.tree.valid(object) {
		owner = b.origin.tree.nodes[object]
	}
	valid, err := b.sampleSequenceTransformInto(track, at, object, owner, &out)
	return out, valid, err
}

func (b *currentControllerBank) sampleSequenceTransformInto(track *trackBinding, at float32, object int, owner *plotCurrentAV, out *KFTransform) (bool, error) {
	if out == nil {
		return false, unsupportedCurrent("Transform producer lacks its caller output")
	}
	if boolInput, err := currentBoolTransformReceiver(track); boolInput || err != nil {
		return false, err
	}
	if track != nil && track.physicalInput.interpolator != nil && !track.physicalInput.interpolator.life.snapshot {
		return samplePhysicalSequenceTransformAtOwnerInto(track, at, owner, out)
	}
	if b == nil || b.actor == nil {
		return false, unsupportedCurrent("legacy Transform producer requires its actual Actor")
	}
	value, valid, err := b.actor.sampleInputTransform(track, at, object)
	if err == nil && valid {
		*out = value
	}
	return valid, err
}
func (b *currentControllerBank) sampleSequenceFloat(track *trackBinding, at float32) (float32, bool, error) {
	if track != nil && track.physicalInput.scalar != nil && !track.physicalInput.scalar.life.snapshot {
		return samplePhysicalSequenceFloat(track, at)
	}
	if b.actor == nil {
		return 0, false, unsupportedCurrent("legacy Float producer requires its actual Actor")
	}
	return b.actor.sampleInputFloat(track, at)
}
func (b *currentControllerBank) sampleSequenceBool(track *trackBinding, at float32) (byte, bool, error) {
	if track != nil && track.physicalInput.scalar != nil && !track.physicalInput.scalar.life.snapshot {
		return samplePhysicalSequenceBool(track, at)
	}
	if b.actor == nil {
		return 0, false, unsupportedCurrent("legacy Bool producer requires its actual Actor")
	}
	return b.actor.bools.sample(track, at)
}

func physicalSequencePoint3Input(track *trackBinding) (*currentPoint3Interpolator, error) {
	if track == nil {
		return nil, unsupportedCurrent("physical Sequence Point3 lacks its input metadata")
	}
	p := track.physicalInput.point3
	id := track.sourceInput
	if p == nil || p.life.terminal || p.life.snapshot || !p.loaded || p.pointKnown != 0x0fff ||
		!isCurrentPhysicalPoint3Kind(p.life.kind) ||
		id.point3 != p || id.record != int32(p.record) {
		return nil, unsupportedCurrent("physical Sequence Point3 has no live completed typed input")
	}
	return p, nil
}

func preparePhysicalSequencePoint3(track *trackBinding) error {
	p, err := physicalSequencePoint3Input(track)
	if err != nil {
		return err
	}
	id := track.sourceInput
	if id.file == nil || id.record < 0 || int(id.record) >= len(id.file.Records) {
		return unsupportedCurrent("physical Sequence Point3 lacks its loaded input identity")
	}
	return p.preparePhysicalPoint3Sampler()
}

func (b *currentControllerBank) sampleSequencePoint3(track *trackBinding, at float32) ([3]float32, bool, error) {
	if track != nil && track.physicalInput.point3 != nil && !track.physicalInput.point3.life.snapshot {
		if err := preparePhysicalSequencePoint3(track); err != nil {
			return [3]float32{}, false, err
		}
		return track.physicalInput.point3.sampled.sample(at)
	}
	if b.actor == nil {
		return [3]float32{}, false, unsupportedCurrent("legacy Point3 producer requires its actual Actor")
	}
	return b.actor.points.sample(track, at)
}
