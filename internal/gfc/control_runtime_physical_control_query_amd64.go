// SPDX-License-Identifier: MIT
package gfc

import "errors"

func (p *controlRuntimePhysicalControl) queryClassZero(table uint32, query PropertyTypeRef) (uint32, error) {
	if table != 0xab3b48 {
		return 0, errors.New("current Control v8 query is not bound")
	}
	fresh, err := p.read(0)
	if err != nil {
		return 0, err
	}
	if fresh != 0xab3b48 {
		return 0, errors.New("current Control v4 metadata producer is not bound")
	}
	receiver, ok := p.properties.LookupClass("GCtrl")
	if !ok {
		return 0, ErrPropertyClassBinding
	}
	offset, found, err := receiver.QueryClassOffset(query)
	if err != nil || !found {
		return 0, err
	}

	return p.memory.Address32(int(offset))
}
