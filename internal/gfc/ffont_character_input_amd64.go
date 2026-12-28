// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/native32"
)

type FFontCharacterInput struct {
	process  *ffontProcess
	data     fstring.WideData
	captured bool
}

const ffontDefaultCharacterImage = "\x21\x00\x22\x00\x23\x00\x24\x00\x25\x00\x26\x00\x27\x00\x28\x00\x29\x00\x2a\x00\x2b\x00\x2c\x00" +
	"\x2d\x00\x2e\x00\x2f\x00\x30\x00\x31\x00\x32\x00\x33\x00\x34\x00\x35\x00\x36\x00\x37\x00\x38\x00" +
	"\x39\x00\x3a\x00\x3b\x00\x3c\x00\x3d\x00\x3e\x00\x3f\x00\x40\x00\x41\x00\x42\x00\x43\x00\x44\x00" +
	"\x45\x00\x46\x00\x47\x00\x48\x00\x49\x00\x4a\x00\x4b\x00\x4c\x00\x4d\x00\x4e\x00\x4f\x00\x50\x00" +
	"\x51\x00\x52\x00\x53\x00\x54\x00\x55\x00\x56\x00\x57\x00\x58\x00\x59\x00\x5a\x00\x5b\x00\xd7\x00" +
	"\x5d\x00\x5e\x00\x5f\x00\x60\x00\x61\x00\x62\x00\x63\x00\x64\x00\x65\x00\x66\x00\x67\x00\x68\x00" +
	"\x69\x00\x6a\x00\x6b\x00\x6c\x00\x6d\x00\x6e\x00\x6f\x00\x70\x00\x71\x00\x72\x00\x73\x00\x74\x00" +
	"\x75\x00\x76\x00\x77\x00\x78\x00\x79\x00\x7a\x00\x7b\x00\x7d\x00\x7e\x00\x5c\x00\xdf\x00\xc0\x00" +
	"\xc1\x00\xc2\x00\xc3\x00\xc4\x00\xc5\x00\xc6\x00\xc7\x00\xc8\x00\xc9\x00\xca\x00\xcb\x00\xcc\x00" +
	"\xcd\x00\xce\x00\xcf\x00\xd0\x00\xd1\x00\xd2\x00\xd3\x00\xd4\x00\xd5\x00\xd6\x00\xd8\x00\xd9\x00" +
	"\xda\x00\xdb\x00\xdc\x00\xdd\x00\xde\x00\x78\x01\xdf\x00\xe0\x00\xe1\x00\xe2\x00\xe3\x00\xe4\x00" +
	"\xe5\x00\xe6\x00\xe7\x00\xe8\x00\xe9\x00\xea\x00\xeb\x00\xec\x00\xed\x00\xee\x00\xef\x00\xf0\x00" +
	"\xf1\x00\xf2\x00\xf3\x00\xf4\x00\xf5\x00\xf6\x00\xf7\x00\xf8\x00\xf9\x00\xfa\x00\xfb\x00\xfc\x00" +
	"\xfd\x00\xfe\x00\xff\x00\xbf\x00\xa1\x00\xab\x00\xbb\x00\xb0\x00\x60\x01\x52\x01\x7d\x01\x61\x01" +
	"\x53\x01\x7e\x01\x22\x21\xa9\x00\xae\x00\xac\x20\xa3\x00\xa2\x00\x1d\x20\x18\x20\x1c\x20\x26\x20" +
	"\x19\x20\x00\x00"

const ffontNumberCharacterImage = "\x31\x00\x32\x00\x33\x00\x34\x00\x35\x00\x36\x00\x37\x00\x38\x00\x39\x00\x30\x00\x00\x00"

type ffontCharacterInputs struct {
	allocations [2]fstring.Allocation
	current     [2]fstring.WideSlot
	ready       bool
	failure     error
}

func BindFFontCharacterInputs(assets *nap.CurrentAssets) error {
	issuer, err := assets.SourceTexturePolicyOwner()
	if err != nil {
		return err
	}
	return processForFFont(issuer).bindCharacterInputs(allocateFFontCharacterMemory)
}

func allocateFFontCharacterMemory(size int) (fstring.Allocation, error) {
	memory, err := native32.NewAllocation(size)
	if memory == nil {
		return nil, err
	}
	return memory, err
}

func (p *ffontProcess) bindCharacterInputs(allocate fstring.Allocate) error {
	if p == nil || p.issuer == nil {
		return errors.New("FFont character binding has no actual process")
	}
	if b := p.characterInputs; b != nil {
		if !b.ready && b.failure == nil {
			return errors.New("FFont character binding is already active")
		}
		return b.failure
	}
	b := &ffontCharacterInputs{}
	p.characterInputs = b
	stop := func(index int, phase string, err error) error {
		b.failure = fmt.Errorf("FFont character input %d %s: %w", index, phase, err)
		return b.failure
	}
	if allocate == nil {
		return stop(0, "binding", errors.New("missing native allocator"))
	}
	for i, image := range [...]string{ffontDefaultCharacterImage, ffontNumberCharacterImage} {
		memory, err := allocate(len(image))
		b.allocations[i] = memory
		if err != nil {
			return stop(i, "allocation", err)
		}
		if memory == nil {
			return stop(i, "allocation", errors.New("native allocator returned NULL"))
		}
		if err := memory.WriteAt(0, []byte(image)); err != nil {
			return stop(i, "initial image", err)
		}

		b.current[i].Data = fstring.BorrowWideData(memory, 0)
	}
	b.ready = true
	return nil
}

func BorrowFFontCharacterInput(assets *nap.CurrentAssets, which FFontCharacterIdentity) (FFontCharacterInput, error) {
	issuer, err := assets.SourceTexturePolicyOwner()
	if err != nil {
		return FFontCharacterInput{}, err
	}
	index := 0
	switch which {
	case FFontDefaultCharacters:
	case FFontNumberCharacters:
		index = 1
	default:
		return FFontCharacterInput{}, errors.New("FFont character input has no source cell")
	}
	ffontProcesses.Lock()
	p := ffontProcesses.byIssuer[issuer]
	ffontProcesses.Unlock()
	if p == nil || p.characterInputs == nil {
		return FFontCharacterInput{}, errors.New("FFont character inputs are not bound")
	}
	b := p.characterInputs
	if b.failure != nil {
		return FFontCharacterInput{}, b.failure
	}
	if !b.ready {
		return FFontCharacterInput{}, errors.New("FFont character input binding has not returned")
	}
	return FFontCharacterInput{process: p, data: b.current[index].Data, captured: true}, nil
}
