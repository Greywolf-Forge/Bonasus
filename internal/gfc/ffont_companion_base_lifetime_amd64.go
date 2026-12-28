// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
)

type ffontCompanionBaseCloseCall struct {
	phase        uint8
	stopped      error
	automatic178 ffontAVTemporary
}
type ffontCompanionDetachCall struct {
	phase     uint8
	stopped   error
	output    ffontAVTemporary
	releasing bool
}

func (b *ffontCompanionBase) destroy() error {
	if b == nil || b.destroyed {
		return nil
	}
	if !b.initialized {
		if b.initStopped != nil {
			return b.initStopped
		}
		return errors.New("FFont base destructor has no normally returned constructor")
	}
	if c := b.detachCall; c != nil {

		if c.phase != 1 || !c.releasing || c.output.value != b.av {
			return errors.New("FFont base detach has an unfinished prefix")
		}
		count, err := b.av.ReferenceCount()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("FFont base detach output has not reached its zero-reference terminal")
		}
	}
	if b.closeCall == nil {
		b.closeCall = &ffontCompanionBaseCloseCall{}
	}
	c := b.closeCall
	if c.stopped != nil {
		return c.stopped
	}
	stop := func(err error) error {
		c.stopped = fmt.Errorf("FFont base close phase%d: %w", c.phase, err)
		return c.stopped
	}
	for {
		switch c.phase {
		case 0:
			if !b.managerKnown {
				return stop(errors.New("manager+E0 is unknown"))
			}
			if b.manager != nil {
				return stop(errors.New("non-NULL manager backrefs +8/fresh E0/+10 require their actual shared owner"))
			}
		case 1:
			if !b.helperKnown {
				return stop(errors.New("helper+124 is unknown"))
			}
			if b.helper124 != nil {
				return stop(errors.New("font helper must be destroyed and freed before clearing its slot"))
			}
		case 2:

			if err := b.model178.Clear(); err != nil {
				return err
			}
		case 3:

			c.automatic178.value = b.model178.Borrow()
		case 4:
			if err := c.automatic178.release(); err != nil {
				return err
			}
		case 5:
			if b.string120 == nil || b.strings == nil {
				return stop(errors.New("persistent FString slot is unbound"))
			}
			if err := b.strings.ReleaseData(b.string120.Data); err != nil {
				return stop(err)
			}
		case 6:
			sentinel, err := b.strings.NewSlot()
			if err != nil {
				return stop(err)
			}
			b.string120.Data = sentinel.Data
		case 7:

			if err := b.av.DeleteUnowned(); err != nil {
				return err
			}
		case 8:
			b.destroyed = true
			return nil
		}
		c.phase++
	}
}

func (b *ffontCompanionBase) detachSelf() (bool, error) {
	if b == nil {
		return false, errors.New("FFont base detach has no receiver")
	}
	c := b.detachCall
	if c == nil {
		if !b.initialized || b.destroyed || b.closeCall != nil {
			return false, errors.New("FFont base detach has no live constructed receiver")
		}
		c = &ffontCompanionDetachCall{}
		b.detachCall = c
	}

	if c.releasing {
		return false, errors.New("FFont base detach output release is already executing")
	}
	if c.stopped != nil {
		return false, c.stopped
	}
	stop := func(err error) (bool, error) { c.stopped = err; return false, err }
	if c.phase == 0 {
		tree, object, err := b.av.Resolve()
		if err != nil {
			return stop(err)
		}
		parent, err := tree.Parent(object)
		if err != nil {
			return stop(err)
		}
		if parent < 0 {
			b.detachCall = nil
			return false, nil
		}
		if !b.managerKnown {
			return stop(errors.New("FFont detach manager+E0 is unknown"))
		}
		if b.manager != nil {
			return stop(errors.New("font node cannot detach without its scene manager"))
		}
		parentAV, err := tree.AVReference(parent)
		if err != nil {
			return stop(err)
		}
		output, err := parentAV.DetachChild(b.av)
		c.output.value = output
		if err != nil {
			return stop(err)
		}
		c.phase = 1
	}
	if err := c.releaseOutput(); err != nil {
		return false, err
	}
	b.detachCall = nil

	return true, nil
}

func (c *ffontCompanionDetachCall) releaseOutput() error {
	c.releasing = true
	defer func() { c.releasing = false }()
	return c.output.release()
}
