// SPDX-License-Identifier: MIT
package gfc

import "errors"

type UnitPortraitConstruction struct {
	NIF, KFM         string
	Show, CameraMode int32
	Scale            float32
	Action           uint16
}

type UnitPortraitShadow struct {
	Present bool
	NIF     string
	Scale   float32
}

type UnitPortraitInvocation struct {
	prefix                                     func(bool, float32) (UnitPortraitConstruction, error)
	shadow                                     func() (UnitPortraitShadow, error)
	prefixCalled, prefixComplete, shadowCalled bool
	missingCaption                             string
	construction                               UnitPortraitConstruction
	shadowResult                               UnitPortraitShadow
	prefixFailure, shadowFailure               error
}

func NewUnitPortraitInvocation(prefix func(bool, float32) (UnitPortraitConstruction, error), shadow func() (UnitPortraitShadow, error)) *UnitPortraitInvocation {
	return &UnitPortraitInvocation{prefix: prefix, shadow: shadow}
}

func (c *UnitPortraitInvocation) Prepare(background bool, scale float32) (UnitPortraitConstruction, error) {
	if c == nil || c.prefix == nil || c.shadow == nil {
		return UnitPortraitConstruction{}, errors.New("ordinary UnitPortrait has no actual source invocation")
	}
	if c.prefixCalled {
		if c.prefixFailure != nil {
			return c.construction, c.prefixFailure
		}
		return c.construction, errors.New("UnitPortrait source prefix was already reached")
	}
	c.prefixCalled = true
	c.construction, c.prefixFailure = c.prefix(background, scale)
	c.prefixComplete = c.prefixFailure == nil
	return c.construction, c.prefixFailure
}

func (c *UnitPortraitInvocation) Construction() (UnitPortraitConstruction, error) {
	if c == nil || !c.prefixComplete {
		if c != nil && c.prefixFailure != nil {
			return c.construction, c.prefixFailure
		}
		return UnitPortraitConstruction{}, errors.New("UnitPortrait factory preceded its source prefix")
	}
	return c.construction, nil
}

func (c *UnitPortraitInvocation) RecordMissingArt(caption string) error {
	if c == nil || !c.prefixComplete || c.construction.NIF == "" || c.shadowCalled || c.missingCaption != "" || caption == "" {
		return errors.New("missing UnitPortrait art outside its construction")
	}
	c.missingCaption = caption
	return nil
}

func (c *UnitPortraitInvocation) MissingCaption() string { return c.missingCaption }

func (w ScreenWidget) MissingUnitArt() string {
	if w.HasUnitPortraitInvocation() && w.Portrait.Invocation.missingCaption != "" {
		return w.Portrait.Invocation.construction.NIF
	}
	return ""
}

func (c *UnitPortraitInvocation) Shadow() (UnitPortraitShadow, error) {
	if _, err := c.Construction(); err != nil {
		return UnitPortraitShadow{}, err
	}
	if c.missingCaption != "" {
		return UnitPortraitShadow{}, errors.New("missing UnitPortrait has no shadow receiver")
	}
	if c.shadowCalled {
		if c.shadowFailure != nil {
			return c.shadowResult, c.shadowFailure
		}
		return c.shadowResult, errors.New("UnitPortrait shadow tail was already reached")
	}
	c.shadowCalled = true
	c.shadowResult, c.shadowFailure = c.shadow()
	return c.shadowResult, c.shadowFailure
}

func (w ScreenWidget) HasUnitPortraitInvocation() bool {
	return w.Kind == "UnitPortrait" && w.Portrait != nil && w.Portrait.Invocation != nil
}
