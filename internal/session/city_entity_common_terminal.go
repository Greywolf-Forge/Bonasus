//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import "errors"

func (h *services) retireCityCommon(c *cityEntityRuntime) error {
	if h == nil || c == nil || c.binding == nil || c.binding.cityCurrent != c ||
		!c.constructed || !c.terminalEntered || c.terminalPhase != 6 || c.retired {
		return errors.New("City common terminal lacks its reached physical owner")
	}
	if c.removeFailure != nil {
		return c.removeFailure
	}
	return h.retireEntityCommon(entityCommonTerminalCall{
		cursor: &c.commonTerminalStep,
		model:  &c.model, alpha: &c.commonAlpha,
		wrapper: &c.commonWrapper, metadata: &c.binding.metadata,
		unregister: func() error { return h.removeCityCommon(c) },
		identity:   interfaceEntityIdentity{entity: c.binding},
	})
}
