// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) ResetParticleSystemControllers() error {
	if err := r.live(); err != nil {
		return err
	}
	life, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return err
	}
	if life.terminal || life.retired {
		return unsupportedCurrent("reset particle controllers: system is retired")
	}
	switch r.node.record.Type {
	case "NiParticleSystem", "NiMeshParticleSystem":
	default:
		return unsupportedCurrent("reset particle controllers: expected a modern particle system")
	}
	if r.node.controller != nil && !life.controllerLinked {
		return unsupportedCurrent("reset particle controllers: missing controller list")
	}
	return resetParticleSystemControllerHead(r.node.controller, func(c *currentTimeController) error {
		if c.life.snapshot || c.life.terminal || c.life.retired {
			return unsupportedCurrent("reset particle controllers: controller is missing or retired")
		}
		return nil
	})
}

func resetParticleSystemControllerHead(head *currentTimeController, require func(*currentTimeController) error) error {
	seen := make(map[*currentTimeController]bool)
	for c := head; c != nil; c = c.next {
		if seen[c] {
			return unsupportedCurrent("reset particle controllers: cycle in controller list")
		}
		seen[c] = true
		if err := require(c); err != nil {
			return err
		}

		matches, err := currentControllerIsKindOf(c.life.kind, "NiPSysModifierCtlr")
		if err != nil {
			return err
		}
		if matches {
			switch c.life.kind {
			case "NiPSysModifierActiveCtlr", "NiPSysEmitterCtlr":

			case "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr",
				"NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr":

			default:
				return unsupportedCurrent("reset particle controllers: unsupported reset callback on %s", c.life.kind)
			}
		}
	}
	return nil
}
