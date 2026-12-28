//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (b *worldLink) RetireCurrentMaterial(material *nap.NIFMaterialPropertyRaw) error {
	if b == nil || material == nil {
		return errors.New("material retirement lacks its current transport or physical payload")
	}
	request := geometryRequest{operation: retireMaterialGeometry, material: material, reply: make(chan geometryReply, 1)}

	return b.retirementGeometryRequest(request).err
}
