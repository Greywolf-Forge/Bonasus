// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

type ffontCompanionCloseCall struct {
	phase     uint8
	stopped   error
	executing bool
	detached  ffontAVTemporary
}

func (c *ffontCompanion) destroy() error {
	if c == nil || c.destroyed {
		return nil
	}
	if c.textureCall != nil {
		return errors.New("FFont companion has an unfinished texture call; no normal unwind is established")
	}
	if !c.constructed {
		return errors.New("FFont companion has no normally returned constructor")
	}
	if c.setupStarted && !c.setupReturned {
		if c.setupError != nil {
			return c.setupError
		}
		return errors.New("FFont companion setup has no established normal unwind")
	}
	if c.updateError != nil {
		return c.updateError
	}
	if c.close == nil {
		c.close = &ffontCompanionCloseCall{}
	}
	call := c.close
	if call.executing {
		return errors.New("FFont companion terminal is already executing")
	}
	if call.stopped != nil {
		return call.stopped
	}
	call.executing = true
	defer func() { call.executing = false }()
	stop := func(err error) error { call.stopped = err; return err }
	for {
		switch call.phase {
		case 0:

			output, err := c.base.av.DetachChild(c.geometry.Borrow())
			call.detached.value = output
			if err != nil {
				return stop(err)
			}
		case 1:
			if err := call.detached.release(); err != nil {
				return err
			}
		case 2:
			if err := c.geometry.Clear(); err != nil {
				return err
			}
		case 3:
			if err := c.texturing.Clear(); err != nil {
				return err
			}
		case 4:
			if err := c.material.Clear(); err != nil {
				return err
			}
		case 5:
			if err := c.alpha.Clear(); err != nil {
				return err
			}
		case 6:

			if !c.geometry.Borrow().IsNull() {
				return stop(errors.New("FFont companion automatic geometry release reached an unbound non-NULL member"))
			}
		case 7:
			if !c.alpha.Borrow().IsNull() {
				return stop(errors.New("FFont companion automatic alpha release reached an unbound non-NULL member"))
			}
		case 8:
			if !c.material.Borrow().IsNull() {
				return stop(errors.New("FFont companion automatic material release reached an unbound non-NULL member"))
			}
		case 9:

			if err := c.texture.Release(); err != nil {
				return err
			}
		case 10:
			if !c.texturing.Borrow().IsNull() {
				return stop(errors.New("FFont companion automatic texturing release reached an unbound non-NULL member"))
			}
		case 11:

			if err := c.base.destroy(); err != nil {
				return err
			}
		case 12:

			c.destroyed = true
			return nil
		}
		call.phase++
	}
}

func (c *ffontCompanion) FinishFxWidgetRelease(av nap.CurrentAVReference) error {
	if c == nil || av.IsNull() || av != c.base.av {
		return errors.New("FFont virtual terminal has a different physical receiver")
	}
	return c.destroy()
}
