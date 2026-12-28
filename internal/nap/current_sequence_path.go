// SPDX-License-Identifier: MIT
package nap

func preparePhysicalSequencePath(track *trackBinding) error {
	if track == nil {
		return unsupportedCurrent("physical Sequence Path lacks its controlled-input identity")
	}
	p := track.physicalInput.interpolator
	if p == nil || track.physicalInput != (currentSequenceReference{interpolator: p}) ||
		track.sourceInput.physical != p || p.life.kind != "NiPathInterpolator" ||
		p.life.snapshot || p.life.terminal || !p.loaded || p.path == nil ||
		p.sampled != nil || p.data != nil || p.lookAt != nil || p.compact != nil {
		return unsupportedCurrent("physical Sequence Path lacks its live sole typed input")
	}
	return nil
}

func samplePhysicalSequencePath(track *trackBinding, at float32, owner *plotCurrentAV, out *KFTransform) (bool, error) {
	if err := preparePhysicalSequencePath(track); err != nil {
		return false, err
	}
	if out == nil || owner == nil || owner.origin == nil || owner.origin.tree == nil ||
		owner.replaced || owner.effectSnapshot || owner.effectLifetime == nil || owner.effectLifetime.terminal {
		return false, unsupportedCurrent("physical Path Multi lacks its actual target owner/output")
	}
	tree := owner.origin.tree
	return track.physicalInput.interpolator.samplePhysicalPath(at, func() NIFMatrix3Raw {
		return NIFMatrix3Raw(tree.constructionProfile().TextureMatrix)
	}, out, tree.pathBankProcess)
}
