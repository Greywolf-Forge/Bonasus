// SPDX-License-Identifier: MIT
package gfc

import (
	"encoding/binary"
	"errors"

	"bonasusx5/internal/native32"
)

type controlRuntimeTextProperty struct {
	self     *controlRuntimeTextProperty
	memory   *native32.Allocation
	offset   int
	provider *controlRuntimeTextProvider
	active   bool
	pending  any
}

func borrowControlRuntimeTextProperty(memory *native32.Allocation, offset int) *controlRuntimeTextProperty {
	p := &controlRuntimeTextProperty{memory: memory, offset: offset}
	p.self = p
	return p
}
func (p *controlRuntimeTextProperty) enter(frame any) error {
	if p == nil || p.self != p || p.memory == nil || p.active || (p.pending != nil && p.pending != frame) {
		return errControlRuntimeText
	}
	p.pending, p.active = frame, true
	return nil
}
func (p *controlRuntimeTextProperty) read(offset int) (uint32, error) {
	if p == nil || p.memory == nil {
		return 0, errControlRuntimeText
	}
	return p.memory.Read32LE(p.offset + offset)
}
func (p *controlRuntimeTextProperty) word(offset int, value uint32) error {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	return p.memory.WriteAt(p.offset+offset, raw[:])
}
func (p *controlRuntimeTextProperty) small(value uint16) error {
	var raw [2]byte
	binary.LittleEndian.PutUint16(raw[:], value)
	return p.memory.WriteAt(p.offset+0xc, raw[:])
}
func (p *controlRuntimeTextProperty) providerAt(address uint32) (*controlRuntimeTextProvider, error) {
	if address == 0 {
		return nil, nil
	}
	if p.provider == nil || p.provider.memory == nil {
		return nil, errControlRuntimeText
	}
	actual, err := p.provider.memory.Address32(0x14)
	if err != nil {
		return nil, err
	}
	if actual != address {
		return nil, errors.New("text property facet has no matching physical owner")
	}
	return p.provider, nil
}
func (p *controlRuntimeTextProperty) storeProvider(provider *controlRuntimeTextProvider) error {
	var address uint32
	var err error
	if provider != nil {
		address, err = provider.memory.Address32(0x14)
		if err != nil {
			return err
		}
	}
	if err := p.word(8, address); err != nil {
		return err
	}
	p.provider = provider
	return nil
}

type controlRuntimeTextPropertyInit struct{ step uint8 }

