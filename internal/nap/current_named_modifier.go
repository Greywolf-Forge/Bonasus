// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentParticleModifierRef struct {
	owner  CurrentParticleModifierLookup
	record int32
}

type currentParticleModifierTarget struct {
	owner      CurrentParticleModifierLookup
	occurrence int
	present    bool
}

type currentParticleModifierTargetGetter func() (currentParticleModifierTarget, error)

type currentNamedModifier struct {
	name        string
	namePresent bool
	rawName     *currentRawCString
	physical    bool
	cached      *currentParticleModifierRef

	cachedController *currentTimeController
	ownerIssue       error
}

func (c *currentNamedModifier) setTarget(generic func() error, actual currentParticleModifierTargetGetter) error {
	if c == nil {
		return errors.New("CURRENT named Modifier controller is absent")
	}
	c.cached, c.cachedController = nil, nil
	c.ownerIssue = nil
	if generic == nil {
		return errors.New("CURRENT named Modifier SetTarget lacks its generic attachment callback")
	}
	if err := generic(); err != nil {
		return err
	}
	return c.postLink(actual)
}

func (c *currentNamedModifier) postLink(actual currentParticleModifierTargetGetter) error {
	if c == nil || actual == nil {
		return errors.New("CURRENT named Modifier PostLink lacks its actual Target getter")
	}
	target, err := actual()
	if err != nil {
		return err
	}
	if !target.present {
		return nil
	}
	if target.owner == nil {
		return unsupportedCurrent("CURRENT named Modifier Target lacks its physical System lookup owner")
	}
	var record int32
	var found bool
	if c.physical {
		owner, ok := target.owner.(CurrentParticleModifierNameLookup)
		if !ok {
			return unsupportedCurrent("physical named Modifier lookup lacks its borrowed CString receiver")
		}
		input := c.rawName
		record, found, err = owner.LookupCurrentParticleModifierName(target.occurrence, func() (string, error) {
			return currentCStringText(input)
		})
	} else {
		if !c.namePresent {
			return unsupportedCurrent("named modifier has a null name")
		}
		record, found, err = target.owner.LookupCurrentParticleModifier(target.occurrence, c.name)
	}
	if err != nil {
		return err
	}
	c.ownerIssue = nil
	if !found {
		c.cached, c.cachedController = nil, nil
		return nil
	}
	c.cached = &currentParticleModifierRef{owner: target.owner, record: record}
	c.cachedController = nil
	return nil
}

func (c *currentNamedModifier) snapshot(remap func(CurrentParticleModifierLookup) (CurrentParticleModifierLookup, error)) (*currentNamedModifier, error) {
	if c == nil {
		return nil, nil
	}
	out := *c
	out.rawName = nil
	if c.cached == nil {
		return &out, nil
	}
	if remap == nil {
		return nil, errors.New("CURRENT named Modifier snapshot lacks its runtime owner remap")
	}
	owner, err := remap(c.cached.owner)
	if err != nil {
		return nil, err
	}
	if owner == nil {
		return nil, errors.New("CURRENT named Modifier snapshot cannot rebase its retained owner")
	}
	out.cached = &currentParticleModifierRef{owner: owner, record: c.cached.record}
	out.ownerIssue = nil
	return &out, nil
}
