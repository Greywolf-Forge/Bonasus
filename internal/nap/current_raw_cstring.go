// SPDX-License-Identifier: MIT
package nap

import "bytes"

type currentCStringRead interface {
	strlen() (uint32, error)
	span(uint32) ([]byte, error)
}

func currentCStringByte(p currentCStringRead, at uint32) (byte, error) {
	if p == nil || at == ^uint32(0) {
		return 0, unsupportedCurrent("CString byte has no represented physical address")
	}
	data, err := p.span(at + 1)
	if err != nil {
		return 0, err
	}
	return data[at], nil
}

func currentCStringText(p currentCStringRead) (string, error) {
	if p == nil {
		return "", unsupportedCurrent("CString text has no physical pointer")
	}
	n, err := p.strlen()
	if err != nil {
		return "", err
	}
	data, err := p.span(n)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

type currentRawCString struct {
	self     *currentRawCString
	capacity uint32
	known    []byte
	zeroes   map[uint32]struct{}
	freed    bool
}

func newCurrentRawCString(capacity uint32) *currentRawCString {
	p := &currentRawCString{capacity: capacity}
	p.self = p
	return p
}

func (p *currentRawCString) live() error {
	if p == nil || p.self != p || p.freed {
		return unsupportedCurrent("raw CString has no live physical allocation")
	}
	return nil
}

func (p *currentRawCString) writePrefix(value []byte) error {
	if err := p.live(); err != nil {
		return err
	}
	if uint64(len(value)) > uint64(p.capacity) {
		return unsupportedCurrent("raw CString write exceeds its allocated span")
	}
	if len(p.known) < len(value) {
		p.known = append(p.known, value[len(p.known):]...)
	}
	copy(p.known, value)
	for at := range p.zeroes {
		if uint64(at) < uint64(len(value)) {
			delete(p.zeroes, at)
		}
	}
	p.joinKnownZeroes()
	return nil
}

func (p *currentRawCString) joinKnownZeroes() {
	for uint64(len(p.known)) < uint64(p.capacity) {
		at := uint32(len(p.known))
		if _, ok := p.zeroes[at]; !ok {
			return
		}
		p.known = append(p.known, 0)
		delete(p.zeroes, at)
	}
}

func (p *currentRawCString) storeNUL(at uint32) error {
	if err := p.live(); err != nil {
		return err
	}
	if at >= p.capacity {
		return unsupportedCurrent("raw CString NUL store is outside its allocation")
	}
	if uint64(at) < uint64(len(p.known)) {
		p.known[at] = 0
		return nil
	}
	if p.zeroes == nil {
		p.zeroes = make(map[uint32]struct{})
	}
	p.zeroes[at] = struct{}{}
	p.joinKnownZeroes()
	return nil
}

func (p *currentRawCString) strlen() (uint32, error) {
	if err := p.live(); err != nil {
		return 0, err
	}
	if at := bytes.IndexByte(p.known, 0); at >= 0 {
		return uint32(at), nil
	}
	return 0, unsupportedCurrent("raw CString strlen reaches an unknown byte or allocation boundary")
}

func (p *currentRawCString) span(n uint32) ([]byte, error) {
	if err := p.live(); err != nil {
		return nil, err
	}
	if n > p.capacity || uint64(n) > uint64(len(p.known)) {
		return nil, unsupportedCurrent("raw CString read exceeds its known allocated span")
	}
	return p.known[:n], nil
}

func (p *currentRawCString) release() error {
	if p == nil {
		return nil
	}
	if err := p.live(); err != nil {
		return err
	}
	p.freed = true
	p.known, p.zeroes = nil, nil
	return nil
}

func copyCurrentRawCStringBounded(dst *currentRawCString, capacity uint32, src currentCStringRead) error {
	if src == nil {
		return unsupportedCurrent("CString copy has no physical source pointer")
	}
	n, err := src.strlen()
	if err != nil {
		return err
	}
	count := capacity
	if capacity > n {
		count = n + 1
	}
	data, err := src.span(count)
	if err != nil {
		return err
	}
	if err := dst.writePrefix(data); err != nil {
		return err
	}
	return dst.storeNUL(capacity - 1)
}

func setCurrentRawCString(dst **currentRawCString, src *currentRawCString) error {
	if dst == nil {
		return unsupportedCurrent("raw CString setter has no physical pointer location")
	}
	if *dst != nil {
		if err := (*dst).release(); err != nil {
			return err
		}
		*dst = nil
	}
	if src == nil {
		return nil
	}
	first, err := src.span(1)
	if err != nil {
		return err
	}
	if first[0] == 0 {
		return nil
	}
	n, err := src.strlen()
	if err != nil {
		return err
	}
	capacity := n + 1
	*dst = newCurrentRawCString(capacity)
	return copyCurrentRawCStringBounded(*dst, capacity, src)
}
