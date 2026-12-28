// SPDX-License-Identifier: MIT
package nap

func currentSourceControllerRead(c *currentTimeController) error {
	if c == nil || c.life.snapshot || c.life.terminal || c.life.retired ||
		!isCurrentPhysicalControllerKind(c.life.kind) {
		return unsupportedCurrent("SOURCE controller field requires a live physical receiver")
	}
	return nil
}

func currentSourceControllerStreamable(c *currentTimeController) (bool, error) {
	if err := currentSourceControllerRead(c); err != nil {
		return false, err
	}
	if c.life.kind == "NiTransformController" || c.life.kind == "NiVisController" || c.life.kind == "NiAlphaController" || c.life.kind == "NiLightDimmerController" || c.life.kind == "NiMaterialColorController" || c.life.kind == "NiFloatExtraDataController" || c.life.kind == "NiTextureTransformController" || c.life.kind == "NiPSysModifierActiveCtlr" || isCurrentPhysicalEmitterFloatController(c.life.kind) || c.life.kind == "NiPSysUpdateCtlr" || c.life.kind == "NiPSysResetOnLoopCtlr" || c.life.kind == "NiPSysEmitterCtlr" || c.life.kind == "NiLookAtController" || c.life.kind == "NiUVController" || c.life.kind == "NiMultiTargetTransformController" {
		return true, nil
	}
	return false, unsupportedCurrent("SOURCE %s controller IsStreamable v5C is not qualified", c.life.kind)
}

func currentSourceFirstStreamableController(candidate *currentTimeController) (*currentTimeController, error) {
	for candidate != nil {
		keep, err := currentSourceControllerStreamable(candidate)
		if err != nil {
			return nil, err
		}
		if keep {
			return candidate, nil
		}
		if err := currentSourceControllerRead(candidate); err != nil {
			return nil, err
		}
		candidate = candidate.next
	}
	return nil, nil
}

func currentSourceControllerInput(c *currentTimeController) (currentSourceRootReference, error) {
	if err := currentSourceControllerRead(c); err != nil {
		return currentSourceRootReference{}, err
	}
	input := (CurrentControllerReference{controller: c}).Input()
	count := 0
	for _, present := range []bool{input.transform != nil, input.scalar != nil, input.point3 != nil, input.blend != nil} {
		if present {
			count++
		}
	}
	if count > 1 {
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE Single has multiple pointers in its one input field")
	}
	return currentSourceRootReference{interpolator: input.transform, scalar: input.scalar,
		point3: input.point3, blend: input.blend}, nil
}

func currentSourceEmitterActiveInput(c *currentTimeController) (currentSourceRootReference, error) {
	if err := currentSourceControllerRead(c); err != nil {
		return currentSourceRootReference{}, err
	}
	if c.visibility != nil && c.visibilityBlend != nil {
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE Emitter has multiple pointers in its one active field")
	}
	return currentSourceRootReference{scalar: c.visibility, blend: c.visibilityBlend}, nil
}

func currentSourceLegacyLookAtAim(c *currentTimeController) (currentSourceRootReference, error) {
	if err := currentSourceControllerRead(c); err != nil {
		return currentSourceRootReference{}, err
	}
	if c.legacyLookAt == nil || c.legacyLookAt.physical != c {
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE LookAt reached a missing physical suffix")
	}
	return currentSourceRootReference{av: c.legacyLookAt.aim}, nil
}

func currentSourceControllerTarget(c *currentTimeController) (currentSourceRootReference, error) {
	if err := currentSourceControllerRead(c); err != nil {
		return currentSourceRootReference{}, err
	}
	if c.target != nil && c.propertyTarget != nil || c.propertySnapshot != nil {
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE controller Target lacks its one physical pointer")
	}
	return currentSourceRootReference{av: c.target, property: c.propertyTarget}, nil
}

