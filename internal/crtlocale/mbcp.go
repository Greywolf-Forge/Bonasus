// SPDX-License-Identifier: MIT
package crtlocale

import (
	"fmt"

	"bonasusx5/internal/native32"
	"bonasusx5/internal/winnls"
)

const (
	mbSourceBase  = 0x7c38b2a4
	mbSelection   = 0x7c38b2a4 - mbSourceBase
	mbMapCache    = 0x7c38b2b4 - mbSourceBase
	mbTypeCache   = 0x7c38b2b8 - mbSourceBase
	mbLocale      = 0x7c38b2d4 - mbSourceBase
	mbIsMultibyte = 0x7c38b2dc - mbSourceBase
	mbCodePage    = 0x7c38b2e0 - mbSourceBase
	mbExtra       = 0x7c38b2f0 - mbSourceBase
	mbClass       = 0x7c38ca60 - mbSourceBase
	mbCase        = 0x7c38cb80 - mbSourceBase
	mbGlobalBytes = 0x7c38cc80 - mbSourceBase
)

func (p *Process) SetMBCP(selector int32) (int32, error) {
	if p == nil {
		return -1, ErrUnbound
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.setMBCPLocked(selector, p.allocateMBInfo)
}

type mbInfoAllocator func() (*native32.Allocation, error)

func (p *Process) attachMBCallbackLocked(allocate mbInfoAllocator) (int32, error) {
	_, err := p.setMBCPLocked(-3, allocate)
	return 0, err
}

func (p *Process) setMBCPLocked(selector int32, allocate mbInfoAllocator) (int32, error) {
	if err := p.check(); err != nil {
		return -1, err
	}
	if selector != -3 || p.origin == nil || !p.origin.ready || p.mbGlobals == nil {
		return -1, ErrOriginUnsupported
	}
	if err := write32(p.mbGlobals, mbSelection, 0); err != nil {
		return -1, p.stop(err)
	}
	if err := write32(p.mbGlobals, mbSelection, 1); err != nil {
		return -1, p.stop(err)
	}
	codepage, err := p.origin.GetACP()
	if err != nil {
		return -1, p.stop(err)
	}
	currentPage, err := p.mbGlobals.Read32LE(mbCodePage)
	if err != nil {
		return -1, p.stop(err)
	}
	if codepage == currentPage {
		return 0, nil
	}
	current, err := p.mbCurrent.Read32LE(0)
	if err != nil {
		return -1, p.stop(err)
	}
	var candidate *native32.Allocation
	if current != 0 {
		memory, err := p.mbInfoStorage(current)
		if err != nil {
			return -1, p.stop(err)
		}
		count, err := memory.Read32LE(0)
		if err != nil {
			return -1, p.stop(err)
		}
		if count == 0 {
			candidate = memory
		}
	}
	if candidate == nil {
		candidate, err = allocate()
		if err != nil {

			return -1, p.stop(err)
		}
		if candidate == nil {
			return -1, nil
		}
	}
	status, err := p.produceMBGlobalsLocked(codepage)
	return p.finishMBHelperLocked(candidate, status, err)
}

func (p *Process) finishMBHelperLocked(candidate *native32.Allocation, status int32, callErr error) (int32, error) {
	if callErr != nil {
		return -1, p.stop(callErr)
	}
	if status == -1 {
		if err := p.freeMBCandidateLocked(candidate); err != nil {
			return -1, p.stop(err)
		}
		return -1, nil
	}
	if status != 0 {
		return status, nil
	}

	if err := p.snapshotMBInfoLocked(candidate); err != nil {
		return 0, p.stop(err)
	}
	return 0, nil
}

func (p *Process) freeMBCandidateLocked(candidate *native32.Allocation) error {
	current, err := p.mbCurrent.Read32LE(0)
	if err != nil {
		return err
	}
	pointer, err := address(candidate)
	if err != nil {
		return err
	}
	if pointer != current {
		return p.free(pointer)
	}
	return nil
}

func (p *Process) produceMBGlobalsLocked(codepage uint32) (int32, error) {
	if codepage == 0 || codepage != uint32(p.origin.codePage.Info().CodePage) {
		return 0, ErrOriginUnsupported
	}
	var info winnls.Win32CPInfo
	result, err := p.origin.codePage.GetCPInfo(&info)
	if err != nil {
		return 0, err
	}
	if result.Value != 1 {
		selection, err := p.mbGlobals.Read32LE(mbSelection)
		if err != nil {
			return 0, err
		}
		if selection != 0 {
			return 0, ErrOriginUnsupported
		}
		return -1, nil
	}
	if info.MaxCharSize != 1 {
		return 0, ErrOriginUnsupported
	}
	for at := 0; at < 256; at += 4 {
		if err := write32(p.mbGlobals, mbClass+at, 0); err != nil {
			return 0, err
		}
	}
	if err := p.mbGlobals.WriteAt(mbClass+256, []byte{0}); err != nil {
		return 0, err
	}
	for _, field := range []struct {
		offset int
		value  uint32
	}{{mbCodePage, codepage}, {mbLocale, 0}, {mbIsMultibyte, 0},
		{mbExtra, 0}, {mbExtra + 4, 0}, {mbExtra + 8, 0}} {
		if err := write32(p.mbGlobals, field.offset, field.value); err != nil {
			return 0, err
		}
	}
	if err := p.postmapMBLocked(); err != nil {
		return 0, err
	}
	return 0, nil
}

func (p *Process) snapshotMBInfoLocked(next *native32.Allocation) error {
	if err := write32(next, 0, 0); err != nil {
		return err
	}
	for _, field := range []struct{ from, to int }{
		{mbCodePage, 4}, {mbIsMultibyte, 8}, {mbLocale, 12},
	} {
		v, err := p.mbGlobals.Read32LE(field.from)
		if err != nil {
			return err
		}
		if err := write32(next, field.to, v); err != nil {
			return err
		}
	}
	for i := 0; i < 5; i++ {
		var word [2]byte
		if err := p.mbGlobals.ReadAt(mbExtra+2*i, word[:]); err != nil {
			return err
		}
		if err := next.WriteAt(0x10+2*i, word[:]); err != nil {
			return err
		}
	}
	for _, table := range []struct{ from, to, size int }{
		{mbClass, 0x1c, 257}, {mbCase, 0x11d, 256},
	} {
		for i := 0; i < table.size; i++ {
			var value [1]byte
			if err := p.mbGlobals.ReadAt(table.from+i, value[:]); err != nil {
				return err
			}
			if err := next.WriteAt(table.to+i, value[:]); err != nil {
				return err
			}
		}
	}

	return p.publishMBInfo(next)
}

type mbTypeOutput struct {
	value [256]uint16
	known int
}

type mbMapOutput struct {
	value [256]byte
	known int
}

func (p *Process) postmapMBLocked() error {
	codepage, err := p.mbGlobals.Read32LE(mbCodePage)
	if err != nil {
		return err
	}
	if codepage != uint32(p.origin.codePage.Info().CodePage) || codepage == 0 {
		return ErrOriginUnsupported
	}
	var info winnls.Win32CPInfo
	result, err := p.origin.codePage.GetCPInfo(&info)
	if err != nil {
		return err
	}
	if result.Value != 1 {
		return p.asciiMBPostmapLocked()
	}
	var input [256]byte
	for i := range input {
		input[i] = byte(i)
	}
	input[0] = 0x20
	for i := 0; i < len(info.LeadByte); i += 2 {
		lo, hi := int(info.LeadByte[i]), int(info.LeadByte[i+1])
		if lo == 0 {
			break
		}
		for b := lo; b <= hi; b++ {
			input[b] = 0x20
		}
	}
	types, err := p.mbGetTypesLocked(input[:])
	if err != nil {
		return err
	}
	lower, err := p.mbMapLocked(winnls.LCMapLowercase, input[:])
	if err != nil {
		return err
	}
	upper, err := p.mbMapLocked(winnls.LCMapUppercase, input[:])
	if err != nil {
		return err
	}

	for i := 0; i < 256; i++ {
		if i >= types.known {
			return fmt.Errorf("%w: 155A type output[%d]", native32.ErrUnknown, i)
		}
		var mask byte
		var mapped *mbMapOutput
		if types.value[i]&1 != 0 {
			mask, mapped = 0x10, &lower
		} else if types.value[i]&2 != 0 {
			mask, mapped = 0x20, &upper
		}
		if mapped == nil {
			if err := p.mbGlobals.WriteAt(mbCase+i, []byte{0}); err != nil {
				return err
			}
			continue
		}
		var classification [1]byte
		if err := p.mbGlobals.ReadAt(mbClass+1+i, classification[:]); err != nil {
			return err
		}
		classification[0] |= mask
		if err := p.mbGlobals.WriteAt(mbClass+1+i, classification[:]); err != nil {
			return err
		}
		if i >= mapped.known {
			return fmt.Errorf("%w: 155A case output[%d]", native32.ErrUnknown, i)
		}
		if err := p.mbGlobals.WriteAt(mbCase+i, mapped.value[i:i+1]); err != nil {
			return err
		}
	}
	return nil
}

func (p *Process) asciiMBPostmapLocked() error {
	for i := 0; i < 256; i++ {
		var mask, mapped byte
		if i >= 'A' && i <= 'Z' {
			mask, mapped = 0x10, byte(i+0x20)
		} else if i >= 'a' && i <= 'z' {
			mask, mapped = 0x20, byte(i-0x20)
		}
		if mask != 0 {
			var classification [1]byte
			if err := p.mbGlobals.ReadAt(mbClass+1+i, classification[:]); err != nil {
				return err
			}
			classification[0] |= mask
			if err := p.mbGlobals.WriteAt(mbClass+1+i, classification[:]); err != nil {
				return err
			}
		}
		if err := p.mbGlobals.WriteAt(mbCase+i, []byte{mapped}); err != nil {
			return err
		}
	}
	return nil
}

func (p *Process) wideAPISelectionLocked(cacheOffset int, probe func() (winnls.Win32Result, error)) (bool, error) {
	cache, err := p.mbGlobals.Read32LE(cacheOffset)
	if err != nil {
		return false, err
	}
	if cache == 0 {
		result, err := probe()
		if err != nil {
			return false, err
		}
		if result.Value != 0 {
			cache = 1
		} else {
			if !result.LastErrorSet {
				return false, fmt.Errorf("%w: W-probe GetLastError", native32.ErrUnknown)
			}
			if result.LastError == 0x78 {
				cache = 2
			}
		}
		if cache != 0 {
			if err := write32(p.mbGlobals, cacheOffset, cache); err != nil {
				return false, err
			}
		}
	}
	switch cache {
	case 1:
		return true, nil
	case 0, 2:
		return false, ErrOriginUnsupported
	default:
		return false, nil
	}
}

func (p *Process) mbGetTypesLocked(input []byte) (mbTypeOutput, error) {
	var out mbTypeOutput
	wide, err := p.wideAPISelectionLocked(mbTypeCache, func() (winnls.Win32Result, error) {
		var probe [1]uint16
		return p.origin.sort.GetStringTypeW(winnls.CType1, []uint16{0}, 1, probe[:])
	})
	if err != nil || !wide {
		return out, err
	}
	query, err := p.origin.codePage.MultiByteToWideChar(winnls.MBPrecomposed, input, int32(len(input)), nil, 0)
	if err != nil || query.Value == 0 {
		return out, err
	}
	temporary := make([]uint16, int(query.Value))
	filled, err := p.origin.codePage.MultiByteToWideChar(winnls.MBPrecomposed, input, int32(len(input)), temporary, query.Value)
	if err != nil || filled.Value == 0 {
		return out, err
	}
	result, err := p.origin.sort.GetStringTypeW(winnls.CType1, temporary, filled.Value, out.value[:])
	if err != nil {
		return out, err
	}
	if result.Value != 0 {
		out.known = int(filled.Value)
	}
	return out, nil
}

func (p *Process) mbMapLocked(flags uint32, input []byte) (mbMapOutput, error) {
	var out mbMapOutput
	wide, err := p.wideAPISelectionLocked(mbMapCache, func() (winnls.Win32Result, error) {
		return p.origin.sort.LCMapStringW(0, winnls.LCMapLowercase, []uint16{0}, 1, nil, 0)
	})
	if err != nil || !wide {
		return out, err
	}

	for i, ch := range input {
		if ch == 0 {
			input = input[:i]
			break
		}
	}
	query, err := p.origin.codePage.MultiByteToWideChar(winnls.MBPrecomposed, input, int32(len(input)), nil, 0)
	if err != nil || query.Value == 0 {
		return out, err
	}
	temporary := make([]uint16, int(query.Value))
	filled, err := p.origin.codePage.MultiByteToWideChar(winnls.MBPrecomposed, input, int32(len(input)), temporary, query.Value)
	if err != nil || filled.Value == 0 {
		return out, err
	}
	locale, err := p.mbGlobals.Read32LE(mbLocale)
	if err != nil {
		return out, err
	}
	mappedSize, err := p.origin.sort.LCMapStringW(locale, flags, temporary, filled.Value, nil, 0)
	if err != nil || mappedSize.Value == 0 {
		return out, err
	}
	mapped := make([]uint16, int(mappedSize.Value))
	mappedResult, err := p.origin.sort.LCMapStringW(locale, flags, temporary, filled.Value, mapped, mappedSize.Value)
	if err != nil || mappedResult.Value == 0 {

		return out, err
	}
	result, err := p.origin.codePage.WideCharToMultiByte(0, mapped, mappedSize.Value, out.value[:], int32(len(out.value)))
	if err != nil {
		return out, err
	}
	if result.Value != 0 {
		out.known = int(result.Value)
	}
	return out, nil
}
