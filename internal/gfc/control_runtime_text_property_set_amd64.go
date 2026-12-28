// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimeTextPropertySet struct {
	property             *controlRuntimeTextProperty
	next                 *controlRuntimeTextProvider
	attach               bool
	step                 uint8
	old, mode, owner     uint32
	unregister, register *controlRuntimeTextPropertyRecordCall
	oldRelease           *controlRuntimeTextRelease
	done, aborted        bool
}

func (f *controlRuntimeTextPropertySet) Run() (bool, error) {
	if f == nil {
		return false, errControlRuntimeText
	}
	if f.aborted {
		return false, errors.New("text provider assignment was aborted")
	}
	if f.done {
		return true, nil
	}
	p := f.property
	if err := p.enter(f); err != nil {
		return false, err
	}
	defer func() { p.active = false }()
	if err := f.run(); err != nil {
		return false, err
	}
	p.pending = nil
	return true, nil
}
func (f *controlRuntimeTextPropertySet) run() error {
	if f.aborted {
		return errors.New("text provider assignment was aborted")
	}
	p := f.property
	for !f.done {
		var err error
		switch f.step {
		case 0:
			f.old, err = p.read(8)
		case 1:
			if f.old == 0 {
				f.step = 3
				continue
			}
			f.mode, err = p.read(0x14)
		case 2:
			if f.mode == 1 || f.mode == 2 {
				if f.unregister == nil {
					provider, e := p.providerAt(f.old)
					if e != nil {
						return e
					}
					f.unregister = &controlRuntimeTextPropertyRecordCall{provider: provider, record: controlRuntimeTextPropertyRecord{property: p, mode: f.mode, remove: true}}
				}
				err = f.unregister.run()
			}
		case 3:
			if f.next != nil {
				err = f.next.retain()
			}
		case 4:
			f.old, err = p.read(8)
		case 5:
			if f.old != 0 {
				if f.oldRelease == nil {
					provider, e := p.providerAt(f.old)
					if e != nil {
						return e
					}
					f.oldRelease = &controlRuntimeTextRelease{provider: provider}
				}
				err = f.oldRelease.Run()
			}
		case 6:
			err = p.storeProvider(f.next)
		case 7:
			if f.next == nil {
				f.step = 12
				continue
			}
			if !f.attach {
				f.step = 9
				continue
			}
			f.owner, err = p.read(0x10)
		case 8:
			_, err = f.next.exchangeContext(f.owner, 0xbc81f0)
		case 9:
			f.mode, err = p.read(0x14)
		case 10:
			if f.mode == 1 || f.mode == 2 {
				if f.register == nil {
					f.register = &controlRuntimeTextPropertyRecordCall{
						freshProvider: true,
						record:        controlRuntimeTextPropertyRecord{property: p, mode: f.mode},
					}
				}
				err = f.register.run()
			}
		case 11:
		case 12:
			f.done = true
			return nil
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}

func (f *controlRuntimeTextPropertySet) abortRegistration() error {
	if f.aborted {
		return nil
	}
	if f.done || (f.step > 3 && f.step < 7) {
		return errors.New("text provider ownership transition must be continued")
	}
	if f.step <= 3 {
		if f.unregister != nil && !f.unregister.done {
			if err := f.unregister.abort(); err != nil {
				return err
			}
		}
	} else if f.register != nil && !f.register.done {
		if err := f.register.abort(); err != nil {
			return err
		}
	}
	f.aborted = true
	return nil
}
func (f *controlRuntimeTextPropertySet) AbortRegistration() error {
	if f == nil {
		return errControlRuntimeText
	}
	if f.aborted {
		return nil
	}
	p := f.property
	if p == nil || p.pending != f || p.active {
		return errControlRuntimeText
	}
	p.active = true
	defer func() { p.active = false }()
	if err := f.abortRegistration(); err != nil {
		return err
	}
	p.pending = nil
	return nil
}