func (s *currentSourceStream) registerSaveTimeController(c *currentTimeController) error {
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	if next := c.next; next != nil {
		if _, err := s.registerSaveObject(currentSourceRootReference{controller: next}); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) registerSaveSingleController(c *currentTimeController) error {
	if err := s.registerSaveTimeController(c); err != nil {
		return err
	}
	input, err := currentSourceControllerInput(c)
	if err != nil {
		return err
	}
	if !input.isNull() {
		if _, err := s.registerSaveObject(input); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) saveTimeController(c *currentTimeController) error {
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	next, err := currentSourceFirstStreamableController(c.next)
	if err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{controller: next}); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	if err := s.saveU16(c.clock.Flags); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	if err := s.saveFloat(c.clock.Frequency); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	if err := s.saveFloat(c.clock.Phase); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	if err := s.saveFloat(c.clock.Start); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	if err := s.saveFloat(c.clock.Stop); err != nil {
		return err
	}
	target, err := currentSourceControllerTarget(c)
	if err != nil {
		return err
	}
	return s.saveLink(target)
}

func (s *currentSourceStream) saveSingleController(c *currentTimeController) error {
	if err := s.saveTimeController(c); err != nil {
		return err
	}
	input, err := currentSourceControllerInput(c)
	if err != nil {
		return err
	}
	return s.saveLink(input)
}

func (s *currentSourceStream) saveMaterialColorController(c *currentTimeController) error {
	if err := s.saveSingleController(c); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	return s.saveU16(c.colorTarget)
}

func (s *currentSourceStream) saveFloatExtraController(c *currentTimeController) error {
	if err := s.saveSingleController(c); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	if c.floatExtra == nil {
		return unsupportedCurrent("SOURCE FloatExtra Save reached a missing physical name suffix")
	}
	return s.saveInternedName(c.floatExtra.nameOwner, c.floatExtra.namePresent)
}

func (s *currentSourceStream) saveTextureController(c *currentTimeController) error {
	if err := s.saveSingleController(c); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	if c.texture == nil {
		return unsupportedCurrent("SOURCE Texture Save reached a missing physical suffix")
	}
	shader := byte(0)
	if c.texture.shader {
		shader = 1
	}
	if err := s.saveByte(shader); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	if err := s.saveU32(uint32(c.texture.slot)); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	return s.saveU32(c.texture.operation)
}

func (s *currentSourceStream) saveNamedModifierController(c *currentTimeController) error {
	if err := s.saveSingleController(c); err != nil {
		return err
	}
	name, err := c.physicalNamedIdentifier()
	if err != nil {
		return err
	}
	return s.saveRawCString(name)
}

func (s *currentSourceStream) saveEmitterController(c *currentTimeController) error {
	if err := s.saveNamedModifierController(c); err != nil {
		return err
	}
	active, err := currentSourceEmitterActiveInput(c)
	if err != nil {
		return err
	}
	return s.saveLink(active)
}

func (s *currentSourceStream) saveLegacyLookAtController(c *currentTimeController) error {
	if err := s.saveTimeController(c); err != nil {
		return err
	}
	if err := currentSourceControllerRead(c); err != nil {
		return err
	}
	if c.legacyLookAt == nil || c.legacyLookAt.physical != c {
		return unsupportedCurrent("SOURCE LookAt Save reached a missing physical suffix")
	}
	if err := s.saveU16(c.legacyLookAt.flags); err != nil {
		return err
	}
	aim, err := currentSourceLegacyLookAtAim(c)
	if err != nil {
		return err
	}
	return s.saveLink(aim)
}

func currentSourceMultiTargetController(c *currentTimeController) (*currentMultiTarget, error) {
	if err := currentSourceControllerRead(c); err != nil {
		return nil, err
	}
	if c.life.kind != "NiMultiTargetTransformController" || c.multi == nil {
		return nil, unsupportedCurrent("SOURCE MultiTarget Save reached a missing physical suffix")
	}
	return c.multi, nil
}

func (s *currentSourceStream) saveMultiTargetController(c *currentTimeController) error {
	if err := s.saveTimeController(c); err != nil {
		return err
	}
	m, err := currentSourceMultiTargetController(c)
	if err != nil {
		return err
	}
	if err := s.saveU16(m.count); err != nil {
		return err
	}
	for index := 0; ; index++ {
		m, err = currentSourceMultiTargetController(c)
		if err != nil {
			return err
		}
		if index >= int(m.count) {
			return nil
		}
		if m.targetsFreed || index >= len(m.targets) {
			return unsupportedCurrent("SOURCE MultiTarget Save reached an unavailable target slot %d", index)
		}
		if err := s.saveLink(currentSourceRootReference{av: m.targets[index]}); err != nil {
			return err
		}
	}
}
