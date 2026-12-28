// SPDX-License-Identifier: MIT
package nap

func currentLightColorDescriptor(selector uint16) string {
	if selector&1 != 0 {
		return "Ambient"
	}
	return "Diffuse"
}

func (i *CurrentImport) bindPhysicalLightColor(owner, id int32) (*currentLightController, error) {
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return nil, err
	}
	c := ref.controller
	if c == nil || c.life.kind != "NiLightColorController" || c.life.terminal || c.life.snapshot ||
		!c.loaded || !c.linked || c.state == nil {
		return nil, unsupportedCurrent("physical LightColor lacks its completed owning controller")
	}
	view := &currentLightController{source: owner, channel: inlineChannel{
		controller: id, node: int(owner), property: -1, color: true,
		colorTarget: c.colorTarget, clock: c.clock, physicalController: c,
	}, state: *c.state}
	c.state = &view.state
	if c.point3 != nil {
		if err := c.point3.bindPoint3Playback(i.controls); err != nil {
			return nil, err
		}
		view.channel.pointInput = c.point3.sampled.source
	}
	return view, nil
}

func (i *CurrentImport) samplePhysicalLightColor(id int32, caller float32) (bool, error) {
	if i == nil || !i.physicalSource {
		return false, nil
	}
	records := i.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Type != "NiLightColorController" {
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
				return true, unsupportedCurrent("physical LightColor disagrees with its canonical producer")
			}
			return true, i.managed.samplePhysicalManagedLightColor(producer, caller)
		}
	}
	return true, i.updatePhysicalLightColor(c, caller, nil)
}

func (b *currentControllerBank) samplePhysicalManagedLightColor(producer *currentManagedController, caller float32) error {
	if b == nil || b.origin == nil || b.origin.tree == nil || producer == nil || producer.physical == nil {
		return unsupportedCurrent("physical LightColor lacks its existing controller bank")
	}
	c := producer.physical
	return b.origin.updatePhysicalLightColor(c, caller,
		func(input *trackBinding, at float32) ([3]float32, bool, error) {
			if producer.bank != b || len(producer.targets) != 1 ||
				producer.targets[0].blend != c.singleBlend ||
				input == nil || input.sourceInput.point3 == nil ||
				c.life.snapshot && (b.actor == nil || b.actor.points[input.sourceInput] != input.sourceInput.point3.sampled) {
				return [3]float32{}, false, unsupportedCurrent("physical LightColor lost its canonical Point3 producer")
			}
			return b.sampleSequencePoint3(input, at)
		})
}

func (i *CurrentImport) updatePhysicalLightColor(c *currentTimeController, caller float32, sample currentBlendPoint3Sample) error {
	if i == nil || i.tree == nil || c == nil || c.life.terminal ||
		c.life.kind != "NiLightColorController" || !c.loaded || !c.linked || c.state == nil {
		return unsupportedCurrent("physical LightColor Update requires its completed controller")
	}
	if c.life.snapshot {
		if err := i.requireSnapshotLightController(c, "LightColor"); err != nil {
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
	point, valid, err := c.samplePhysicalSinglePoint3(poseHook, sample)
	if err != nil || !valid {
		return err
	}

	for _, value := range point {
		if !finite32(value) {
			return unsupportedCurrent("physical LightColor unordered Point3 clamp is not qualified")
		}
	}
	value, err := i.physicalLightTarget(c, "LightColor")
	if err != nil || value == nil {
		return err
	}
	return writeCurrentLightColor(value, c.colorTarget, point)
}

func (i *CurrentImport) requireSnapshotLightController(c *currentTimeController, family string) error {
	if c.life.references != 0 || i.sourceRoot != nil || i.controls == nil {
		return unsupportedCurrent("snapshot %s lacks its detached controller namespace", family)
	}
	ref, err := i.ControllerReference(c.record)
	if err != nil || ref.controller != c {
		return unsupportedCurrent("snapshot %s lost its copied owning chain", family)
	}
	if view := i.lightControls[int32(c.record)]; view != nil {
		if view.channel.physicalController != c || c.state != &view.state {
			return unsupportedCurrent("snapshot %s lost its copied clock alias", family)
		}
		if p := c.point3; p != nil && (p.sampled == nil || view.channel.pointInput != p.sampled.source ||
			i.controls.points[int32(p.record)] != p.sampled) {
			return unsupportedCurrent("snapshot %s lost its copied playback Point3 alias", family)
		}
		if p := c.scalar; p != nil && (p.floating == nil || view.channel.floatInput != p.floating.source || i.controls.floats[int32(p.record)] != p.floating) {
			return unsupportedCurrent("snapshot %s lost its copied playback Float alias", family)
		}
	}
	return nil
}

func (i *CurrentImport) snapshotPhysicalLightControllers(source *CurrentImport, memo *currentAnimationSnapshot) {
	for id, old := range source.lightControls {
		if old.channel.physicalController == nil ||
			(old.channel.physicalController.life.kind != "NiLightColorController" && old.channel.physicalController.life.kind != "NiLightDimmerController") {
			continue
		}
		view := i.lightControls[id]
		c := memo.controller(old.channel.physicalController)
		view.channel.physicalController, view.channel.clock = c, c.clock
		view.channel.colorTarget = c.colorTarget
		view.state = *c.state
		c.state = &view.state
		if p := c.point3; p != nil {
			view.channel.pointInput = p.sampled.source
			if i.controls.points == nil {
				i.controls.points = make(map[int32]*currentPoint3State)
			}
			i.controls.points[int32(p.record)] = p.sampled
		}
		if p := c.scalar; p != nil && p.floating != nil {
			view.channel.floatInput = p.floating.source
			if i.controls.floats == nil {
				i.controls.floats = make(map[int32]*currentFloatState)
			}
			i.controls.floats[int32(p.record)] = p.floating
		}
	}
}
