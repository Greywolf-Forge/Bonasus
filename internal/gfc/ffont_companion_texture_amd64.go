// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

type ffontCompanionTextureCall struct {
	owner     *ffontCompanion
	argument  nap.CurrentTextureReference
	mapInput  nap.CurrentTextureReference
	baseMap   *nap.NIFTextureDescriptorRaw
	phase     uint8
	pending   error
	stopped   error
	executing bool
	complete  bool
}

type ffontCompanionTextureError struct {
	cause error
	call  *ffontCompanionTextureCall
}

func (e *ffontCompanionTextureError) Error() string {
	return "FFont companion texture: " + e.cause.Error()
}
func (e *ffontCompanionTextureError) Unwrap() error { return e.cause }
func (e *ffontCompanionTextureError) Resume() error { return e.call.resume() }

func (c *ffontCompanion) replaceTexture(argument nap.CurrentTextureReference) error {
	if c == nil || !c.constructed || !c.setupReturned || c.destroyed || c.close != nil {
		return errors.New("FFont companion texture has no available setup receiver")
	}
	if c.textureCall == nil {
		c.textureCall = &ffontCompanionTextureCall{owner: c, argument: argument}
	} else if c.textureCall.argument != argument {
		return errors.New("FFont companion texture has a different unfinished owned argument")
	}
	return c.textureCall.resume()
}

func (f *ffontCompanionTextureCall) entered(call func() error) error {
	if f.pending == nil {
		f.pending = call()
	} else if continuation, ok := f.pending.(interface{ Resume() error }); ok {
		f.pending = continuation.Resume()
	}
	return f.pending
}

func (f *ffontCompanionTextureCall) failure(cause error) error {
	return &ffontCompanionTextureError{cause: cause, call: f}
}

func (f *ffontCompanionTextureCall) resume() error {
	if f.complete {
		return nil
	}
	c := f.owner
	if c == nil || c.textureCall != f || f.executing {
		return errors.New("FFont companion texture has no resumable invocation at this call site")
	}
	if f.stopped != nil {
		return f.failure(f.stopped)
	}
	f.executing = true
	defer func() { f.executing = false }()
	for {
		switch f.phase {
		case 0:

			if err := f.entered(func() error { return c.texture.Set(f.argument) }); err != nil {
				return f.failure(err)
			}
		case 1:

			f.mapInput = c.texture.Borrow()
			property, err := c.texturing.Borrow().Texturing()
			if err != nil {
				f.stopped = err
				return f.failure(err)
			}
			f.baseMap, err = property.EnsureCurrentBaseMap()
			if err != nil {
				f.stopped = err
				return f.failure(err)
			}
		case 2:
			if err := f.entered(func() error { return f.baseMap.SetCurrentTexture(f.mapInput) }); err != nil {
				return f.failure(err)
			}
		case 3:

			if err := f.entered(f.argument.Release); err != nil {
				return f.failure(err)
			}
		case 4:
			f.complete = true
			c.textureCall = nil
			return nil
		}
		f.phase++
	}
}