func (f *controlRuntimeTextPropertyInit) run(p *controlRuntimeTextProperty) error {
	for f.step < 6 {
		var err error
		switch f.step {
		case 0:
			err = p.word(0, 0xab3998)
		case 1:
			err = p.word(8, 0)
			if err == nil {
				p.provider = nil
			}
		case 2:
			err = p.small(0)
		case 3:
			err = p.word(0x10, 0)
		case 4:
			err = p.word(0x14, 0)
		case 5:
			err = p.word(0, 0xae4c94)
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}

type controlRuntimeTextPropertyRecord struct {
	property                              *controlRuntimeTextProperty
	mode                                  uint32
	terminal, remove                      bool
	memory                                *native32.Allocation
	step                                  uint8
	allocationEntered, allocationReturned bool
	allocationError                       error
	owner, callback                       native32.CapturedBytes
	done                                  bool
}

func (f *controlRuntimeTextPropertyRecord) word(offset int, value uint32) error {
	return (controlRuntimeCursorWords{f.memory}).StoreConstructorWord(uint32(offset), value)
}
func (f *controlRuntimeTextPropertyRecord) run() error {
	if f.done {
		return nil
	}
	if f.mode != 1 && f.mode != 2 {
		return errControlRuntimeText
	}
	if f.step == 0 {
		if f.allocationEntered && !f.allocationReturned {
			return errors.New("callback argument allocation has not returned")
		}
		if !f.allocationEntered {
			f.allocationEntered = true
			f.memory, f.allocationError = native32.NewAllocation(0x20)
			f.allocationReturned = true
		}
		if f.allocationError != nil {
			return f.allocationError
		}
		if f.memory == nil {
			return errControlRuntimeText
		}
		f.step = 1
	}
	p := f.property
	for !f.done {
		var err error
		if f.mode == 1 {
			switch f.step {
			case 1:
				if f.terminal {
					err = f.word(4, 0)
				} else {
					f.owner, err = p.memory.Capture(p.offset+0x10, 4)
				}
			case 2:
				if f.terminal {
					err = f.word(8, 1)
				} else {
					err = f.word(4, 0)
				}
			case 3:
				if f.terminal {
					f.owner, err = p.memory.Capture(p.offset+0x10, 4)
				} else {
					err = f.word(8, 1)
				}
			case 4:
				err = f.memory.Restore(0, f.owner)
			case 5, 6, 7, 8:
				i := int(f.step-5) * 4
				err = f.memory.CopyFrom(0x10+i, p.memory, p.offset+0x18+i, 4)
			case 9:
				f.done = true
				return nil
			}
		} else if f.terminal {
			switch f.step {
			case 1:
				err = f.word(0, 0)
			case 2:
				err = f.word(8, 2)
			case 3:
				f.owner, err = p.memory.Capture(p.offset+0x10, 4)
			case 4:
				err = f.memory.Restore(4, f.owner)
			case 5:
				f.callback, err = p.memory.Capture(p.offset+0x18, 4)
			case 6:
				err = f.memory.Restore(0x10, f.callback)
			case 7:
				f.done = true
				return nil
			}
		} else {
			switch f.step {
			case 1:
				f.owner, err = p.memory.Capture(p.offset+0x10, 4)
			case 2:
				err = f.memory.Restore(4, f.owner)
			case 3:
				f.callback, err = p.memory.Capture(p.offset+0x18, 4)
			case 4:
				err = f.word(8, 2)
			case 5:
				if f.remove {
					err = f.memory.Restore(0x10, f.callback)
				} else {
					err = f.word(0, 0)
				}
			case 6:
				if f.remove {
					err = f.word(0, 0)
				} else {
					err = f.memory.Restore(0x10, f.callback)
				}
			case 7:
				f.done = true
				return nil
			}
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}

type controlRuntimeTextPropertyRecordCall struct {
	record               controlRuntimeTextPropertyRecord
	provider             *controlRuntimeTextProvider
	callbacks            *controlRuntimeTextCallbacks
	freshProvider        bool
	providerWordCaptured bool
	providerWord         uint32
	step                 uint8
	done, aborted        bool
}

func (f *controlRuntimeTextPropertyRecordCall) run() error {
	if f.aborted {
		return errors.New("text callback argument call was aborted")
	}
	if f.done {
		return nil
	}
	if f.step == 0 {
		if err := f.record.run(); err != nil {
			return err
		}
		f.step = 1
	}
	if f.step == 1 {
		if f.freshProvider {
			if !f.providerWordCaptured {
				value, err := f.record.property.read(8)
				if err != nil {
					return err
				}
				f.providerWord, f.providerWordCaptured = value, true
			}
			if f.provider == nil {
				provider, err := f.record.property.providerAt(f.providerWord)
				if err != nil {
					return err
				}
				if provider == nil {
					return errors.New("text registration reached a NULL current provider")
				}
				f.provider = provider
			}
		}
		if f.callbacks == nil {
			f.callbacks = &controlRuntimeTextCallbacks{provider: f.provider, remove: f.record.remove, input: controlRuntimeTextCallbackRecord{f.record.memory, 0}}
		}
		if _, err := f.callbacks.Run(); err != nil {
			return err
		}
		f.step = 2
	}
	if err := f.record.memory.Release(); err != nil {
		return err
	}
	f.done = true
	return nil
}
func (f *controlRuntimeTextPropertyRecordCall) abort() error {
	if f.aborted {
		return nil
	}
	if f.done {
		return errors.New("completed text callback argument call cannot be aborted")
	}
	if f.record.allocationEntered && !f.record.allocationReturned {
		return errors.New("callback argument allocation result remains unknown")
	}
	if f.callbacks != nil && !f.callbacks.done {
		if err := f.callbacks.Abort(); err != nil {
			return err
		}
	}
	if err := f.record.memory.Release(); err != nil {
		return err
	}
	f.aborted = true
	return nil
}

type controlRuntimeTextPropertyClose struct {
	property       *controlRuntimeTextProperty
	step           uint8
	captured, mode uint32
	unregister     *controlRuntimeTextPropertyRecordCall
	release        *controlRuntimeTextRelease
	done           bool
}

func (f *controlRuntimeTextPropertyClose) Run() error {
	if f == nil {
		return errControlRuntimeText
	}
	if f.done {
		return nil
	}
	p := f.property
	if err := p.enter(f); err != nil {
		return err
	}
	defer func() { p.active = false }()
	for !f.done {
		var err error
		switch f.step {
		case 0:
			f.captured, err = p.read(8)
		case 1:
			err = p.word(0, 0xab3998)
		case 2:
			if f.captured == 0 {
				f.step = 5
				continue
			}
			f.mode, err = p.read(0x14)
		case 3:
			if f.mode != 1 && f.mode != 2 {
				f.step = 5
				continue
			}
			if f.unregister == nil {
				provider, e := p.providerAt(f.captured)
				if e != nil {
					return e
				}
				f.unregister = &controlRuntimeTextPropertyRecordCall{provider: provider, record: controlRuntimeTextPropertyRecord{property: p, mode: f.mode, terminal: true, remove: true}}
			}
			err = f.unregister.run()
		case 4:

		case 5:
			err = p.word(0x10, 0)
		case 6:
			f.captured, err = p.read(8)
		case 7:
			if f.captured != 0 {
				if f.release == nil {
					provider, e := p.providerAt(f.captured)
					if e != nil {
						return e
					}
					f.release = &controlRuntimeTextRelease{provider: provider}
				}
				err = f.release.Run()
			}
		case 8:
			f.done, p.pending = true, nil
			return nil
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}
