// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimeTextErase struct {
	position, source, destination, end, out uint32
	step                                    uint8
	copy                                    *controlRuntimeCallbackCopy
	done                                    bool
}

func (f *controlRuntimeTextErase) run(p *controlRuntimeTextProvider) error {
	for !f.done {
		var err error
		switch f.step {
		case 0:
			f.end, err = p.memory.Read32LE(0x24)
		case 1:
			f.source, f.destination = f.position+0x20, f.position
		case 2:
			for f.source != f.end {
				if f.copy == nil {
					source, e := p.callbackAt(f.source)
					if e != nil {
						return e
					}
					destination, e := p.callbackAt(f.destination)
					if e != nil {
						return e
					}
					f.copy = &controlRuntimeCallbackCopy{source: source, destination: destination}
				}
				if e := f.copy.run(); e != nil {
					return e
				}
				f.source += 0x20
				f.destination += 0x20
				f.copy = nil
			}
		case 3:
			f.end, err = p.memory.Read32LE(0x24)
		case 4:
			err = p.word(0x24, f.end-0x20)
		case 5:
			f.out, f.done = f.position, true
			return nil
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}

type controlRuntimeTextCallbacks struct {
	provider              *controlRuntimeTextProvider
	input                 controlRuntimeTextCallbackRecord
	remove                bool
	step                  uint8
	find                  controlRuntimeTextCallbackFind
	push                  *controlRuntimeTextPush
	erase                 *controlRuntimeTextErase
	done, result, aborted bool
}

func (f *controlRuntimeTextCallbacks) Run() (bool, error) {
	if f == nil {
		return false, errControlRuntimeText
	}
	if f.aborted {
		return false, errors.New("callback invocation was aborted after refusal")
	}
	if f.done {
		return f.result, nil
	}
	p := f.provider
	if err := p.enter(f); err != nil {
		return false, err
	}
	defer func() { p.active = false }()
	finish := func(value bool) (bool, error) {
		f.done, f.result, p.pending = true, value, nil
		return value, nil
	}
	for {
		var err error
		switch f.step {
		case 0:
			table, e := p.memory.Read32LE(0x14)
			if e != nil {
				return false, e
			}
			if table != 0xaf149c {
				return false, errControlRuntimeText
			}
		case 1:
			table, e := p.memory.Read32LE(0x18)
			if e != nil {
				return false, e
			}
			if table != 0xaf1454 {
				return false, errControlRuntimeText
			}
		case 2:
			f.find.input = f.input
			err = f.find.run(p)
		case 3:
			if f.remove {
				if !f.find.found {
					return finish(true)
				}
				f.erase = &controlRuntimeTextErase{position: f.find.position}
			} else {
				if f.find.found {
					return finish(false)
				}
				f.push = &controlRuntimeTextPush{input: f.input}
			}
		case 4:
			if f.remove {
				err = f.erase.run(p)
			} else {
				err = f.push.run(p)
			}
		case 5:
			return finish(true)
		}
		if err != nil {
			return false, err
		}
		f.step++
	}
}

func (f *controlRuntimeTextCallbacks) Abort() error {
	if f == nil {
		return errControlRuntimeText
	}
	if f.aborted {
		return nil
	}
	if f.done {
		return errors.New("completed callback invocation cannot be aborted")
	}
	p := f.provider
	if p == nil || p.pending != f || p.active {
		return errControlRuntimeText
	}
	p.active = true
	defer func() { p.active = false }()
	if f.erase != nil {
		return errors.New("entered callback erase must be continued")
	}
	if f.push != nil {
		if err := f.push.abort(p); err != nil {
			return err
		}
	}
	f.aborted, p.pending = true, nil
	return nil
}
