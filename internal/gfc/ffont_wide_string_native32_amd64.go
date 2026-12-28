// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/fstring"
)

func (p *ffontProcess) requireWideStrings() (*fstring.WideOwner, error) {
	if p == nil || p.issuer == nil {
		return nil, errors.New("FFont wide FString has no actual process")
	}
	if p.wideStringOwnerEntered {
		if p.wideStringOwner == nil && p.wideStringOwnerError == nil {
			return nil, errors.New("FFont wide FString initialization is already active")
		}
		return p.wideStringOwner, p.wideStringOwnerError
	}
	p.wideStringOwnerEntered = true
	p.wideStringOwner, p.wideStringOwnerError = fstring.NewNativeWideOwner()
	return p.wideStringOwner, p.wideStringOwnerError
}
