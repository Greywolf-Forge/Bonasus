// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) SetFirstEmitterControllerActive(active bool) (bool, error) {
	life, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return false, err
	}
	if life.terminal || life.retired {
		return false, unsupportedCurrent("emitter flag write reached a terminal AV")
	}
	if r.node.controller != nil && !life.controllerLinked {
		return false, unsupportedCurrent("emitter flag write lacks the actual owning controller head")
	}
	seen := make(map[*currentTimeController]bool)
	for c := r.node.controller; c != nil; c = c.next {
		if c.life.snapshot || c.life.terminal || c.life.retired {
			return false, unsupportedCurrent("emitter flag lookup reached an unavailable physical controller")
		}
		if seen[c] {
			return false, unsupportedCurrent("emitter flag lookup reached a cyclic controller chain")
		}
		seen[c] = true
		matches, err := currentControllerIsKindOf(c.life.kind, "NiPSysEmitterCtlr")
		if err != nil {
			return false, err
		}
		if matches {
			if active {
				c.clock.Flags |= 0x08
			} else {
				c.clock.Flags &^= 0x08
			}
			return true, nil
		}
	}
	return false, nil
}
