// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/native32"
)

func (p *ffontProcess) requireStrings() (*fstring.Owner, error) {
	if p == nil || p.issuer == nil {
		return nil, errors.New("FFont FString has no actual process")
	}
	if p.stringOwnerEntered {
		if p.stringOwner == nil && p.stringOwnerError == nil {
			return nil, errors.New("FFont FString initialization is already active")
		}
		return p.stringOwner, p.stringOwnerError
	}
	p.stringOwnerEntered = true
	p.stringOwner, p.stringOwnerError = fstring.NewNativeOwner()
	return p.stringOwner, p.stringOwnerError
}

type ffontGUIDFrame interface {
	Invoke() native32.GUIDInvocation
	Read16LE(int) (uint16, error)
	Read32LE(int) (uint32, error)
	Address32(int) (uint32, error)
	Release() error
}

func newNativeFFontGUIDFrame() (ffontGUIDFrame, error) {
	frame, err := native32.NewGUIDFrame()
	if frame == nil {
		return nil, err
	}
	return frame, err
}
