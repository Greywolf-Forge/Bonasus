// SPDX-License-Identifier: MIT
package nap

func (a *currentControllerBank) sampleSnapshotManagedSingle(id int32, producer *currentManagedController) error {
	if a == nil || a.actor == nil || a.origin == nil || a.origin.controls == nil ||
		a.origin.tree == nil || a.origin.sourceRoot != nil || a.origin.managed != a || producer == nil ||
		producer.bank != a || a.controllers[int(id)] != producer || producer.physical == nil {
		return unsupportedCurrent("snapshot Single lacks its copied controller bank")
	}
	c := producer.physical
	kind := c.life.kind
	if !c.life.snapshot || c.life.references != 0 || c.life.terminal || !c.loaded || !c.linked ||
		c.state == nil || c.clock.Flags&0x20 == 0 ||
		(kind != "NiTransformController" && kind != "NiVisController" && kind != "NiAlphaController") ||
		a.controllerKind(id) != kind {
		return unsupportedCurrent("snapshot Single lacks its completed copied managed header")
	}
	p := a.origin.controls
	if p.source == nil {
		return unsupportedCurrent("snapshot Single lacks its copied playback clock")
	}

	for index := range p.source.channels {
		if p.source.channels[index].physicalController != c {
			continue
		}
		if index >= len(p.states) || c.state != &p.states[index] {
			return unsupportedCurrent("snapshot Single lost its copied playback clock alias")
		}
	}
	return a.sampleManagedSingleState(id, producer, true)
}

func requireSnapshotSingleBlend(c *currentTimeController, blend *currentBlend) error {
	if blend == nil || blend.life == nil || !blend.life.snapshot || blend.life.references != 0 ||
		blend.life.terminal || blend.life.kind != currentPhysicalSingleBlendType(c.life.kind) ||
		c.input != nil || c.scalar != nil || blend.attachment != nil || blend.removal != nil ||
		blend.deletingInputs || blend.inputsFreed {
		return unsupportedCurrent("snapshot Single reached a foreign or unfinished typed Blend")
	}
	return nil
}

func (a *currentControllerBank) requireSnapshotSingleTransform(track *trackBinding) error {
	if track == nil {
		return unsupportedCurrent("snapshot Single Transform lacks its copied input")
	}
	p := track.physicalInput.interpolator
	if p == nil || !p.life.snapshot || p.life.references != 0 || p.life.terminal || !p.loaded ||
		p.sampled == nil || p.sampled.source == nil || track.sourceInput.physical != p ||
		a.actor.transforms[track.sourceInput] != p.sampled {
		return unsupportedCurrent("snapshot Single Transform lost its copied input/state alias")
	}
	if p.data != nil && (!p.data.life.snapshot || p.data.life.references != 0 ||
		p.data.life.terminal || !p.data.loaded || p.data.pending != nil) {
		return unsupportedCurrent("snapshot Single Transform retains a foreign or unfinished Data owner")
	}
	switch p.life.kind {
	case "NiTransformInterpolator":
		var data *KFCurve
		if p.data != nil {
			data = &p.data.value
		}
		if p.compact != nil || p.sampled.source.data != data {
			return unsupportedCurrent("snapshot Single Transform lost its copied Data alias")
		}
	case "NiBSplineCompTransformInterpolator":
		if p.compact == nil || p.sampled.source.compact != p.compact || p.sampled.compact == nil ||
			p.compactDataPending || p.compactBasisPending ||
			p.sampled.compact.data != p.compactData || p.sampled.compact.basis != p.compactBasis {
			return unsupportedCurrent("snapshot Single compact Transform lost its copied owner aliases")
		}
		if data := p.compactData; data != nil && (!data.life.snapshot || data.life.references != 0 ||
			data.life.terminal || !data.loaded) {
			return unsupportedCurrent("snapshot Single compact Transform retains foreign Data")
		}
		if basis := p.compactBasis; basis != nil && (!basis.life.snapshot || basis.life.references != 0 ||
			basis.life.terminal || !basis.loaded) {
			return unsupportedCurrent("snapshot Single compact Transform retains a foreign Basis")
		}
	default:
		return unsupportedCurrent("snapshot Single Transform input lacks its qualified value receiver")
	}
	return nil
}

func (a *currentControllerBank) requireSnapshotSingleBool(track *trackBinding) error {
	if track == nil {
		return unsupportedCurrent("snapshot Single Bool lacks its copied input")
	}
	p := track.physicalInput.scalar
	if p == nil || !p.life.snapshot || p.life.references != 0 || p.life.terminal || !p.loaded ||
		p.boolean == nil || track.sourceInput.scalar != p || a.actor.bools[track.sourceInput] != p.boolean ||
		(p.life.kind != "NiBoolInterpolator" && p.life.kind != "NiBoolTimelineInterpolator") ||
		p.data.pendingRetain || p.data.released {
		return unsupportedCurrent("snapshot Single Bool lost its copied input/state alias")
	}
	if data := p.data.Borrow().data; data != nil && (!data.life.snapshot || data.life.references != 0 ||
		data.life.terminal || !data.loaded) {
		return unsupportedCurrent("snapshot Single Bool retains a foreign or unfinished Data owner")
	}
	return nil
}

func (a *currentControllerBank) requireSnapshotSingleFloat(track *trackBinding) error {
	if track == nil || track.scalar == nil || track.physicalInput.scalar == nil {
		return unsupportedCurrent("snapshot Single Float lacks its copied input")
	}
	p := track.physicalInput.scalar
	if err := requireSnapshotTextureFloat(p); err != nil {
		return err
	}
	if track.sourceInput.scalar != p || a.actor.floats[track.sourceInput] != p.floating {
		return unsupportedCurrent("snapshot Single Float lost its copied input/state alias")
	}
	return nil
}

func (a *currentControllerBank) snapshotSingleAVTarget(producer *currentManagedController) (*plotCurrentAV, error) {
	c := producer.physical
	target := c.target
	if target == nil || c.propertyTarget != nil || c.propertySnapshot != nil || !target.effectSnapshot || target.effectLifetime != nil {
		return nil, unsupportedCurrent("snapshot Single reached a NULL, property or native AV target")
	}
	tree := a.origin.tree
	if target.origin == nil || target.origin.tree != tree {
		return nil, unsupportedCurrent("snapshot Single reached an AV outside its copied tree")
	}
	for _, node := range tree.nodes {
		if node == target {
			return target, nil
		}
	}
	return nil, unsupportedCurrent("snapshot Single reached an AV outside its copied tree")
}
