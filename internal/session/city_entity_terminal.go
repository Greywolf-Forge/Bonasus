//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (h *services) retireCityEntity(b *entityBinding) (err error) {
	if h == nil || b == nil {
		return errors.New("City terminal lacks its actual host and entity binding")
	}
	c := b.cityCurrent
	if c == nil || c.binding != b || !c.constructed {
		return errors.New("City terminal lacks a completed physical constructor")
	}
	if c.retired {
		return nil
	}
	defer func() {
		if err != nil {
			c.fail(err)
		}
	}()

	if c.removeFailure != nil {
		return c.removeFailure
	}

	if c.terminalPhase == 0 {

		if c.pendingLayout != nil || c.pendingBillboard != nil ||
			!c.model.argument.Borrow().IsNull() || !c.model.constructorLocal.Borrow().IsNull() ||
			(c.setupEntered && !c.setupComplete) || (c.setupTail != nil && !c.setupComplete) {
			return &nap.UnsupportedCurrent{Operation: "City terminal retains a stopped Setup call or unpublished constructor locals"}
		}
		if err := c.effects.CheckCurrentCallComplete(); err != nil {
			return err
		}
	}
	c.terminalEntered = true

	if c.animationAudioDebt != nil {
		if err := c.animationAudioDebt(); err != nil {
			return err
		}
		c.animationAudioDebt = nil
	}

	if c.terminalPhase == 0 {
		if layout := c.layout; layout != nil {
			if err := layout.retireMembers(); err != nil {
				return err
			}
			c.layout = nil
		}
		c.terminalPhase = 1
	}
	if c.terminalPhase == 1 {
		if c.billboard != nil {
			if err := h.retireCityBillboard(c.billboard); err != nil {
				return err
			}
			c.billboard = nil
		}
		c.terminalPhase = 2
	}
	if c.terminalPhase == 2 {
		manager, err := h.cityDetailOwnerNow()
		if err != nil {
			return err
		}
		if err := manager.removeReloadPair(detailCityReload, c.identity); err != nil {
			return err
		}
		c.terminalPhase = 3
	}
	if c.terminalPhase == 3 {
		manager, err := h.cityDetailOwnerNow()
		if err != nil {
			return err
		}
		if err := manager.removeChangePair(detailCityChange, c.identity); err != nil {
			return err
		}
		c.terminalPhase = 4
	}
	if c.terminalPhase == 4 {
		if err := c.effects.DestroyCurrentCache(); err != nil {
			return err
		}
		c.terminalPhase = 5
	}
	if c.terminalPhase == 5 {
		if err := c.group84.Clear(); err != nil {
			return err
		}
		c.terminalPhase = 6
	}
	if c.terminalPhase == 6 {
		if err := h.retireCityCommon(c); err != nil {
			return err
		}
		c.terminalPhase = 7
	}
	c.retired = true
	return nil
}
