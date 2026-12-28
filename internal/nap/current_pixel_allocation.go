// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentPixelPhase uint8

const (
	currentPixelUnallocated currentPixelPhase = iota
	currentPixelRaw
	currentPixelCtorPending
	currentPixelConstructed
	currentPixelTerminal
	currentPixelRawFreed
)

func AllocateCurrentPixelData() *CurrentPixelData {
	return &CurrentPixelData{phase: currentPixelRaw}
}

func (p *CurrentPixelData) Construct(width, height uint32, descriptor CurrentPixelDataDescriptor) error {
	if p == nil || p.phase == currentPixelUnallocated ||
		p.phase == currentPixelTerminal || p.phase == currentPixelRawFreed {
		return errors.New("CURRENT pixel constructor has no live allocated receiver")
	}
	if p.parameterInitEntered {
		return p.parameterInitError
	}
	if p.phase != currentPixelRaw {
		return errors.New("CURRENT pixel receiver is already constructed")
	}
	p.parameterInitEntered = true
	p.phase = currentPixelCtorPending
	p.parameterInitError = errors.New("CURRENT pixel parameter constructor did not return")
	err := p.constructParameterPixels(width, height, descriptor)
	p.parameterInitError = err
	if err == nil {
		p.phase = currentPixelConstructed
	}
	return err
}

func (p *CurrentPixelData) RawFree() error {
	if p == nil || p.phase != currentPixelRaw || p.parameterInitEntered {
		return errors.New("CURRENT pixel raw free requires an allocation before constructor entry")
	}
	p.phase = currentPixelRawFreed
	p.retired, p.retirementComplete = true, true
	return nil
}

func (p *CurrentPixelData) DeleteUnowned() error {
	if p != nil && p.phase == currentPixelTerminal {
		if p.retirementComplete {
			return nil
		}
		return p.destroySource()
	}
	if err := p.valid(); err != nil {
		return err
	}
	if p.references != 0 {
		return errors.New("CURRENT pixel unowned delete reached an owning reference")
	}
	return p.retireSource()
}

func (p *CurrentPixelData) retireSource() error {
	p.phase, p.retired = currentPixelTerminal, true
	return p.destroySource()
}
