// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type engineCameraSlot struct {
	reference nap.CurrentCameraReference
	written   bool
	retained  bool
}

func (s *engineCameraSlot) construct(ref nap.CurrentCameraReference) error {
	if !s.written {
		s.reference, s.written = ref, true
	}
	if s.retained || s.reference.IsNull() {
		return nil
	}
	if err := s.reference.AVReference().Retain(); err != nil {
		return err
	}
	s.retained = true
	return nil
}

func (s *engineCameraSlot) release() error {
	if !s.retained {
		return nil
	}

	if err := s.reference.AVReference().Release(); err != nil {
		return err
	}
	s.retained = false
	return nil
}

type engineCameraRelease struct {
	storage []engineCameraSlot
	next    int
	end     int
}

func (r *engineCameraRelease) finish() error {
	for r.next < r.end {
		if err := r.storage[r.next].release(); err != nil {
			return err
		}
		r.next++
	}
	return nil
}

type engineCameraFactory func() (nap.CurrentCameraReference, error)

type engineCameraBank struct {
	storage  []engineCameraSlot
	end      int
	capacity int
	call     *engineCameraBankCall
	terminal *engineCameraRelease
	retired  bool
	failure  error
}

const engineCameraMaximumSlots = 0x3fffffff

func (b *engineCameraBank) fail(err error) error {
	if err != nil && b.failure == nil {
		b.failure = err
	}
	return err
}

func (b *engineCameraBank) borrow(index int) (nap.CurrentCameraReference, error) {
	if b == nil || b.retired || index < 0 || index >= b.end {
		return nap.CurrentCameraReference{}, errors.New("Engine camera borrow is outside its retained range")
	}
	if b.call != nil || b.terminal != nil {
		return nap.CurrentCameraReference{}, errors.New("Engine camera borrow reached an unfinished range lifecycle")
	}
	cell := &b.storage[index]
	if !cell.written || !cell.retained || cell.reference.IsNull() {
		return nap.CurrentCameraReference{}, errors.New("Engine camera borrow has no completed physical slot owner")
	}
	return cell.reference, nil
}

func (b *engineCameraBank) ensureIndex(index int, create engineCameraFactory) (nap.CurrentCameraReference, error) {
	if b == nil || b.retired || b.terminal != nil || index < 0 || index >= engineCameraMaximumSlots {
		return nap.CurrentCameraReference{}, errors.New("camera lookup requires a live range and a valid index")
	}
	if b.failure != nil && b.call == nil {
		return nap.CurrentCameraReference{}, b.failure
	}
	if b.call != nil && (b.call.final || b.call.request != index) {
		return nap.CurrentCameraReference{}, errors.New("camera lookup cannot replace an unfinished call")
	}
	for b.call != nil || index >= b.end {
		if b.call == nil {
			b.call = &engineCameraBankCall{request: index, target: b.end + 1, create: create}
		}
		if err := b.finishCall(); err != nil {
			return nap.CurrentCameraReference{}, b.fail(err)
		}
	}
	return b.borrow(index)
}

func (b *engineCameraBank) publish(index int, source nap.CurrentCameraReference, create engineCameraFactory) (nap.CurrentCameraReference, error) {
	target, err := b.ensureIndex(index, create)
	if err != nil {
		return nap.CurrentCameraReference{}, err
	}
	if b.failure != nil {
		return nap.CurrentCameraReference{}, b.failure
	}
	local, err := source.Local()
	if err != nil {
		return nap.CurrentCameraReference{}, b.fail(err)
	}
	if err = target.SetLocal(local.Translation, local.Rotation); err != nil {
		return nap.CurrentCameraReference{}, b.fail(err)
	}
	lens, err := source.State()
	if err != nil {
		return nap.CurrentCameraReference{}, b.fail(err)
	}
	if err = target.SetFrustum(lens.Frustum, lens.Orthographic); err != nil {
		return nap.CurrentCameraReference{}, b.fail(err)
	}

	lens, err = source.State()
	if err != nil {
		return nap.CurrentCameraReference{}, b.fail(err)
	}
	if err = target.SetViewport(lens.Viewport); err != nil {
		return nap.CurrentCameraReference{}, b.fail(err)
	}
	if err = target.Update(0, true); err != nil {
		return nap.CurrentCameraReference{}, b.fail(err)
	}
	return target, nil
}

func (b *engineCameraBank) finishViews(count int, create engineCameraFactory) error {
	if b == nil || b.retired || b.terminal != nil || count < 0 || count > engineCameraMaximumSlots {
		return errors.New("camera resize requires a live range and a valid count")
	}
	if b.failure != nil && b.call == nil {
		return b.failure
	}
	if b.call != nil && (!b.call.final || b.call.request != count) {
		return errors.New("camera resize cannot replace an unfinished call")
	}
	if b.call == nil {
		b.call = &engineCameraBankCall{final: true, request: count, target: count, create: create}
	}
	return b.fail(b.finishCall())
}

