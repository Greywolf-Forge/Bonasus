// SPDX-License-Identifier: MIT
package crtlocale

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"bonasusx5/internal/native32"
	"bonasusx5/internal/winnls"
)

var (
	ErrOriginalImage     = errors.New("CRT attach requires the pinned original MSVCR71 image")
	ErrOriginUnsupported = errors.New("CRT process origin is outside the qualified SBCS/W route")
)

const (
	originalImageBytes  = 348160
	originalImageSHA256 = "8094af5ee310714caebccaeee7769ffb08048503ba478b879edfef5f1a24fefe"
	originalImageBase   = 0x7c340000
)

type ProcessOrigin struct {
	codePage *winnls.CodePage
	sort     *winnls.SortData
	ready    bool
}

func NewProcessOrigin(codePage *winnls.CodePage, sort *winnls.SortData) (*ProcessOrigin, error) {
	if codePage == nil || sort == nil {
		return nil, ErrOriginUnsupported
	}
	info := codePage.Info()
	switch info.CodePage {
	case 0, 932, 936, 949, 950, 1361:
		return nil, ErrOriginUnsupported
	}
	if info.MaximumCharacterSize != 1 {
		return nil, ErrOriginUnsupported
	}
	var cpinfo winnls.Win32CPInfo
	result, err := codePage.GetCPInfo(&cpinfo)
	if err != nil {
		return nil, fmt.Errorf("%w: GetCPInfo admission: %w", ErrOriginUnsupported, err)
	}
	if result.Value != 1 || cpinfo.MaxCharSize != 1 || cpinfo.LeadByte != [12]byte{} {
		return nil, ErrOriginUnsupported
	}
	if _, err := sort.CType(0, winnls.CType1); err != nil {
		return nil, fmt.Errorf("%w: sort owner: %w", ErrOriginUnsupported, err)
	}
	return &ProcessOrigin{codePage: codePage, sort: sort, ready: true}, nil
}

func (o *ProcessOrigin) GetACP() (uint32, error) {
	if o == nil || !o.ready {
		return 0, ErrOriginUnsupported
	}
	return uint32(o.codePage.Info().CodePage), nil
}

func Attach(image []byte, origin *ProcessOrigin) (*Process, error) {
	if origin == nil || !origin.ready {
		return nil, ErrOriginUnsupported
	}
	if len(image) != originalImageBytes {
		return nil, ErrOriginalImage
	}
	owned := append([]byte(nil), image...)
	sum := sha256.Sum256(owned)
	if fmt.Sprintf("%x", sum) != originalImageSHA256 {
		return nil, ErrOriginalImage
	}
	p := &Process{threads: make(map[int]*Thread), origin: origin}
	if err := p.initializeAttach(owned); err != nil {
		return p, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ready = true
	if _, err := p.currentThreadLocked(); err != nil {
		return p, err
	}
	_, err := p.attachMBCallbackLocked(p.allocateMBInfo)
	return p, err
}

func originalBytes(image []byte, va uint32, size int) ([]byte, error) {
	if va < originalImageBase || size < 0 {
		return nil, ErrOriginalImage
	}
	offset := uint64(va) - originalImageBase
	if offset > uint64(len(image)) || uint64(size) > uint64(len(image))-offset {
		return nil, ErrOriginalImage
	}
	return image[int(offset) : int(offset)+size], nil
}

func (p *Process) copyOriginal(image []byte, va uint32, size int) (*native32.Allocation, error) {
	data, err := originalBytes(image, va, size)
	if err != nil {
		return nil, err
	}
	a, err := p.allocate(size, false)
	if err != nil {
		return a, err
	}
	return a, a.WriteAt(0, data)
}

func (p *Process) initializeAttach(image []byte) error {
	rawHeader, err := originalBytes(image, 0x7c38ef48, localeBytes)
	if err != nil {
		return err
	}
	header := append([]byte(nil), rawHeader...)
	initialCell, err := originalBytes(image, 0x7c38ef44, 4)
	if err != nil || binary.LittleEndian.Uint32(initialCell) != 0x7c38ef48 {
		return ErrOriginalImage
	}

	if p.staticFields, err = p.allocate(0x28, false); err != nil {
		return err
	}
	if p.staticThread, err = p.allocate(1, false); err != nil {
		return err
	}
	if p.staticCName, err = p.copyOriginal(image, 0x7c38f120, 2); err != nil {
		return err
	}
	classification, err := p.copyOriginal(image, binary.LittleEndian.Uint32(header[0x48:]), 512)
	if err != nil {
		return err
	}
	timePrefix, err := p.allocate(0xb8, false)
	if err != nil {
		return err
	}
	refcount, err := originalBytes(image, binary.LittleEndian.Uint32(header[0x4c:])+0xb4, 4)
	if err != nil {
		return err
	}
	if err := timePrefix.WriteAt(0xb4, refcount); err != nil {
		return err
	}
	for _, field := range []struct {
		offset int
		memory *native32.Allocation
	}{{0x38, p.staticFields}, {0x48, classification}, {0x4c, timePrefix}} {
		pointer, err := address(field.memory)
		if err != nil {
			return err
		}
		binary.LittleEndian.PutUint32(header[field.offset:], pointer)
	}
	if p.initial, err = p.allocate(localeBytes, false); err != nil {
		return err
	}
	if err := p.initial.WriteAt(0, header); err != nil {
		return err
	}
	if p.globals, err = p.allocate(localeBytes, false); err != nil {
		return err
	}

	if err := p.globals.WriteAt(4, header[4:]); err != nil {
		return err
	}
	if p.current, err = p.allocate(4, false); err != nil {
		return err
	}
	initial, err := address(p.initial)
	if err != nil {
		return err
	}
	if err := write32(p.current, 0, initial); err != nil {
		return err
	}
	if p.ctypeName, err = p.allocate(4, false); err != nil {
		return err
	}
	name, err := address(p.staticCName)
	if err != nil {
		return err
	}
	if err := write32(p.ctypeName, 0, name); err != nil {
		return err
	}
	if p.mbCurrent, err = p.copyOriginal(image, 0x7c38b2d8, 4); err != nil {
		return err
	}
	if p.mbGlobals, err = p.allocate(mbGlobalBytes, false); err != nil {
		return err
	}
	for _, field := range []struct{ offset, size int }{
		{mbSelection, 4}, {mbMapCache, 4}, {mbTypeCache, 4},
		{mbLocale, 4}, {mbIsMultibyte, 4}, {mbCodePage, 4},
		{mbExtra, 12}, {mbClass, 257}, {mbCase, 256},
	} {
		data, err := originalBytes(image, mbSourceBase+uint32(field.offset), field.size)
		if err != nil {
			return err
		}
		if err := p.mbGlobals.WriteAt(field.offset, data); err != nil {
			return err
		}
	}
	return nil
}
