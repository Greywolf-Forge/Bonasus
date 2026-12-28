// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimePhysicalLinkTerminal struct {
	link                             *controlRuntimePhysicalLink
	flags                            uint32
	step                             uint8
	table, secondary, address, value uint32
	name                             controlRuntimePhysicalNarrowRelease
	done                             bool
}

func (f *controlRuntimePhysicalLinkTerminal) Run() (uint32, error) {
	if f == nil {
		return 0, errControlRuntimePhysicalLink
	}
	if f.done {
		return f.address, nil
	}
	p := f.link
	if err := p.enter(f); err != nil {
		return 0, err
	}
	defer func() { p.active = false }()
	err := f.run()
	if f.done {
		p.pending = nil
	}
	return f.address, err
}

func (f *controlRuntimePhysicalLinkTerminal) run() error {
	p := f.link
	for !f.done {
		var err error
		switch f.step {
		case 0:
			f.table, err = p.read(0)
		case 1:
			switch f.table {
			case 0xaacce0:
			case 0xab18f0:
				f.secondary = 0xab18ec
			case 0xab17f0:
				f.secondary = 0xab17ec
			default:
				return errors.New("current callback-link scalar terminal is not bound")
			}
			f.address, err = p.memory.Address32(0)
		case 2:
			if f.secondary != 0 {
				err = p.word(0, f.table)
			}
		case 3:
			if f.secondary != 0 {
				err = p.word(4, f.secondary)
			}
		case 4:
			err = p.word(0, 0xaacce0)
		case 5:
			err = p.word(4, 0xaacddc)
		case 6:
			f.value, err = p.read(0x24)
		case 7:
			if f.value != 0 {
				return errors.New("callback-link terminal reached unbound collection disposal")
			}

		case 8:
			f.value, err = p.read(0x28)
		case 9:
			if f.value != 0 {
				return errors.New("callback-link terminal reached unbound notification owner")
			}
		case 10:
			f.value, err = p.read(0x3c)
		case 11:
			if f.value != 0 {
				return errors.New("callback-link terminal reached unbound wide-string holder")
			}
		case 12:
			f.value, err = p.read(0x34)
		case 13:
			if f.value != 0 {
				return errors.New("callback-link terminal reached unbound resource v8")
			}
		case 14:
			f.value, err = p.read(0x2c)
		case 15:
			if f.value != 0 {
				return errors.New("callback-link terminal reached unbound A2C release")
			}
		case 16:
			if f.name.memory == nil {
				f.name.memory, f.name.offset, f.name.emptyName = p.memory, 0x14, p.emptyName
			}
			err = f.name.run()
		case 17:
			err = p.word(4, 0xae4e7c)
		case 18:
			err = p.word(0, 0xae4d40)
		case 19:
			if f.flags&1 != 0 {
				if p.storage == nil || p.storage.freeObject == nil {
					return errors.New("callback-link scalar raw free is not bound")
				}
				err = p.storage.freeObject(p.memory)
				if err == nil {
					p.memory = nil
				}
			}
		case 20:
			p.constructed = false
			f.done = true
			continue
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}