type engineCameraBankCall struct {
	final      bool
	request    int
	target     int
	create     engineCameraFactory
	birthTried bool
	birthError error
	temporary  engineCameraSlot
	phase      uint8
	fill       *engineCameraFill
	shrink     *engineCameraRelease
}

func (b *engineCameraBank) finishCall() error {
	c := b.call
	if c == nil {
		return nil
	}
	if c.phase == 0 {
		if !c.birthTried {
			c.birthTried = true
			if c.create == nil {
				c.birthError = errors.New("Engine camera range reached an unbound physical heap constructor")
			} else {
				c.temporary.reference, c.birthError = c.create()
			}
		}
		if c.birthError != nil {
			return c.birthError
		}
		if err := c.temporary.construct(c.temporary.reference); err != nil {
			return err
		}
		c.phase = 1
	}
	if c.phase == 1 {
		switch {
		case c.target > b.end:

			c.fill = &engineCameraFill{target: c.target, oldEnd: b.end,
				incoming: c.temporary.reference, helper: c.final || b.end == b.capacity}
		case c.target < b.end:
			c.shrink = &engineCameraRelease{storage: b.storage, next: c.target, end: b.end}
		}
		c.phase = 2
	}
	if c.phase == 2 {
		if c.fill != nil {
			if err := c.fill.finish(b); err != nil {
				return err
			}
		}
		if c.shrink != nil {
			if err := c.shrink.finish(); err != nil {
				return err
			}
			b.end = c.target
		}
		c.phase = 3
	}
	if err := c.temporary.release(); err != nil {
		return err
	}
	b.call = nil
	return nil
}

type engineCameraFill struct {
	target       int
	oldEnd       int
	incoming     nap.CurrentCameraReference
	helper       bool
	stable       engineCameraSlot
	phase        uint8
	newCapacity  int
	reallocated  bool
	storage      []engineCameraSlot
	cursor       int
	constructing bool
	oldRelease   engineCameraRelease
}

func (f *engineCameraFill) finish(b *engineCameraBank) error {
	if f.phase == 0 {
		if f.helper {
			if err := f.stable.construct(f.incoming); err != nil {
				return err
			}
		}
		if f.target < f.oldEnd || f.target > engineCameraMaximumSlots {
			return errors.New("camera count exceeds 32 bits")
		}
		f.reallocated = f.target > b.capacity
		if f.reallocated {
			grown := 0
			if b.capacity <= engineCameraMaximumSlots-b.capacity/2 {
				grown = b.capacity + b.capacity/2
			}
			f.newCapacity = max(grown, f.target)
			f.storage = make([]engineCameraSlot, f.newCapacity)
			f.cursor = 0
		} else {
			f.storage, f.cursor = b.storage, f.oldEnd
		}
		f.phase = 1
	}
	if f.phase == 1 {
		if f.reallocated {
			for f.cursor < f.oldEnd {
				if err := f.storage[f.cursor].construct(b.storage[f.cursor].reference); err != nil {
					return err
				}
				f.cursor++
			}
		}
		f.phase = 2
	}
	if f.phase == 2 {
		for f.cursor < f.target {
			cell := &f.storage[f.cursor]
			if !f.constructing {

				*cell = engineCameraSlot{}
				f.constructing = true
			}
			if err := cell.construct(f.incoming); err != nil {
				return err
			}
			f.cursor++
			f.constructing = false
		}
		if f.reallocated {
			f.oldRelease = engineCameraRelease{storage: b.storage, end: f.oldEnd}
		}
		f.phase = 3
	}
	if f.phase == 3 {
		if f.reallocated {
			if err := f.oldRelease.finish(); err != nil {
				return err
			}

			f.oldRelease.storage = nil
			b.capacity = f.newCapacity
			b.end = f.target
			b.storage = f.storage
		} else {
			b.end = f.target
		}
		f.phase = 4
	}
	if f.helper {
		if err := f.stable.release(); err != nil {
			return err
		}
	}
	return nil
}

func (b *engineCameraBank) retire() error {
	if b == nil || b.retired {
		return nil
	}
	if b.call != nil {
		if b.call.birthError != nil {

			if !b.call.temporary.reference.IsNull() {
				if err := b.call.temporary.reference.AVReference().DeleteUnowned(); err != nil {
					return b.fail(err)
				}
			}
			b.call = nil
		} else if err := b.finishCall(); err != nil {
			return b.fail(err)
		}
	}
	if b.terminal == nil {
		b.terminal = &engineCameraRelease{storage: b.storage, end: b.end}
	}
	if err := b.terminal.finish(); err != nil {
		return b.fail(fmt.Errorf("Engine retained Camera terminal: %w", err))
	}
	b.storage, b.terminal = nil, nil
	b.end, b.capacity, b.retired = 0, 0, true
	return nil
}
