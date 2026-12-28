// SPDX-License-Identifier: MIT
package nap

func (i *CurrentImport) bindPhysicalLightDimmer(owner, id int32) (*currentLightController, error) {
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return nil, err
	}
	c := ref.controller
	if c == nil || c.life.kind != "NiLightDimmerController" || c.life.terminal || c.life.snapshot || !c.loaded || !c.linked || c.state == nil {
		return nil, unsupportedCurrent("physical LightDimmer lacks its completed owning controller")
	}
	view := &currentLightController{source: owner, channel: inlineChannel{controller: id, node: int(owner), property: -1, clock: c.clock, physicalController: c}, state: *c.state}
	c.state = &view.state
	if c.scalar != nil {
		if err := c.scalar.bindPlayback(i.controls); err != nil {
			return nil, err
		}
		if c.scalar.floating != nil {
			view.channel.floatInput = c.scalar.floating.source
		}
	}
	return view, nil
}

func (i *CurrentImport) samplePhysicalLightDimmer(id int32, caller float32) (bool, error) {
	if i == nil || !i.physicalSource {
		return false, nil
	}
	records := i.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Type != "NiLightDimmerController" {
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
				return true, unsupportedCurrent("physical LightDimmer disagrees with its canonical producer")
			}
			return true, i.managed.samplePhysicalManagedLightDimmer(producer, caller)
		}
	}
	return true, i.updatePhysicalLightDimmer(c, caller, nil)
}

func (b *currentControllerBank) samplePhysicalManagedLightDimmer(producer *currentManagedController, caller float32) error {
	if b == nil || b.origin == nil || b.origin.tree == nil || producer == nil || producer.physical == nil {
		return unsupportedCurrent("physical LightDimmer lacks its existing controller bank")
	}
	c := producer.physical
	return b.origin.updatePhysicalLightDimmer(c, caller, func(input *trackBinding, at float32) (float32, bool, error) {
		if producer.bank != b || len(producer.targets) != 1 || producer.targets[0].blend != c.singleBlend || input == nil || input.sourceInput.scalar == nil {
			return 0, false, unsupportedCurrent("physical LightDimmer lost its canonical Float producer")
		}
		if c.life.snapshot {
			if b.actor == nil {
				return 0, false, unsupportedCurrent("snapshot LightDimmer lacks its copied Actor Float bank")
			}
			if err := b.requireSnapshotSingleFloat(input); err != nil {
				return 0, false, err
			}
		}
		return b.sampleSequenceFloat(input, at)
	})
}

func (i *CurrentImport) updatePhysicalLightDimmer(c *currentTimeController, caller float32, sample currentBlendFloatSample) error {
	if i == nil || i.tree == nil || c == nil || c.life.terminal || c.life.kind != "NiLightDimmerController" || !c.loaded || !c.linked || c.state == nil {
		return unsupportedCurrent("physical LightDimmer Update requires its completed controller")
	}
	if c.life.snapshot {
		if err := i.requireSnapshotLightController(c, "LightDimmer"); err != nil {
			return err
		}
	}
	poseHook := false
	if c.clock.Flags&0x20 != 0 {
		c.state.scaled = currentBlendUnset
	} else {
		_, changed, err := c.state.checkTime(c.clock, caller, i.tree.clock)
		if err != nil {
			return err
		}
		poseHook = !changed
	}
	if c.input == nil && c.scalar == nil && c.point3 == nil && c.singleBlend == nil {
		return nil
	}
	if c.input != nil || c.point3 != nil || c.scalar != nil && c.singleBlend != nil {
		return unsupportedCurrent("physical LightDimmer requires its actual Float input receiver")
	}
	if p := c.scalar; p != nil && (p.life.terminal || p.life.snapshot != c.life.snapshot || p.life.kind != "NiFloatInterpolator") {
		return unsupportedCurrent("physical LightDimmer reached an unqualified Float input")
	}
	if b := c.singleBlend; b != nil {
		if b.life == nil || b.life.terminal || b.life.snapshot != c.life.snapshot || b.life.kind != "NiBlendFloatInterpolator" {
			return unsupportedCurrent("physical LightDimmer reached an unqualified Float Blend")
		}
		if c.life.snapshot {
			if err := requireSnapshotSingleBlend(c, b); err != nil {
				return err
			}
		}
	}
	if poseHook {
		return nil
	}
	var value float32
	var valid bool
	var err error
	if p := c.scalar; p != nil {
		if !p.loaded || p.floating == nil || p.floating.source == nil {
			return unsupportedCurrent("physical LightDimmer reached an incomplete Float input")
		}
		if c.life.snapshot {
			if err = requireSnapshotPhysicalFloat(p, "LightDimmer"); err != nil {
				return err
			}
		}
		if _, err = p.data.Borrow().Track(); err != nil {
			return err
		}
		value, valid, err = p.floating.sample(c.state.scaled)
	} else {
		blend := c.singleBlend
		value, valid, err = blend.sampleFloat(c.state.scaled, func(input *trackBinding, at float32) (float32, bool, error) {
			if err := blend.requireSingleFloatInput(input, c.life.snapshot); err != nil {
				return 0, false, err
			}
			if sample == nil {
				return 0, false, unsupportedCurrent("physical LightDimmer populated Blend lacks its canonical Float sampler")
			}
			return sample(input, at)
		})
	}
	if err != nil || !valid {
		return err
	}
	target, err := i.physicalLightTarget(c, "LightDimmer")
	if err != nil || target == nil {
		return err
	}
	return writeCurrentLightDimmer(target, value)
}
