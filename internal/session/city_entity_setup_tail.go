//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import "errors"

type citySetupTailCall struct {
	next, old     uint32
	modelPrepared bool
}

func (c *cityEntityRuntime) prepareSetupRegistration(mode func() (uint32, error), change detailChangeCallback) error {
	if c == nil || c.binding == nil || c.binding.cityCurrent != c || !c.constructed || !c.setupEntered {
		return errors.New("City Setup tail lacks its reached physical parent")
	}
	if c.failure != nil {
		return c.failure
	}
	if c.setupTail != nil {
		return errors.New("City Setup tail already entered")
	}
	call := new(citySetupTailCall)
	c.setupTail = call
	if mode == nil {
		return c.fail(errors.New("City Setup tail reached unavailable Detail getter"))
	}
	var err error
	call.next, err = mode()
	if err != nil {
		return c.fail(err)
	}
	call.old, err = mode()
	if err != nil {
		return c.fail(err)
	}
	if change == nil {
		return c.fail(errors.New("City Setup tail reached unavailable mode callback"))
	}
	if err = change(call.old, call.next); err != nil {
		return c.fail(err)
	}

	root, err := c.model.borrowRoot()
	if err != nil {
		return c.fail(err)
	}
	if err = c.model.tree.UpdateNodeModelBound(root); err != nil {
		return c.fail(err)
	}
	root, err = c.model.borrowRoot()
	if err != nil {
		return c.fail(err)
	}
	if err = c.model.tree.UpdateEntityPickRootBound(root); err != nil {
		return c.fail(err)
	}
	root, err = c.model.borrowRoot()
	if err != nil {
		return c.fail(err)
	}
	ref, err := c.model.tree.AVReference(root)
	if err != nil {
		return c.fail(err)
	}
	if err = ref.Update(0, true); err != nil {
		return c.fail(err)
	}
	root, err = c.model.borrowRoot()
	if err != nil {
		return c.fail(err)
	}
	if err = c.model.tree.PrepareUnitProperties(root); err != nil {
		return c.fail(err)
	}
	call.modelPrepared = true

	return nil
}
