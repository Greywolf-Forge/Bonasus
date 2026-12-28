//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type cityEntityRuntime struct {
	common58                                          float32
	common5C                                          int32
	binding                                           *entityBinding
	identity                                          uintptr
	commonAlpha                                       nap.CurrentEntityAlphaState
	commonWrapper                                     *presentation.CurrentAnimationWrapper
	animationAudioDebt                                func() error
	model                                             cityModelRoot
	layout, pendingLayout                             *cityLSystemRuntime
	billboard, pendingBillboard                       *cityBillboardRuntime
	group84                                           nap.CurrentAVSlot
	setupTail                                         *citySetupTailCall
	effects                                           *presentation.CityParticleGroup
	fowAttached                                       bool
	constructed, setupEntered, setupComplete, retired bool
	failure                                           error
	removeFailure                                     error
	terminalEntered                                   bool
	commonTerminalStep                                uint8
	terminalPhase                                     uint8
}

func (c *cityEntityRuntime) fail(err error) error {
	if c.failure == nil {
		c.failure = err
	}
	return c.failure
}

func (c *cityEntityRuntime) construct(detail func() (*detailManager, error),
	reload detailReloadCallback, change detailChangeCallback,
) error {
	if c == nil || c.binding == nil || c.binding.cityCurrent != c || c.identity == 0 {
		return errors.New("City constructor lacks its retained physical allocation")
	}
	if c.failure != nil {
		return c.failure
	}
	if c.constructed || c.effects != nil || c.binding.sdk != 0 {
		return errors.New("City constructor already entered or SDK pointer published early")
	}
	c.binding.unitFields = presentation.NewUnitEntityFields()
	c.common58, c.common5C = 1, -1
	c.effects = presentation.NewCityParticleGroup()
	c.binding.unitFields.Flags |= 4
	if detail == nil {
		return c.fail(errors.New("City constructor reached unavailable Detail owner"))
	}
	manager, err := detail()
	if err != nil {
		return c.fail(err)
	}
	if err := manager.appendReloadPair(detailCityReload, c.identity, reload); err != nil {
		return c.fail(err)
	}
	manager, err = detail()
	if err != nil {
		return c.fail(err)
	}
	if err := manager.appendChangePair(detailCityChange, c.identity, change); err != nil {
		return c.fail(err)
	}
	c.fowAttached = false
	c.constructed = true
	return nil
}

func (c *cityEntityRuntime) reload(setDirty func(uintptr) error) error {
	if c == nil || c.binding == nil || c.binding.cityCurrent != c || !c.constructed {
		return errors.New("City reload lost its constructed owner")
	}
	if c.failure != nil {
		return c.failure
	}
	city := c.binding.sdk
	if setDirty == nil {
		return c.fail(errors.New("City reload reached unavailable SDK dirty setter"))
	}
	if err := setDirty(city); err != nil {
		return c.fail(err)
	}
	c.binding.unitFields.Flags |= 2
	return nil
}

func (c *cityEntityRuntime) beginSetup(prelude func(uintptr) error, foundTime func() (int32, error)) (bool, error) {
	if c == nil || c.binding == nil || c.binding.cityCurrent != c || !c.constructed || c.binding.sdk == 0 {
		return false, errors.New("City Setup lacks its completed Create binding")
	}
	if c.failure != nil {
		return false, c.failure
	}
	if prelude == nil {
		return false, c.fail(errors.New("City Setup reached unavailable SDK prelude"))
	}
	if err := prelude(c.binding.sdk); err != nil {
		return false, c.fail(err)
	}
	fields := &c.binding.unitFields
	if fields.Flags&1 != 0 {
		return false, nil
	}
	fields.Flags |= 1
	c.setupEntered = true
	if foundTime == nil {
		return false, c.fail(errors.New("City Setup reached unavailable FOUND time"))
	}
	ticks, err := foundTime()
	if err != nil {
		return false, c.fail(err)
	}
	visible := true
	fields.DelayedVisible = &visible
	fields.Remaining = float32(pc24.Mul(float64(ticks), 0.25))
	return true, nil
}

func (c *cityEntityRuntime) removeCallbacks(detail func() (*detailManager, error)) error {
	if c == nil || c.binding == nil || c.binding.cityCurrent != c || detail == nil {
		return errors.New("City callback retirement lacks its physical owner")
	}
	manager, err := detail()
	if err != nil {
		return err
	}
	if err := manager.removeReloadPair(detailCityReload, c.identity); err != nil {
		return err
	}
	manager, err = detail()
	if err != nil {
		return err
	}
	return manager.removeChangePair(detailCityChange, c.identity)
}
