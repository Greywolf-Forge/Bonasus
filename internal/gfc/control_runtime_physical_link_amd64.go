// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/native32"
)

var errControlRuntimePhysicalLink = errors.New("GObject link requires its same live physical allocation")

type controlRuntimePhysicalLink struct {
	self        *controlRuntimePhysicalLink
	memory      *native32.Allocation
	emptyName   *native32.Allocation
	storage     *controlRuntimeTextStorage
	parent      *controlRuntimePhysicalControl
	initStarted bool
	constructed bool
	active      bool
	pending     any
}

type controlLinkKind uint32

func (kind controlLinkKind) size() uint32 {
	switch kind {
	case controlLinkOrdinary, controlLinkFolder:
		return 0x40
	case controlLinkAlias:
		return 0x44
	}
	return 0
}

const (
	controlLinkOrdinary controlLinkKind = iota + 1
	controlLinkFolder
	controlLinkAlias
)

func borrowControlRuntimePhysicalLink(memory, emptyName *native32.Allocation) *controlRuntimePhysicalLink {
	link := &controlRuntimePhysicalLink{memory: memory, emptyName: emptyName}
	link.self = link
	return link
}
func (p *controlRuntimePhysicalLink) read(offset uint32) (uint32, error) {
	return p.memory.Read32LE(int(offset))
}
func (p *controlRuntimePhysicalLink) word(offset, value uint32) error {
	return (controlRuntimeCursorWords{p.memory}).StoreConstructorWord(offset, value)
}
func (p *controlRuntimePhysicalLink) enter(frame any) error {
	if p == nil || p.self != p || !p.constructed || p.memory == nil ||
		p.active || (p.pending != nil && p.pending != frame) {
		return errControlRuntimePhysicalLink
	}
	p.pending, p.active = frame, true
	return nil
}

func constructControlRuntimePhysicalLink(p *controlRuntimePhysicalLink, constructor controlLinkKind) error {
	if p == nil || p.self != p || p.memory == nil || p.initStarted || p.active {
		return errControlRuntimePhysicalLink
	}
	extent := constructor.size()
	if extent == 0 {
		return errors.New("callback-link constructor is not bound")
	}
	if p.memory.Size() < int(extent) {
		return errControlRuntimePhysicalLink
	}
	p.initStarted = true
	if err := p.word(0, 0xaf1cb4); err != nil {
		return err
	}
	if err := initializeControlRuntimeConstructorSeed(controlRuntimeCursorWords{p.memory}, 4, 0xbece4c, 0); err != nil {
		return err
	}
	for _, v := range [...][2]uint32{{4, 0xaacb50}, {4, 0xaacddc}, {0, 0xaacce0}} {
		if err := p.word(v[0], v[1]); err != nil {
			return err
		}
	}
	empty, err := p.emptyName.Address32(0)
	if err != nil {
		return err
	}
	if err := p.word(0x14, empty); err != nil {
		return err
	}
	for _, v := range [...][2]uint32{
		{0x2c, 0}, {0x30, 0}, {0x34, 0}, {0x38, 0xffffffff},
		{8, 0}, {0x18, 0}, {0x1c, 0}, {0x20, 0}, {0x24, 0}, {0x28, 0}, {0x3c, 0},
		{0x10, 0x30000},
	} {
		if err := p.word(v[0], v[1]); err != nil {
			return err
		}
	}
	if constructor != controlLinkOrdinary {
		var flag [1]byte
		if err := p.memory.ReadAt(0x12, flag[:]); err != nil {
			return err
		}
		flag[0] |= 0x40
		if err := p.memory.WriteAt(0x12, flag[:]); err != nil {
			return err
		}
		primary, secondary := uint32(0xab18f0), uint32(0xab18ec)
		if constructor == controlLinkAlias {
			if err := p.word(0x40, 0); err != nil {
				return err
			}
			primary, secondary = 0xab17f0, 0xab17ec
		}
		if err := p.word(0, primary); err != nil {
			return err
		}
		if err := p.word(4, secondary); err != nil {
			return err
		}
	}
	p.constructed = true
	return nil
}
