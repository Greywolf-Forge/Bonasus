// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/native32"
)

var errControlRuntimeText = errors.New("text provider requires its same live physical owner and source bindings")

type controlRuntimeTextStorage struct {
	strings        *controlRuntimeCountedWidePool
	allocateObject func(uint32) (*native32.Allocation, error)
	freeObject     func(*native32.Allocation) error
	allocateList   func(uint32) (*native32.Allocation, error)
	freeList       func(*native32.Allocation) error
}

type controlRuntimeTextProvider struct {
	self        *controlRuntimeTextProvider
	memory      *native32.Allocation
	storage     *controlRuntimeTextStorage
	text        controlRuntimeCountedWideCell
	assignment  *controlRuntimeCountedWideAssign
	callbacks   *native32.Allocation
	constructed bool
	textStarted bool
	active      bool
	pending     any
	terminal    *controlRuntimeTextTerminal
	incomplete  controlRuntimeTextIncomplete
}

func (p *controlRuntimeTextProvider) word(off, value uint32) error {
	return (controlRuntimeCursorWords{p.memory}).StoreConstructorWord(off, value)
}

func newControlRuntimeTextProvider(storage *controlRuntimeTextStorage, input *controlRuntimeCountedWideCell, context uint32) (*controlRuntimeTextProvider, error) {
	if storage == nil || storage.allocateObject == nil || storage.freeObject == nil ||
		storage.allocateList == nil || storage.freeList == nil || storage.strings == nil {
		return nil, errControlRuntimeText
	}
	memory, err := storage.allocateObject(0x34)
	if memory == nil {
		return nil, err
	}
	p := &controlRuntimeTextProvider{memory: memory, storage: storage}
	p.self = p
	p.text.memory, p.text.offset = memory, 0x30
	if err != nil {
		return p, err
	}
	p.active = true
	defer func() { p.active = false }()
	for _, v := range [...][2]uint32{{8, 0x56471e89}, {12, 0x9fe1234a}} {
		if err := p.word(v[0], v[1]); err != nil {
			return p, err
		}
	}
	if err := constructControlRuntimeConstructorBase(controlRuntimeCursorWords{memory}); err != nil {
		return p, err
	}
	for _, v := range [...][2]uint32{
		{0x14, 0xae5544}, {0x18, 0xae55c4},
		{0x20, 0}, {0x24, 0}, {0x28, 0}, {0x2c, context},
		{0, 0xaf1524}, {4, 0xaf151c}, {0x14, 0xaf149c}, {0x18, 0xaf1454},
	} {
		if err := p.word(v[0], v[1]); err != nil {
			return p, err
		}
	}

	if _, err := storage.strings.emptyAddress(); err != nil {
		return p, err
	}
	if err := p.text.store(storage.strings.empty); err != nil {
		return p, err
	}
	p.textStarted = true
	p.assignment = &controlRuntimeCountedWideAssign{pool: storage.strings, dst: &p.text, src: input}
	if err := p.assignment.Run(); err != nil {
		return p, err
	}
	p.constructed = true
	return p, nil
}

func (p *controlRuntimeTextProvider) available() error {
	if p == nil || p.self != p || p.memory == nil || !p.constructed || p.active || p.pending != nil {
		return errControlRuntimeText
	}
	return nil
}

func (p *controlRuntimeTextProvider) enter(frame any) error {
	if p == nil || p.self != p || p.memory == nil || !p.constructed || p.active ||
		(p.pending != nil && p.pending != frame) {
		return errControlRuntimeText
	}
	p.pending, p.active = frame, true
	return nil
}

func (p *controlRuntimeTextProvider) facet14() (uint32, error) {
	if err := p.available(); err != nil {
		return 0, err
	}
	return p.memory.Address32(0x14)
}

func (p *controlRuntimeTextProvider) facet18() (uint32, error) {
	if err := p.available(); err != nil {
		return 0, err
	}
	table, err := p.memory.Read32LE(0x14)
	if err != nil {
		return 0, err
	}
	if table != 0xaf149c {
		return 0, errControlRuntimeText
	}
	return p.memory.Address32(0x18)
}

func (p *controlRuntimeTextProvider) retain() error {
	if err := p.available(); err != nil {
		return err
	}
	table, err := p.memory.Read32LE(0x14)
	if err != nil {
		return err
	}
	if table != 0xaf149c {
		return errControlRuntimeText
	}
	frame := controlRuntimeGObjectRetain{}
	if err := frame.resume(controlRuntimeCursorWords{p.memory}); err != nil {
		return errors.Join(errControlRuntimeText, err)
	}
	return nil
}

