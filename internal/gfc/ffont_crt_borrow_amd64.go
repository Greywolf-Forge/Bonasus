// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/nap"
)

func BindFFontMultibyteConversionState(assets *nap.CurrentAssets, borrow fstring.BorrowMultibyteConversionState) error {
	if assets == nil || borrow == nil {
		return errors.New("FFont CRT binding requires actual assets and a process borrower")
	}
	issuer, err := assets.SourceTexturePolicyOwner()
	if err != nil {
		return err
	}
	process := processForFFont(issuer)
	if process.borrowMultibyteConversionState != nil {
		return errors.New("FFont CRT process borrower is already bound")
	}
	process.borrowMultibyteConversionState = borrow
	return nil
}

func (p *ffontProcess) borrowCurrentMultibyteConversionState() (fstring.MultibyteConversionState, error) {
	if p == nil || p.borrowMultibyteConversionState == nil {
		return nil, fstring.ErrMultibyteStateUnbound
	}
	return p.borrowMultibyteConversionState()
}

func (f *FFont) borrowedWideStrings() (*fstring.WideOwner, error) {
	if f == nil || f.process == nil || f.process.issuer == nil {
		return nil, errors.New("FFont string call has no constructed process")
	}
	p := f.process
	if p.wideStringOwnerError != nil {
		return nil, p.wideStringOwnerError
	}
	if !p.wideStringOwnerEntered || p.wideStringOwner == nil {
		return nil, errors.New("FFont string call has no initialized common WideOwner")
	}
	return p.wideStringOwner, nil
}

func (f *FFont) NewNarrowStringCall(slot *fstring.WideSlot, source fstring.Allocation, byteOffset int) (*fstring.WideNarrowPointerCall, error) {
	owner, err := f.borrowedWideStrings()
	if err != nil {
		return nil, err
	}
	return owner.NarrowPointer(slot, source, byteOffset, f.process.borrowCurrentMultibyteConversionState), nil
}

func (f *FFont) NewWideStringRelease(data fstring.WideData) (*fstring.WideReleaseCall, error) {
	owner, err := f.borrowedWideStrings()
	if err != nil {
		return nil, err
	}
	return owner.Release(data), nil
}
