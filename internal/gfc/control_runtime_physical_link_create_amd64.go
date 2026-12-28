// SPDX-License-Identifier: MIT
package gfc

import "bonasusx5/internal/native32"

func newControlRuntimePhysicalLink(storage *controlRuntimeTextStorage, emptyName *native32.Allocation, constructor controlLinkKind) (*controlRuntimePhysicalLink, error) {
	if storage == nil || storage.allocateObject == nil || storage.freeObject == nil {
		return nil, errControlRuntimePhysicalLink
	}
	size := constructor.size()
	if size == 0 {
		return nil, errControlRuntimePhysicalLink
	}
	memory, err := storage.allocateObject(size)
	if memory == nil {
		return nil, err
	}
	p := borrowControlRuntimePhysicalLink(memory, emptyName)
	p.storage = storage
	if err != nil {
		return p, err
	}
	for _, v := range [...][2]uint32{{8, 0x56471e89}, {12, 0x9fe1234a}} {
		if err := p.word(v[0], v[1]); err != nil {
			return p, err
		}
	}
	if err := constructControlRuntimePhysicalLink(p, constructor); err != nil {
		return p, err
	}
	return p, nil
}

func (p *controlRuntimePhysicalLink) cleanupIncomplete() error {
	if p == nil || p.memory == nil {
		return nil
	}
	if p.self != p || p.constructed || p.active || p.pending != nil || p.storage == nil || p.storage.freeObject == nil {
		return errControlRuntimePhysicalLink
	}
	p.active = true
	defer func() { p.active = false }()
	if err := p.storage.freeObject(p.memory); err != nil {
		return err
	}
	p.memory = nil
	return nil
}
