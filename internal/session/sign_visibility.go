// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/presentation"
	"errors"
)

type signVisibilityCalls struct {
	mask         func() (presentation.RenderMask, error)
	capture      func() (bool, error)
	activePlayer func() (int32, error)
	team         func(int32) (int32, error)
}

func signVisible(owner int32, c signVisibilityCalls) (bool, error) {
	if c.mask == nil {
		return false, errors.New("Sign visibility reached absent shared render mask")
	}
	mask, err := c.mask()
	if err != nil || !mask.Shows(0x800008) {
		return false, err
	}
	if c.capture == nil {
		return false, errors.New("Sign visibility reached absent Globe capture owner")
	}
	capture, err := c.capture()
	if err != nil || capture {
		return false, err
	}
	if c.activePlayer == nil {
		return false, errors.New("Sign visibility reached absent active-player getter")
	}
	active, err := c.activePlayer()
	if err != nil {
		return false, err
	}
	if owner == -1 {
		return true, nil
	}
	if c.team == nil {
		return false, errors.New("Sign visibility reached absent team getter")
	}
	ownerTeam, err := c.team(owner)
	if err != nil {
		return false, err
	}
	activeTeam, err := c.team(active)
	return ownerTeam == activeTeam, err
}
