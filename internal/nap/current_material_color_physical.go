// SPDX-License-Identifier: MIT
package nap

func (i *CurrentImport) samplePhysicalMaterialColor(id int32, at float32) (bool, error) {
	if i == nil || !i.physicalSource {
		return false, nil
	}
	records := i.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Type != "NiMaterialColorController" {
		return false, nil
	}
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return true, err
	}
	c := ref.controller
	if i.managed != nil {
		if producer := i.managed.controllers[int(id)]; producer != nil {
			if producer.physical != c {
				return true, unsupportedCurrent("physical MaterialColor disagrees with its canonical producer")
			}
			return true, i.managed.samplePhysicalManagedMaterialColor(producer, at)
		}
	}
	return true, c.updatePhysicalMaterialColor(at, i.tree.clock, nil)
}

func (b *currentControllerBank) samplePhysicalManagedMaterialColor(producer *currentManagedController, caller float32) error {
	if b == nil || b.origin == nil || b.origin.tree == nil || producer == nil || producer.physical == nil {
		return unsupportedCurrent("physical MaterialColor lacks its existing controller bank")
	}
	c := producer.physical
	return c.updatePhysicalMaterialColor(caller, b.origin.tree.clock, b.materialColorPoint3Sample(producer))
}

func (b *currentControllerBank) materialColorPoint3Sample(producer *currentManagedController) currentBlendPoint3Sample {
	c := producer.physical
	return func(input *trackBinding, at float32) ([3]float32, bool, error) {

		if producer.bank != b || len(producer.targets) != 1 ||
			producer.targets[0].blend != c.singleBlend {
			return [3]float32{}, false, unsupportedCurrent("physical MaterialColor lost its canonical Point3 producer")
		}
		return b.sampleSequencePoint3(input, at)
	}
}

func (c *currentTimeController) updatePhysicalMaterialColor(caller float32, cache *InlineTimeCache, sample currentBlendPoint3Sample) error {
	if c == nil || c.life.terminal || c.life.snapshot || c.life.kind != "NiMaterialColorController" ||
		!c.loaded || !c.linked || c.state == nil {
		return unsupportedCurrent("physical MaterialColor Update requires its live loaded/linked controller")
	}
	return c.updateMaterialColorState(caller, cache, sample, c.storePhysicalMaterialColor)
}

func (c *currentTimeController) updateMaterialColorState(caller float32, cache *InlineTimeCache, sample currentBlendPoint3Sample, store func(uint16, [3]float32) error) error {
	poseHook := false
	if c.clock.Flags&0x20 != 0 {
		c.state.scaled = currentBlendUnset
	} else {
		_, changed, err := c.state.checkTime(c.clock, caller, cache)
		if err != nil {
			return err
		}
		poseHook = !changed
	}
	point, valid, err := c.samplePhysicalSinglePoint3(poseHook, sample)
	if err != nil || !valid {
		return err
	}
	selector := c.colorTarget & 7
	if selector > 3 {
		return nil
	}
	return store(selector, point)
}

func (c *currentTimeController) storePhysicalMaterialColor(selector uint16, point [3]float32) error {

	target := c.propertyTarget
	if target == nil || target.terminal || target.kind != "NiMaterialProperty" ||
		target.material == nil || target.material.current != target {
		return unsupportedCurrent("physical MaterialColor reached its NULL, foreign or retired Property target")
	}
	for _, value := range point {
		if !finite32(value) {
			return unsupportedCurrent("physical MaterialColor unordered Point3 clamp is not qualified")
		}
	}
	storeCurrentMaterialColor(target.material, selector, point, func() { target.materialRevision++ })
	return nil
}

func (b *currentBlend) requirePhysicalPoint3Input(track *trackBinding) error {
	if track == nil {
		return unsupportedCurrent("physical Point3 Blend reached a NULL input view")
	}
	p := track.physicalInput.point3
	if p == nil || track.physicalInput != (currentSequenceReference{point3: p}) ||
		track.sourceInput.point3 != p || p.life.terminal || p.life.snapshot ||
		!p.loaded || p.pointKnown != 0x0fff || !isCurrentPhysicalPoint3Kind(p.life.kind) {
		return unsupportedCurrent("physical Point3 Blend input lost its live typed owner")
	}
	found := false
	for _, slot := range b.slots {
		if slot.track == track {
			if slot.physicalInput.value != track.physicalInput {
				return unsupportedCurrent("physical Point3 Blend lost its owning slot/input alias")
			}
			found = true
		}
	}
	if !found || b.count == 1 && (b.cachedPoint3 != p || b.cached != nil || b.cachedScalar != nil) {
		return unsupportedCurrent("physical Point3 Blend lost its borrowed input cache")
	}
	return nil
}
