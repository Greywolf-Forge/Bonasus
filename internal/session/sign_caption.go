//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"slices"

	"bonasusx5/internal/nap"
)

type signCaptionFormat func(raw []uint16) ([]uint16, error)

func (r *mapSignRecord) formatSignCaption(raw []uint16, format signCaptionFormat) ([]uint16, error) {
	if r == nil || r.physical.retiring || r.physical.retired {
		return nil, errors.New("Sign caption lost its physical allocation")
	}
	if r.physical.failure != nil {
		return nil, r.physical.failure
	}
	value := r.value
	value.Caption = raw
	r.value = committedSign(value)
	r.physical.initialized = true

	input := slices.Clone(raw)
	if format == nil {
		return nil, r.physical.failed(&nap.UnsupportedCurrent{
			Operation: "map sign: missing UTF-16 formatter",
		})
	}
	formatted, err := format(input)
	if err != nil {
		return nil, r.physical.failed(err)
	}
	return signCaptionCString(formatted), nil
}
