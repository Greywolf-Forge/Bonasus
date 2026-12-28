// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
)

type controlRuntimePhysicalControlLink struct {
	control                 *controlRuntimePhysicalControl
	step                    uint8
	value, table            uint32
	constructor             controlLinkKind
	query                   PropertyTypeRef
	created, result         *controlRuntimePhysicalLink
	newEntered, newReturned bool
	newError                error
	retain                  controlRuntimeGObjectRetain
	done, aborted           bool
}

func (f *controlRuntimePhysicalControlLink) Run() (*controlRuntimePhysicalLink, error) {
	if f == nil {
		return nil, errControlRuntimePhysicalControl
	}
	if f.aborted {
		return nil, errors.New("Control link construction was abandoned")
	}
	if f.done {
		return f.result, nil
	}
	p := f.control
	if err := p.enter(f); err != nil {
		return nil, err
	}
	defer func() { p.active = false }()
	result, err := f.run()
	if f.done {
		p.pending = nil
	}
	return result, err
}

func (f *controlRuntimePhysicalControlLink) run() (*controlRuntimePhysicalLink, error) {
	if f.aborted {
		return nil, errors.New("Control link construction was abandoned")
	}
	p := f.control
	for !f.done {
		var err error
		switch f.step {
		case 0:
			f.value, err = p.read(0x10)
			if err == nil && f.value != 0 {
				f.step = 16
				continue
			}
		case 1:
			f.table, err = p.read(0)
		case 2:
			var ok bool
			f.query, ok = p.properties.LookupClass("GFolderObject")
			if !ok {
				return nil, ErrPropertyClassBinding
			}
		case 3:
			f.value, err = p.queryClassZero(f.table, f.query)
			if err == nil && f.value != 0 {
				f.constructor, f.step = controlLinkFolder, 7
				continue
			}
		case 4:
			f.table, err = p.read(0)
		case 5:
			var ok bool
			f.query, ok = p.properties.LookupClass("GAliasObject")
			if !ok {
				return nil, ErrPropertyClassBinding
			}
		case 6:
			f.value, err = p.queryClassZero(f.table, f.query)
			if err == nil {
				f.constructor = controlLinkOrdinary
				if f.value != 0 {
					f.constructor = controlLinkAlias
				}
			}
		case 7:
			if f.newEntered && !f.newReturned {
				return nil, errors.New("Control link constructor result remains unknown")
			}
			if !f.newEntered {
				f.newEntered = true
				func() {
					defer func() {
						if cause := recover(); cause != nil {
							f.newError = fmt.Errorf("Control link construction interrupted: %v", cause)
						}
					}()
					f.created, f.newError = newControlRuntimePhysicalLink(p.storage, p.emptyName, f.constructor)
					f.newReturned = true
				}()
			}
			if f.newError != nil {
				return nil, f.newError
			}
		case 8:
			address := uint32(0)
			if f.created != nil {
				address, err = f.created.memory.Address32(0)
				if err != nil {
					return nil, err
				}
			}
			err = p.word(0x10, address)
			if err == nil {
				p.link = f.created
			}
		case 9:
			if f.created == nil {
				f.step = 16
				continue
			}
		case 10:
			var address uint32
			address, err = p.memory.Address32(0)
			if err == nil {
				err = f.created.word(0x1c, address)
			}
			if err == nil {
				f.created.parent = p
			}
		case 11:
			f.value, err = p.read(12)
		case 12:
			if f.value == 0xbebc8c {
				return nil, errors.New("Control link publication reached unbound atomic parent retain")
			}
			f.table, err = p.read(0)
		case 13:
			if f.table != 0xab3b48 {
				return nil, errors.New("current Control v0C retain is not bound")
			}
		case 14:
			err = f.retain.resume(controlRuntimeCursorWords{p.memory})
		case 15:
			f.step = 16
			continue
		case 16:
			f.value, err = p.read(0x10)
		case 17:
			f.result, err = p.linkAt(f.value)
			if err == nil {
				f.done = true
			}
		}
		if err != nil {
			return nil, err
		}
		f.step++
	}
	return f.result, nil
}

func (f *controlRuntimePhysicalControlLink) CleanupUnpublished() error {
	if f == nil {
		return errControlRuntimePhysicalControl
	}
	if f.aborted {
		return nil
	}
	p := f.control
	if p == nil || p.pending != f || p.active || f.done || f.step > 7 {
		return errors.New("Control link publication must be continued")
	}
	if f.newEntered && !f.newReturned {
		return errors.New("Control link constructor result remains unknown")
	}
	if f.created != nil && f.created.constructed {
		return errors.New("completed Control link must continue its source lifecycle")
	}
	p.active = true
	defer func() { p.active = false }()
	if f.created != nil {
		if err := f.created.cleanupIncomplete(); err != nil {
			return err
		}
	}
	f.aborted, p.pending = true, nil
	return nil
}
