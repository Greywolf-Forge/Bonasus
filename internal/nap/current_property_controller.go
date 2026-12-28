// SPDX-License-Identifier: MIT
package nap

import "errors"

func setCurrentPropertyController(p *currentPropertyLifetime, value *currentTimeController) error {
	if p == nil || p.terminal || p.retired {
		return unsupportedCurrent("property controller assignment needs its live physical ObjectNET")
	}
	if p.controller != nil && !p.controllerLinked {
		return unsupportedCurrent("property controller assignment found a raw head without its actual owning store")
	}
	if err := setCurrentController(&p.controller, value); err != nil {
		return err
	}
	p.controllerLinked = true
	return nil
}

func (s *currentSourceStream) linkPropertyController(p *currentPropertyLifetime) error {
	if s == nil || p == nil {
		return errors.New("SOURCE property controller Link lacks its receiver")
	}
	var head *currentTimeController
	if p.controllerRef != -1 {
		if p.controllerRef < 0 || int(p.controllerRef) >= len(s.records) {
			return errors.New("SOURCE property controller is outside its physical table")
		}
		head = s.records[p.controllerRef].controller
		if head == nil {
			return unsupportedCurrent("SOURCE %s controller requires the actual typed factory", p.kind)
		}
	}
	return setCurrentPropertyController(p, head)
}

func releaseCurrentPropertyController(p *currentPropertyLifetime) error {
	if p.controller != nil && !p.controllerLinked {
		return unsupportedCurrent("CURRENT %s terminal found an unowned raw controller head", p.kind)
	}
	if p.baseLinked && p.controllerRef != -1 && !p.controllerLinked {
		return unsupportedCurrent("CURRENT %s terminal controller owner is not qualified", p.kind)
	}
	return p.controller.release()
}

func currentControllerChainHasAlpha(head *currentTimeController) (bool, error) {
	seen := make(map[*currentTimeController]bool)
	for c := head; c != nil; c = c.next {
		if seen[c] {
			return false, errors.New("CURRENT Material controller chain is cyclic")
		}
		seen[c] = true
		if c.life.terminal {
			return false, unsupportedCurrent("CURRENT Material predicate reached a terminal controller")
		}
		if alpha, err := currentControllerIsKindOf(c.life.kind, "NiAlphaController"); alpha || err != nil {
			return alpha, err
		}
	}
	return false, nil
}
