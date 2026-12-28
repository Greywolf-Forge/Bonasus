// SPDX-License-Identifier: MIT
package gfc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/nap"
)

type FFontSymbolCountSource interface {
	MaxNumSymbols() (int32, error)
}

type FFontProviderSource interface {
	FFontRendererSource
	FirstFontSymbol() (int32, error)
	AssignFontIDs(firstSymbol, padding int32) error
	FontGroups() ([]gametext.FontGroup, error)
	FontArtPath(tag string) (string, error)
}

type FFontCharacterIdentity uint8

const (
	FFontDefaultCharacters FFontCharacterIdentity = iota + 1
	FFontNumberCharacters
)

type FFontProvider struct {
	ids       ffontSymbolMemory
	idsStored bool
	word8     uint32
	resource  *FFont

	construction     *ffontProviderConstruction
	constructErr     error
	initialized      bool
	init             *ffontProviderInit
	closing          bool
	closePhase       uint8
	closeResource    *FFont
	resourceCaptured bool
	idsClose         ffontSymbolRelease
	closed           bool
}

type ffontProviderInit struct {
	input          FFontCharacterInput
	tag            string
	first          int32
	numberPointer  fstring.WideData
	defaultPointer fstring.WideData
	number         bool
	defaultMatch   bool
	target         int32
	characters     fstring.WideData
	wide           *fstring.WideOwner
	builder        *ffontCharacterBuilder
	groups         []gametext.FontGroup

	phase              string
	stopped            error
	returned           bool
	exclusion          *ffontExclusionAppend
	accumulatorRelease *fstring.WideReleaseCall
}

func (c *ffontProviderInit) stop(err error) error {
	c.stopped = fmt.Errorf("FFont provider %s: %w", c.phase, err)
	return c.stopped
}

func AllocateFFontProvider(source FFontSymbolCountSource) (*FFontProvider, error) {
	p := &FFontProvider{}
	p.construction = &ffontProviderConstruction{
		provider: p, source: source, allocate: newFFontSymbolMemory,
	}
	p.constructErr = p.construction.Run()
	return p, p.constructErr
}

func (p *FFontProvider) BorrowResource() (*FFont, error) {
	if p == nil || p.closed {
		return nil, errors.New("FFont resource borrow has no live outer receiver")
	}
	return p.resource, nil
}

type FFontSymbolApplication interface {
	FFontSymbolCountSource
	GameFontProvider() (*FFontProvider, error)
}

func ReadFFontSymbol(application FFontSymbolApplication, index int32) (int32, error) {
	if application == nil {
		return 0, errors.New("FFont symbol read has no application")
	}
	provider, err := application.GameFontProvider()
	if err != nil {
		return 0, err
	}
	count, err := application.MaxNumSymbols()
	if err != nil {
		return 0, err
	}
	if uint32(index) >= uint32(count) {
		return -1, nil
	}
	if provider == nil || provider.closed || !provider.idsStored || provider.ids == nil {
		return 0, errors.New("FFont symbol read reached an unavailable raw +4 allocation")
	}

	value, err := provider.ids.Read32LE(int(uint32(index) * 4))
	return int32(value), err
}

func WriteFFontSymbol(application FFontSymbolApplication, index, value int32) error {
	if application == nil {
		return errors.New("FFont symbol write has no application")
	}
	provider, err := application.GameFontProvider()
	if err != nil {
		return err
	}
	if provider == nil || provider.closed || !provider.idsStored || provider.ids == nil {
		return errors.New("FFont symbol write reached an unavailable raw +4 allocation")
	}
	var word [4]byte
	binary.LittleEndian.PutUint32(word[:], uint32(value))
	return provider.ids.WriteAt(int(uint32(index)*4), word[:])
}

