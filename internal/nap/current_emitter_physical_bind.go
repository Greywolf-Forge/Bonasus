// SPDX-License-Identifier: MIT
package nap

import "errors"

func currentPhysicalEmitterChannel(name string, present bool) (int, error) {
	if !present {
		return -1, unsupportedCurrent("physical Emitter channel lookup reached NULL identifier")
	}
	if currentMorphCNameEqual(name, "BirthRate") {
		return 0, nil
	}
	if currentMorphCNameEqual(name, "EmitterActive") {
		return 1, nil
	}
	return -1, nil
}

func currentPhysicalEmitterBlendType(index int) string {
	switch index {
	case 0:
		return "NiBlendFloatInterpolator"
	case 1:
		return "NiBlendBoolInterpolator"
	default:
		return ""
	}
}

func setCurrentEmitterActiveInput(c *currentTimeController, next CurrentInterpolatorReference) error {
	if c == nil || c.life.kind != "NiPSysEmitterCtlr" || c.life.terminal || c.life.snapshot {
		return unsupportedCurrent("physical Emitter +40 store lacks its live controller")
	}
	if c.visibility != nil && c.visibilityBlend != nil || next.transform != nil || next.point3 != nil || next.scalar != nil && next.blend != nil {
		return errors.New("physical Emitter has multiple or unqualified objects in its one +40 slot")
	}
	old := CurrentInterpolatorReference{scalar: c.visibility, blend: c.visibilityBlend}
	if old == next {
		return nil
	}
	if b := next.blend; b != nil && (b.life == nil || b.life.terminal || b.life.snapshot) {
		return unsupportedCurrent("physical Emitter +40 lacks its live typed Blend")
	}
	if p := next.scalar; p != nil && (p.life.terminal || p.life.snapshot) {
		return unsupportedCurrent("physical Emitter +40 lacks its live scalar")
	}
	if err := old.Release(); err != nil {
		return err
	}
	c.visibility, c.visibilityBlend = next.scalar, next.blend
	return next.Retain()
}
