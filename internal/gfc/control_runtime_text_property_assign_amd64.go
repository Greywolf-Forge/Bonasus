// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimeTextPropertyAssign struct {
	destination, source         *controlRuntimeTextProperty
	attach                      bool
	step                        uint8
	owner, address, other       uint32
	literal                     uint16
	firstRelease, secondRelease *controlRuntimeTextRelease
	set                         *controlRuntimeTextPropertySet
	done                        bool
	aborted                     bool
}

func (f *controlRuntimeTextPropertyAssign) Run() (bool, error) {
	if f == nil {
		return false, errControlRuntimeText
	}
	if f.aborted {
		return false, errors.New("text property invocation was aborted")
	}
	if f.done {
		return true, nil
	}
	p := f.destination
	if err := p.enter(f); err != nil {
		return false, err
	}
	defer func() { p.active = false }()
	for !f.done {
		var err error
		switch f.step {
		case 0:
			f.owner, err = p.read(0x10)
		case 1:
			if f.owner == 0 {
				f.step = 10
			} else {
				f.step = 30
			}
			continue
		case 10:
			err = p.small(0)
		case 11:
			f.address, err = p.read(8)
		case 12:
			if f.address != 0 {
				if f.firstRelease == nil {
					provider, e := p.providerAt(f.address)
					if e != nil {
						return false, e
					}
					f.firstRelease = &controlRuntimeTextRelease{provider: provider}
				}
				err = f.firstRelease.Run()
			}
		case 13:
			err = p.storeProvider(nil)
		case 14:
			f.literal, err = f.source.smallValue()
		case 15:
			if f.literal != 0 {
				if e := p.small(f.literal); e != nil {
					return false, e
				}
				f.done = true
				continue
			}
		case 16:
			f.address, err = f.source.read(8)
			if err == nil && f.address == 0 {
				f.done = true
				continue
			}
		case 17:
			f.address, err = f.source.read(8)
		case 18:
			if f.address != 0 {
				provider, e := f.source.providerAt(f.address)
				if e != nil {
					return false, e
				}
				err = provider.retain()
			}
		case 19:
			f.address, err = p.read(8)
		case 20:
			if f.address != 0 {
				if f.secondRelease == nil {
					provider, e := p.providerAt(f.address)
					if e != nil {
						return false, e
					}
					f.secondRelease = &controlRuntimeTextRelease{provider: provider}
				}
				err = f.secondRelease.Run()
			}
		case 21:
			f.address, err = f.source.read(8)
		case 22:
			provider, e := f.source.providerAt(f.address)
			if e != nil {
				return false, e
			}
			err = p.storeProvider(provider)
		case 23:
			f.done = true
			continue
		case 30:
			f.literal, err = f.source.smallValue()
		case 31:
			if f.literal == 0 {
				f.step = 33
				continue
			}
			f.literal, err = f.source.smallValue()
		case 32:
			return false, errors.New("text assignment reached unbound current property.v3C literal setter")
		case 33:
			err = p.small(0)
		case 34:
			f.address, err = f.source.read(8)
		case 35:
			f.other, err = p.read(8)
			if err == nil && f.other == f.address {
				f.done = true
				continue
			}
		case 36:
			if f.set == nil {
				table, e := p.read(0)
				if e != nil {
					return false, e
				}
				if table != 0xae4c94 {
					return false, errControlRuntimeText
				}
				provider, e := f.source.providerAt(f.address)
				if e != nil {
					return false, e
				}
				f.set = &controlRuntimeTextPropertySet{property: p, next: provider, attach: f.attach}
			}
			err = f.set.run()
		case 37:
			f.done = true
			continue
		}
		if err != nil {
			return false, err
		}
		f.step++
	}
	p.pending = nil
	return true, nil
}

func (p *controlRuntimeTextProperty) smallValue() (uint16, error) {
	if p == nil || p.memory == nil {
		return 0, errControlRuntimeText
	}
	return p.memory.Read16LE(p.offset + 0xc)
}

