// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"io"
	"reflect"
	"slices"
)

type CurrentPixelPaletteResident interface {
	ReleasePixelPalette() error
}

type CurrentPixelPaletteRenderer interface {
	CreatePixelPalette(*CurrentPixelPalette) (CurrentPixelPaletteResident, error)
}

type currentPaletteAllocation struct {
	bytes uint64
	known []byte
	freed bool
}

type CurrentPixelPalette struct {
	assets                                       *CurrentAssets
	issuer                                       *EffectIssuer
	previous, next                               *CurrentPixelPalette
	listed                                       bool
	constructing                                 bool
	value                                        NIFPixelPalette
	count, revision, references                  uint32
	allocation                                   *currentPaletteAllocation
	resident                                     CurrentPixelPaletteResident
	retired, entriesReleased, retirementComplete bool
}

func newStreamCurrentPixelPalette(assets *CurrentAssets, issuer *EffectIssuer) *CurrentPixelPalette {
	p := &CurrentPixelPalette{assets: assets, issuer: issuer, revision: 1}
	p.registerProcess()
	return p
}

func (p *CurrentPixelPalette) registerProcess() {
	if issuer := p.issuer; issuer != nil {
		issuer.paletteMu.Lock()
		if issuer.paletteHead == nil {
			issuer.paletteHead = p
		}
		p.previous = issuer.paletteTail
		if issuer.paletteTail != nil {
			issuer.paletteTail.next = p
		}
		issuer.paletteTail = p
		p.listed = true
		issuer.paletteMu.Unlock()
	}
}

func (p *CurrentPixelPalette) valid() error {
	if p == nil || p.retired || p.issuer == nil || (!p.listed && !p.constructing) {
		return errors.New("CURRENT palette reference has no live physical process owner")
	}
	return nil
}
func (p *CurrentPixelPalette) retain() error {
	if err := p.valid(); err != nil {
		return err
	}
	p.references++
	return nil
}
func (p *CurrentPixelPalette) release() error {
	if p != nil && p.retired && !p.retirementComplete {
		return p.destroy()
	}
	if err := p.valid(); err != nil {
		return err
	}
	if p.references == 0 {
		return errors.New("CURRENT palette reference is not owned")
	}
	p.references--
	if p.references != 0 {
		return nil
	}
	p.retired = true
	return p.destroy()
}

func (p *CurrentPixelPalette) destroy() error {
	if !p.entriesReleased {
		if p.allocation != nil {
			p.allocation.known = nil
			p.allocation.freed = true
		}
		p.value.Entries = nil
		p.entriesReleased = true
	}
	if p.resident != nil {
		if err := p.resident.ReleasePixelPalette(); err != nil {
			return err
		}
		p.resident = nil
	}
	if p.listed {
		issuer := p.issuer
		issuer.paletteMu.Lock()

		if issuer.paletteHead == p {
			issuer.paletteHead = p.next
		}
		if issuer.paletteTail == p {
			issuer.paletteTail = p.previous
		}
		if p.previous != nil {
			p.previous.next = p.next
		}
		if p.next != nil {
			p.next.previous = p.previous
		}
		p.listed = false
		issuer.paletteMu.Unlock()
	}
	p.retirementComplete = true
	return nil
}

func (p *CurrentPixelPalette) loadSourceAlpha(value byte) error {
	if err := p.valid(); err != nil {
		return err
	}
	p.value.HasAlpha = 0
	if value != 0 {
		p.value.HasAlpha = 1
	}
	return nil
}

func (p *CurrentPixelPalette) loadSourceCount(count uint32) error {
	if err := p.valid(); err != nil {
		return err
	}
	if count == p.count {
		return nil
	}
	if p.allocation != nil {
		p.allocation.known = nil
		p.allocation.freed = true
	}
	p.count = count
	p.value.Entries = nil
	bytes := uint64(count) * 4
	if bytes > 0xffffffff {
		return unsupportedCurrent("SOURCE palette allocation reached wrapped 32-bit storage arithmetic")
	}
	p.allocation = &currentPaletteAllocation{bytes: bytes}
	return nil
}

func (p *CurrentPixelPalette) loadSourceEntries(value []byte) error {
	if err := p.valid(); err != nil {
		return err
	}
	want := uint64(p.count) * 4
	if p.allocation == nil {
		if want != 0 || len(value) != 0 {
			return errors.New("SOURCE palette read lacks its physical allocation")
		}
		return nil
	}
	if p.allocation.freed || uint64(len(value)) > p.allocation.bytes {
		return errors.New("SOURCE palette read exceeds its live physical allocation")
	}

	if len(value) > len(p.allocation.known) {
		p.allocation.known = append(p.allocation.known, value[len(p.allocation.known):]...)
	}
	copy(p.allocation.known, value)
	p.value.Entries = make([][4]byte, len(p.allocation.known)/4)
	for i := range p.value.Entries {
		copy(p.value.Entries[i][:], p.allocation.known[i*4:i*4+4])
	}
	if uint64(len(value)) != want {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (p *CurrentPixelPalette) finishSourceLoad() error {
	if err := p.valid(); err != nil {
		return err
	}
	if p.count != 0 && (p.allocation == nil || uint64(len(p.allocation.known)) != uint64(p.count)*4) {
		return errors.New("SOURCE palette renderer reached unknown entry bytes")
	}
	backend, err := p.assets.sourceTextureBackend()
	if err != nil {
		return err
	}
	renderer, err := backend.SourceTextureRenderer()
	if err != nil || renderer == nil {
		return err
	}
	receiver, ok := renderer.(CurrentPixelPaletteRenderer)
	if !ok {
		return unsupportedCurrent("SOURCE palette requires its actual renderer virtual+F0")
	}
	resident, err := receiver.CreatePixelPalette(p)
	if resident != nil {
		value := reflect.ValueOf(resident)
		if value.Kind() != reflect.Pointer || value.IsNil() || !value.Type().Comparable() {
			return errors.New("CURRENT palette renderer returned no physical resident pointer")
		}
	}
	p.resident = resident
	return err
}

type CurrentPixelPaletteObservation struct {
	identity *CurrentPixelPalette
	value    NIFPixelPalette
	revision uint32
}

func (p *CurrentPixelPalette) Observe() (*CurrentPixelPaletteObservation, error) {
	if err := p.valid(); err != nil {
		return nil, err
	}
	if p.count != 0 && (p.allocation == nil || uint64(len(p.allocation.known)) != uint64(p.count)*4) {
		return nil, errors.New("CURRENT palette observation reached unknown SOURCE allocation bytes")
	}
	value := p.value
	value.Entries = slices.Clone(value.Entries)
	return &CurrentPixelPaletteObservation{identity: p, value: value, revision: p.revision}, nil
}
func (o *CurrentPixelPaletteObservation) Value() NIFPixelPalette {
	if o == nil {
		return NIFPixelPalette{}
	}
	value := o.value
	value.Entries = slices.Clone(value.Entries)
	return value
}
func (o *CurrentPixelPaletteObservation) Revision() uint32 {
	if o == nil {
		return 0
	}
	return o.revision
}
func (o *CurrentPixelPaletteObservation) SamePalette(other *CurrentPixelPaletteObservation) bool {
	return o != nil && other != nil && o.identity == other.identity
}
