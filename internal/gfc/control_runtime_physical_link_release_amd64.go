// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimePhysicalLinkRelease struct {
	link          *controlRuntimePhysicalLink
	parentRelease func(*controlRuntimePhysicalControl, uint32) error
	parentFrame   *controlRuntimeGObjectRelease
	step          uint8
	value, table  uint32
	parent        *controlRuntimePhysicalControl
	terminal      *controlRuntimePhysicalLinkTerminal
	started, done bool
}

func (f *controlRuntimePhysicalLinkRelease) Run() error {
	if f == nil {
		return errControlRuntimePhysicalLink
	}
	if f.done {
		return nil
	}
	p := f.link
	if p == nil || p.self != p || p.active || (p.pending != nil && p.pending != f) ||
		(!f.started && (p.memory == nil || !p.constructed)) {
		return errControlRuntimePhysicalLink
	}
	p.pending, p.active, f.started = f, true, true
	defer func() { p.active = false }()
	err := f.run()
	if f.done {
		p.pending = nil
	}
	return err
}

func (f *controlRuntimePhysicalLinkRelease) run() error {
	p := f.link
	for !f.done {
		var err error
		switch f.step {
		case 0:
			f.table, err = p.read(0)
		case 1:
			switch f.table {
			case 0xaacce0, 0xab18f0, 0xab17f0:
			default:
				return errors.New("current callback-link v10 is not bound")
			}
		case 2:
			f.value, err = p.read(12)
		case 3:
			switch f.value {
			case 0xbece54:
				f.done = true
				continue
			case 0xbece4c:
			default:
				return errors.New("current callback-link release policy is not bound")
			}
		case 4:
			f.value, err = p.read(8)
		case 5:
			if f.value != 0 {
				err = p.word(8, f.value-1)
			}
		case 6:
			f.value, err = p.read(8)
		case 7:
			if f.value != 0 {
				f.done = true
				continue
			}
		case 8:
			f.value, err = p.read(0x1c)
		case 9:
			if f.value == 0 {
				f.step = 14
				continue
			}
			if p.parent == nil || p.parent.self != p.parent || p.parent.memory == nil {
				return errors.New("callback-link captured parent is not bound")
			}
			actual, e := p.parent.memory.Address32(0)
			if e != nil {
				return e
			}
			if actual != f.value {
				return errors.New("callback-link captured parent address differs")
			}
			f.parent = p.parent
		case 10:
			f.value, err = f.parent.read(8)
		case 11:
			if f.value&0x7fffffff > 1 {
				f.done = true
				continue
			}
		case 12:
			f.table, err = f.parent.read(0)
		case 13:
			if f.parentRelease == nil || f.parentFrame == nil {
				return errors.New("callback-link current parent release is not bound")
			}
			if err := f.parentRelease(f.parent, f.table); err != nil {
				return err
			}
			f.done = true
			continue
		case 14:
			err = p.word(12, 0xbece54)
		case 15:
			f.table, err = p.read(0)
		case 16:
			if f.terminal == nil {
				f.terminal = &controlRuntimePhysicalLinkTerminal{link: p, flags: 1, step: 1, table: f.table}
			}
			if err := f.terminal.run(); err != nil {
				return err
			}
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
