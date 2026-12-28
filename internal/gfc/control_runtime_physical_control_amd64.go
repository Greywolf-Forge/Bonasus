// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/native32"
)

var errControlRuntimePhysicalControl = errors.New("Control requires its same physical storage and reached source bindings")

type controlRuntimePhysicalControl struct {
	self       *controlRuntimePhysicalControl
	memory     *native32.Allocation
	properties *PropertyIDs
	emptyName  *native32.Allocation
	storage    *controlRuntimeTextStorage
	link       *controlRuntimePhysicalLink
	active     bool
	pending    any
}

func borrowControlRuntimePhysicalControl(memory *native32.Allocation, properties *PropertyIDs, emptyName *native32.Allocation, storage *controlRuntimeTextStorage) *controlRuntimePhysicalControl {
	p := &controlRuntimePhysicalControl{memory: memory, properties: properties, emptyName: emptyName, storage: storage}
	p.self = p
	return p
}
func (p *controlRuntimePhysicalControl) read(offset uint32) (uint32, error) {
	return p.memory.Read32LE(int(offset))
}
func (p *controlRuntimePhysicalControl) word(offset, value uint32) error {
	return (controlRuntimeCursorWords{p.memory}).StoreConstructorWord(offset, value)
}
func (p *controlRuntimePhysicalControl) enter(frame any) error {
	if p == nil || p.self != p || p.memory == nil || p.active || (p.pending != nil && p.pending != frame) {
		return errControlRuntimePhysicalControl
	}
	p.pending, p.active = frame, true
	return nil
}
func (p *controlRuntimePhysicalControl) linkAt(address uint32) (*controlRuntimePhysicalLink, error) {
	if address == 0 {
		return nil, nil
	}
	if p.link == nil || p.link.self != p.link || p.link.memory == nil {
		return nil, errControlRuntimePhysicalControl
	}
	actual, err := p.link.memory.Address32(0)
	if err != nil {
		return nil, err
	}
	if actual != address {
		return nil, errControlRuntimePhysicalControl
	}
	return p.link, nil
}
