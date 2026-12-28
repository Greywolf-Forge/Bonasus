// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (p *InlinePlayback) updateSnapshotTexture(c *currentTimeController, caller float32, cache *InlineTimeCache, blendSample currentBlendFloatSample) error {
	if p == nil || p.source == nil || c == nil || !c.life.snapshot || c.life.references != 0 ||
		c.life.terminal || c.life.kind != "NiTextureTransformController" ||
		c.texture == nil || c.state == nil || !c.loaded || !c.linked {
		return unsupportedCurrent("snapshot Texture Update lacks its detached controller/playback")
	}
	clockAlias := false
	for index := range p.source.channels {
		channel := &p.source.channels[index]
		if channel.physicalController != c {
			continue
		}
		if index < len(p.states) && c.state == &p.states[index] &&
			p.textureControllers[channel.controller] == c.texture {
			clockAlias = true
			break
		}
	}
	if !clockAlias {
		return unsupportedCurrent("snapshot Texture controller is outside its copied playback")
	}
	return c.updateTextureState(caller, cache, blendSample, p)
}

func requireSnapshotTextureFloat(p *currentScalarInterpolator) error {
	return requireSnapshotPhysicalFloat(p, "Texture")
}

func requireSnapshotManagedTextureFloat(p *currentScalarInterpolator) error {
	var err error
	if p != nil && p.life.kind == "NiBSplineCompFloatInterpolator" {
		err = requireSnapshotPhysicalCompactFloat(p, "Texture")
	} else {
		err = requireSnapshotPhysicalFloat(p, "Texture")
	}
	if err != nil && p != nil {
		return fmt.Errorf("%w (input kind %q record %d)", err, p.life.kind, p.record)
	}
	return err
}

func requireSnapshotPhysicalFloat(p *currentScalarInterpolator, family string) error {
	if p == nil || !p.life.snapshot || p.life.references != 0 || p.life.terminal || !p.loaded ||
		p.life.kind != "NiFloatInterpolator" || p.floating == nil || p.floating.source == nil ||
		p.data.pendingRetain || p.data.released {
		return unsupportedCurrent("snapshot %s input lacks its detached Float state", family)
	}
	data := p.data.Borrow().data
	if data != nil && (!data.life.snapshot || data.life.references != 0 || data.life.terminal || !data.loaded) {
		return unsupportedCurrent("snapshot %s Float retains a foreign or unfinished Data owner", family)
	}
	keys, err := p.data.Borrow().Track()
	if err != nil {
		return err
	}
	if p.floating.source.keys != keys {
		return unsupportedCurrent("snapshot %s Float lost its copied key-data alias", family)
	}
	return nil
}

func requireSnapshotPhysicalCompactFloat(p *currentScalarInterpolator, family string) error {
	if p == nil || !p.life.snapshot || p.compact == nil || p.floating == nil ||
		p.life.kind != "NiBSplineCompFloatInterpolator" || p.life.references != 0 || p.life.terminal ||
		!p.loaded || p.scalarKnown != 0x0f || p.data.Borrow().data != nil ||
		p.compactDataPending || p.compactBasisPending || p.floating.source == nil ||
		p.floating.source.compact != p.compact || p.wire.Spline != p.compact ||
		p.floating.compact == nil || p.floating.compact.data != p.compactData ||
		p.floating.compact.basis != p.compactBasis {
		return unsupportedCurrent("snapshot %s compact Float lost its detached owner aliases", family)
	}
	if d := p.compactData; d != nil && (!d.life.snapshot || d.life.references != 0 || d.life.terminal || !d.loaded) {
		return unsupportedCurrent("snapshot %s compact Float retains foreign Data", family)
	}
	if b := p.compactBasis; b != nil && (!b.life.snapshot || b.life.references != 0 || b.life.terminal || !b.loaded) {
		return unsupportedCurrent("snapshot %s compact Float retains foreign Basis", family)
	}
	return nil
}

func (p *InlinePlayback) requireTextureSnapshotDescriptor(descriptor *NIFTextureDescriptorRaw) error {
	if p == nil || p.Pose == nil || descriptor == nil {
		return unsupportedCurrent("snapshot Texture descriptor lacks its copied Pose")
	}
	for _, property := range p.Pose.textures {
		if property == nil {
			continue
		}
		for index := range property.Textures {
			if &property.Textures[index] == descriptor {
				if property.current != nil || descriptor.currentMap != nil {
					return unsupportedCurrent("snapshot Texture descriptor still carries a native owner")
				}
				return nil
			}
		}
		for index := range property.ShaderTextures {
			if &property.ShaderTextures[index].Texture == descriptor {
				if property.current != nil || descriptor.currentMap != nil {
					return unsupportedCurrent("snapshot Texture shader descriptor still carries a native owner")
				}
				return nil
			}
		}
	}
	return unsupportedCurrent("snapshot Texture cached descriptor is outside its copied Pose")
}

func (p *InlinePlayback) lookupTextureSnapshotDescriptor(target *NIFTexturingPropertyRaw, shader bool, slot uint16) (*NIFTextureDescriptorRaw, error) {
	if p == nil || p.Pose == nil {
		return nil, unsupportedCurrent("snapshot Texture lookup lacks its copied Pose")
	}
	found := false
	for _, property := range p.Pose.textures {
		if property == target {
			found = true
			break
		}
	}
	if target == nil || !found || target.current != nil {
		return nil, unsupportedCurrent("snapshot Texture lookup reached a Target outside its copied Pose")
	}
	descriptor, err := currentTextureDescriptor(target, shader, slot)
	if err != nil || descriptor == nil {
		return descriptor, err
	}

	return descriptor, p.requireTextureSnapshotDescriptor(descriptor)
}

func (a *currentControllerBank) sampleSnapshotManagedTexture(producer *currentManagedController, caller float32) error {
	if a == nil || a.actor == nil || a.origin == nil || a.origin.controls == nil || producer == nil ||
		producer.bank != a || producer.physical == nil {
		return unsupportedCurrent("managed snapshot Texture lost its existing bank/playback")
	}
	c := producer.physical
	if c.texture == nil || c.clock.Flags&0x20 == 0 || len(producer.targets) != 1 ||
		producer.targets[0].blend != c.singleBlend || c.singleBlend == nil {
		return unsupportedCurrent("managed snapshot Texture lost its borrowed Float Blend")
	}
	sample := func(track *trackBinding, at float32) (float32, bool, error) {
		if track == nil || track.scalar == nil || track.physicalInput.scalar == nil {
			return 0, false, unsupportedCurrent("snapshot Texture Blend input lacks its copied Float track")
		}
		input := track.physicalInput.scalar
		if err := requireSnapshotManagedTextureFloat(input); err != nil {
			return 0, false, err
		}
		if track.sourceInput.scalar != input || a.actor.floats[track.sourceInput] != input.floating {
			return 0, false, unsupportedCurrent("snapshot Texture Blend input lost its existing Actor Float alias")
		}
		return a.actor.sampleInputFloat(track, at)
	}
	return a.origin.controls.updateSnapshotTexture(c, caller, nil, sample)
}