func (p *FFontProvider) Initialize(assets *nap.CurrentAssets, source FFontProviderSource, input FFontCharacterInput, artTag string) error {
	if p == nil || p.closed || p.closing {
		return errors.New("FFont Initialize has no live outer receiver")
	}
	if p.constructErr != nil {
		return p.constructErr
	}
	if !p.idsStored {
		return errors.New("FFont Initialize has no returned constructor")
	}
	if p.init != nil {
		if p.init.stopped != nil {
			return p.init.stopped
		}
		return errors.New("FFont provider already entered Initialize")
	}
	if source == nil {
		return errors.New("FFont Initialize has no actual SDK/art source")
	}
	issuer, err := assets.SourceTexturePolicyOwner()
	if err != nil {
		return err
	}
	ffontProcesses.Lock()
	process := ffontProcesses.byIssuer[issuer]
	ffontProcesses.Unlock()
	if !input.captured || input.process == nil || input.process != process ||
		process.characterInputs == nil || !process.characterInputs.ready ||
		process.characterInputs.failure != nil {
		return errors.New("FFont Initialize has no captured input from these existing process cells")
	}
	call := &ffontProviderInit{
		input: input, tag: strings.Clone(ffontCString(artTag)),
	}
	p.init = call
	call.phase = "font provider: read first symbol"
	call.first, err = source.FirstFontSymbol()
	if err != nil {
		return call.stop(err)
	}
	call.phase = "font provider: assign SDK font IDs"
	if err = source.AssignFontIDs(call.first, 25); err != nil {
		return call.stop(err)
	}
	call.phase = "font provider: check number pointer"
	call.numberPointer = process.characterInputs.current[1].Data
	call.number, err = sameFFontCharacterPointer(call.input.data, call.numberPointer)
	if err != nil {
		return call.stop(err)
	}
	if !call.number {
		call.phase = "font provider: check default pointer"
		call.defaultPointer = process.characterInputs.current[0].Data
		call.defaultMatch, err = sameFFontCharacterPointer(call.input.data, call.defaultPointer)
		if err != nil {
			return call.stop(err)
		}
		call.target = 0x92
		if call.defaultMatch {
			call.phase = "font provider: read default length"
			count, scanErr := ffontCharacterLength(call.defaultPointer)
			if scanErr != nil {
				return call.stop(scanErr)
			}
			call.target = int32(count)
		}
		call.phase = "font provider: bind wide string"
		call.wide, err = process.requireWideStrings()
		if err != nil {
			return call.stop(err)
		}
		call.phase = "font provider: generate characters"
		call.builder = newFFontCharacterBuilder(call.wide, call.input.data, call.target, source)
		err = call.builder.Run()
		call.groups = call.builder.groups
		if err != nil {
			return call.stop(err)
		}
	}
	call.phase = "font provider: construct resource"
	resource, err := newFFontResource(assets)
	if err != nil {
		return call.stop(err)
	}
	resource.renderer = source
	p.resource = resource

	call.characters = call.input.data
	if !call.number {
		call.characters = call.builder.accumulator.Data
	}
	call.phase = "font provider: look up interface art"
	filename, err := source.FontArtPath(call.tag)
	if err != nil {
		return call.stop(err)
	}
	call.phase = "font provider: load resource with default flags"
	if call.number {

		p.resource.atlas = &FFontAtlas{}
	}
	if err = p.resource.loadResource(filename, call.characters); err != nil {
		return call.stop(err)
	}
	if !call.number {
		call.phase = "font provider: apply SDK exclusions"
		for group := 0; group < len(call.groups); group++ {
			for index := 0; index < len(call.groups[group].Units); index++ {

				current := p.resource
				if current == nil || current.closed {
					return call.stop(errors.New("late exclusion has no actual +C resource"))
				}
				call.exclusion = current.appendExclusion(call.groups[group].Units[index])
				if err := call.exclusion.Run(); err != nil {
					return call.stop(err)
				}
			}
		}
		call.exclusion = nil

		call.groups = nil
		call.builder.groups = nil
		call.phase = "font provider: acquire and release accumulator"
		call.accumulatorRelease = call.wide.Release(call.builder.accumulator.Data)
		if err = call.accumulatorRelease.Run(); err != nil {
			return call.stop(err)
		}

	}
	call.tag = ""
	call.returned = true
	p.initialized = true
	return nil
}

func (p *FFontProvider) Destroy() error {
	if p == nil || p.closed {
		return nil
	}
	if p.constructErr != nil || !p.idsStored {
		return errors.New("FFont outer terminal has no normally returned constructor")
	}
	if p.init != nil && !p.init.returned {
		return errors.New("FFont Initialize is stopped inside an unfinished call; normal outer unwind is not established")
	}
	p.closing = true
	for {
		switch p.closePhase {
		case 0:

			if !p.resourceCaptured {
				p.closeResource = p.resource
				p.resourceCaptured = true
			}
			if p.closeResource != nil {
				if err := p.closeResource.closeResource(); err != nil {
					return err
				}
				p.resource = nil
			}
		case 1:

			if err := p.idsClose.Run(&p.ids); err != nil {
				return err
			}
		case 2:
			p.closed = true
			return nil
		}
		p.closePhase++
	}
}
