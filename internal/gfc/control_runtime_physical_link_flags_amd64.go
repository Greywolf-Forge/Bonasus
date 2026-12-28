// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimePhysicalLinkFlags struct {
	link      *controlRuntimePhysicalLink
	requested uint32
	step      uint8
	table     uint32
	masked    uint32
	set       controlRuntimePhysicalLinkSetFlags
	done      bool
}

func (f *controlRuntimePhysicalLinkFlags) Run() (uint8, error) {
	if f == nil {
		return 0, errControlRuntimePhysicalLink
	}
	if f.done {
		return 1, nil
	}
	p := f.link
	if err := p.enter(f); err != nil {
		return 0, err
	}
	defer func() { p.active = false }()
	for !f.done {
		var err error
		switch f.step {
		case 0:
			f.table, err = p.read(0)
		case 1:
			switch f.table {
			case 0xaacce0, 0xab18f0, 0xab17f0:
			default:
				return 0, errors.New("current callback-link v30 is not bound")
			}
		case 2:
			f.masked, err = p.read(0x10)
			if err == nil {
				f.masked = (f.masked ^ f.requested) & 0x111f0
			}
		case 3:
			var fresh uint32
			fresh, err = p.read(0x10)
			if err == nil {
				f.set.argument = f.masked ^ fresh
			}
		case 4:
			err = f.set.run(p)
		case 5:
			f.done = true
			continue
		}
		if err != nil {
			return 0, err
		}
		f.step++
	}
	p.pending = nil
	return 1, nil
}

type controlRuntimePhysicalLinkSetFlags struct {
	argument   uint32
	step       uint8
	old        uint32
	collection uint32
	fresh      uint32
	next       uint32
	notify     uint32
	done       bool
}

func (f *controlRuntimePhysicalLinkSetFlags) run(p *controlRuntimePhysicalLink) error {
	for !f.done {
		var err error
		switch f.step {
		case 0:
			f.old, err = p.read(0x10)
			if err == nil && f.old == f.argument {
				f.done = true
				continue
			}
		case 1:
			if (f.old^f.argument)&0x1000 != 0 {
				f.collection, err = p.read(0x24)
			}
		case 2:
			if f.collection != 0 {
				return errors.New("callback-link flags reached unbound collection migration")
			}
		case 3:
			f.fresh, err = p.read(0x10)
		case 4:
			f.next = f.argument
			if (f.fresh^f.argument)&0x4011f0 != 0 {
				f.next |= 0x20000
			}
		case 5:
			f.notify, err = p.read(0x28)
		case 6:
			err = p.word(0x10, f.next)
		case 7:
			if f.notify != 0 {
				return errors.New("callback-link flags reached unbound notification owner")
			}
		case 8:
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