func (p *controlRuntimeTextProvider) exchangeContext(value, expected uint32) (bool, error) {
	if _, err := p.facet18(); err != nil {
		return false, err
	}
	table, err := p.memory.Read32LE(0x18)
	if err != nil {
		return false, err
	}
	if table != 0xaf1454 {
		return false, errControlRuntimeText
	}
	current, err := p.memory.Read32LE(0x2c)
	if err != nil {
		return false, err
	}
	if current != expected {
		return false, nil
	}
	if err := p.word(0x2c, value); err != nil {
		return false, err
	}
	return true, nil
}

type controlRuntimeTextRelease struct {
	provider      *controlRuntimeTextProvider
	started, done bool
	release       controlRuntimeGObjectRelease
}

func (f *controlRuntimeTextRelease) Run() error {
	if f == nil {
		return errControlRuntimeText
	}
	if f.done {
		return nil
	}
	p := f.provider
	if err := p.enter(f); err != nil {
		return err
	}
	defer func() { p.active = false }()
	if !f.started {
		table, err := p.memory.Read32LE(0x14)
		if err != nil {
			return err
		}
		if table != 0xaf149c {
			return errControlRuntimeText
		}
		f.started = true
	}
	if err := f.release.resume(controlRuntimeCursorWords{p.memory}, func(table uint32) error {
		if p.terminal == nil {
			if table != 0xaf1524 {
				return errControlRuntimeText
			}
			p.terminal = &controlRuntimeTextTerminal{
				text: controlRuntimeCountedWideRelease{pool: p.storage.strings, slot: &p.text},
			}
		}
		return p.terminal.run(p)
	}); err != nil {
		return err
	}
	f.done, p.pending = true, nil
	return nil
}

type controlRuntimeTextTerminal struct {
	step  uint8
	value uint32
	text  controlRuntimeCountedWideRelease
	list  *native32.Allocation
}

func (f *controlRuntimeTextTerminal) run(p *controlRuntimeTextProvider) error {
	for f.step < 11 {
		var err error
		switch f.step {
		case 0:
			err = f.text.Run()
		case 1:
			f.value, err = p.memory.Read32LE(0x20)
		case 2:
			if f.value != 0 {
				if f.list == nil {
					if p.callbacks == nil {
						return errControlRuntimeText
					}
					address, e := p.callbacks.Address32(0)
					if e != nil {
						return e
					}
					if address != f.value {
						return errControlRuntimeText
					}
					f.list = p.callbacks
				}
				err = p.storage.freeList(f.list)
				if err == nil {
					p.callbacks = nil
				}
			}
		case 3:
			err = p.word(0x20, 0)
		case 4:
			err = p.word(0x24, 0)
		case 5:
			err = p.word(0x28, 0)
		case 6:
			err = p.word(0x18, 0xae4d40)
		case 7:
			err = p.word(0x14, 0xae4d40)
		case 8:
			f.value, err = p.memory.Read32LE(0x10)
		case 9:
			if f.value != 0 {
				return errors.New("text base callback link is not bound")
			}
			base := &controlRuntimeCursorNullBase{memory: p.memory}
			err = errors.Join(disposeControlRuntimeCallbackState(base), base.err)
		case 10:
			err = p.storage.freeObject(p.memory)
			if err == nil {
				p.memory = nil
			}
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}

type controlRuntimeTextIncomplete struct {
	step uint8
	debt *native32.Allocation
	text *controlRuntimeCountedWideRelease
}

func (p *controlRuntimeTextProvider) cleanupIncomplete() error {
	if p == nil || p.memory == nil {
		return nil
	}
	if p.self != p || p.constructed || p.active || p.pending != nil {
		return errControlRuntimeText
	}
	if p.assignment != nil && p.assignment.allocEntered && !p.assignment.allocReturned {
		return errors.New("text construction allocation has not returned; owner remains retained")
	}
	p.active = true
	defer func() { p.active = false }()
	f := &p.incomplete
	for f.step < 4 {
		var err error
		switch f.step {
		case 0:
			if p.assignment != nil && p.assignment.step <= 9 {
				f.debt = p.assignment.allocated
			}
		case 1:
			if f.debt != nil {
				err = p.storage.strings.free(f.debt)
			}
		case 2:
			if p.textStarted {
				if f.text == nil {
					f.text = &controlRuntimeCountedWideRelease{pool: p.storage.strings, slot: &p.text}
				}
				err = f.text.Run()
			}
		case 3:
			err = p.storage.freeObject(p.memory)
			if err == nil {
				p.memory = nil
			}
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}