type controlRuntimeTextPropertyBind struct {
	property                  *controlRuntimeTextProperty
	owner                     uint32
	callback                  [4]uint32
	step                      uint8
	literal                   uint16
	address                   uint32
	rebindTarget              *controlRuntimeTextProvider
	firstRelease, lastRelease *controlRuntimeTextRelease
	set                       *controlRuntimeTextPropertySet
	done                      bool
	aborted                   bool
}

func (f *controlRuntimeTextPropertyBind) Run() (bool, error) {
	if f == nil {
		return false, errControlRuntimeText
	}
	if f.aborted {
		return false, errors.New("text property invocation was aborted")
	}
	if f.done {
		return true, nil
	}
	p := f.property
	if err := p.enter(f); err != nil {
		return false, err
	}
	defer func() { p.active = false }()
	for !f.done {
		var err error
		switch f.step {
		case 0, 1, 2:
			err = p.word(0x18+int(f.step)*4, f.callback[f.step])
		case 3:
			err = p.word(0x10, f.owner)
		case 4:
			f.literal, err = p.smallValue()
		case 5:
			err = p.word(0x24, f.callback[3])
		case 6:
			err = p.word(0x14, 1)
		case 7:
			if f.literal == 0 {
				f.step = 10
				continue
			}
			err = p.small(0)
		case 8:
			return false, errors.New("text bind reached unbound current property.v4 literal setter")
		case 10:
			f.address, err = p.read(8)
			if err == nil && f.address == 0 {
				f.done = true
				continue
			}
		case 11:
			f.address, err = p.read(8)
		case 12:
			if f.address != 0 {
				provider, e := p.providerAt(f.address)
				if e != nil {
					return false, e
				}
				err = provider.retain()
			}
		case 13:
			f.address, err = p.read(8)
		case 14:
			if f.address != 0 {
				if f.firstRelease == nil {
					provider, e := p.providerAt(f.address)
					if e != nil {
						return false, e
					}
					f.rebindTarget = provider
					f.firstRelease = &controlRuntimeTextRelease{provider: provider}
				}
				err = f.firstRelease.Run()
			}
		case 15:
			err = p.storeProvider(nil)
		case 16:
			if f.set == nil {
				table, e := p.read(0)
				if e != nil {
					return false, e
				}
				if table != 0xae4c94 {
					return false, errControlRuntimeText
				}
				f.set = &controlRuntimeTextPropertySet{property: p, next: f.rebindTarget}
			}
			err = f.set.run()
		case 17:
			if f.rebindTarget != nil {
				if f.lastRelease == nil {
					f.lastRelease = &controlRuntimeTextRelease{provider: f.rebindTarget}
				}
				err = f.lastRelease.Run()
			}
		case 18:
			f.done = true
			continue
		}
		if err != nil {
			return false, err
		}
		f.step++
	}
	p.pending = nil
	return true, nil
}

func (f *controlRuntimeTextPropertyAssign) AbortRegistration() error {
	if f == nil {
		return errControlRuntimeText
	}
	if f.aborted {
		return nil
	}
	p := f.destination
	if p == nil || p.pending != f || p.active || f.done || f.step != 36 || f.set == nil {
		return errors.New("text property assignment has no abortable callback stage")
	}
	p.active = true
	defer func() { p.active = false }()
	if err := f.set.abortRegistration(); err != nil {
		return err
	}
	f.aborted, p.pending = true, nil
	return nil
}

func (f *controlRuntimeTextPropertyBind) AbortRegistration() error {
	if f == nil {
		return errControlRuntimeText
	}
	if f.aborted {
		return nil
	}
	p := f.property
	if p == nil || p.pending != f || p.active || f.done || f.step != 16 || f.set == nil {
		return errors.New("text property rebind has no abortable callback stage")
	}
	p.active = true
	defer func() { p.active = false }()
	if err := f.set.abortRegistration(); err != nil {
		return err
	}

	if f.rebindTarget != nil {
		if f.lastRelease == nil {
			f.lastRelease = &controlRuntimeTextRelease{provider: f.rebindTarget}
		}
		if err := f.lastRelease.Run(); err != nil {
			return err
		}
	}
	f.aborted, p.pending = true, nil
	return nil
}
