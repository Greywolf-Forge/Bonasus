// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"sync"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/nap"
)

type FFont struct {
	assets   *nap.CurrentAssets
	process  *ffontProcess
	renderer FFontRendererSource
	next     *FFont

	filename     ffontFilenameMemory
	metrics      *ffontMetrics
	exclusions   fstring.WideSlot
	spacing      float32
	color        nap.NIFVec4
	savedColor   nap.NIFVec4
	workingColor nap.NIFVec4
	optional     any

	source     nap.CurrentSourceTextureSlot
	atlas      *FFontAtlas
	properties [4]nap.CurrentPropertySlot

	load            *ffontLoadCall
	ready           bool
	closing         bool
	closePhase      uint8
	filenameClose   ffontFilenameRelease
	exclusionsClose *fstring.WideReleaseCall
	closed          bool
}

type ffontProcess struct {
	issuer                  *nap.EffectIssuer
	head                    *FFont
	companionDimensionToken *byte
	stringOwner             *fstring.Owner
	stringOwnerEntered      bool
	stringOwnerError        error
	wideStringOwner         *fstring.WideOwner
	wideStringOwnerEntered  bool
	wideStringOwnerError    error
	countedWidePool         *controlRuntimeCountedWidePool
	countedWideEntered      bool
	countedWideError        error
	characterInputs         *ffontCharacterInputs
	sceneGlobals            [4]uint32
	sceneGlobalsKnown       [4]bool

	borrowMultibyteConversionState fstring.BorrowMultibyteConversionState

	minimapPixels [4]*nap.CurrentPixelData
}

var ffontProcesses = struct {
	sync.Mutex
	byIssuer map[*nap.EffectIssuer]*ffontProcess
}{byIssuer: make(map[*nap.EffectIssuer]*ffontProcess)}

func processForFFont(issuer *nap.EffectIssuer) *ffontProcess {
	ffontProcesses.Lock()
	defer ffontProcesses.Unlock()
	p := ffontProcesses.byIssuer[issuer]
	if p == nil {
		p = &ffontProcess{issuer: issuer}
		ffontProcesses.byIssuer[issuer] = p
	}
	return p
}

func newFFontResource(assets *nap.CurrentAssets) (*FFont, error) {
	issuer, err := assets.SourceTexturePolicyOwner()
	if err != nil {
		return nil, err
	}
	p := processForFFont(issuer)

	wide, err := p.requireWideStrings()
	if err != nil {
		return nil, err
	}
	empty, err := wide.NewSlot()
	if err != nil {
		return nil, err
	}
	f := &FFont{
		assets: assets, process: p,
		exclusions: *empty,
		color:      nap.NIFVec4{}, savedColor: nap.NIFVec4{},
		workingColor: nap.NIFVec4{},
		source:       nap.CurrentSourceTextureSlot{},
		properties:   [4]nap.CurrentPropertySlot{},
	}

	f.next = p.head
	p.head = f
	f.filename = nil
	f.color = issuer.ConstructionProfile().ParticleInitialColor
	f.optional = nil
	return f, nil
}

func (f *FFont) requireReady() error {
	if f == nil || f.process == nil || f.process.issuer == nil ||
		!f.ready || f.closing || f.closed {
		return errors.New("FFont has no ready live physical resource")
	}
	return nil
}

func (f *FFont) Measure(units []uint16, firstLine bool) (float32, error) {
	if err := f.requireReady(); err != nil {
		return 0, err
	}
	return f.metrics.measure(units, f.spacing, firstLine)
}

func (f *FFont) closeResource() error {
	if f == nil || f.closed {
		return nil
	}
	if f.process == nil || f.process.issuer == nil {
		return errors.New("FFont close has no constructed physical resource")
	}
	if f.load != nil && !f.load.returned {
		return errors.New("FFont loader is stopped inside an unfinished call; no normal resource unwind is established")
	}
	f.closing = true
	for {
		switch f.closePhase {
		case 0:

			link := &f.process.head
			for *link != nil && *link != f {
				link = &(*link).next
			}
			if *link != nil {
				*link = f.next
			}
		case 1:
			if err := f.source.Clear(); err != nil {
				return err
			}
		case 2, 3, 4, 5:
			if err := f.properties[f.closePhase-2].Clear(); err != nil {
				return err
			}
		case 6:
			if err := f.filenameClose.Run(&f.filename); err != nil {
				return err
			}
		case 7:
			f.optional = nil
		case 8:
			if f.metrics == nil {
				return errors.New("FFont destructor reached unknown raw metric allocation +54")
			}
			f.metrics.raw = nil
		case 9:
			f.metrics.index = nil
		case 10:

			if err := f.closeExclusions(); err != nil {
				return err
			}
		case 11:
			f.closed = true
			return nil
		}
		f.closePhase++
	}
}
