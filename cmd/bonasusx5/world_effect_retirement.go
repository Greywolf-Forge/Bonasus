//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (b *worldLink) RetireCurrentEffect(effect nap.CurrentEffectReference) error {
	if b == nil || effect.IsNull() {
		return errors.New("effect retirement lacks its current transport or physical object")
	}
	request := geometryRequest{operation: retireEffectGeometry, effect: effect, reply: make(chan geometryReply, 1)}

	return b.retirementGeometryRequest(request).err
}
