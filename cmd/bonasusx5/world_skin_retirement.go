//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (b *worldLink) RetireCurrentSkin(skin nap.CurrentSkinReference) error {
	if b == nil || skin.IsNull() {
		return errors.New("Skin retirement lacks its current transport or physical payload")
	}
	request := geometryRequest{operation: retireSkinGeometry, skin: skin, reply: make(chan geometryReply, 1)}

	return b.retirementGeometryRequest(request).err
}

func (b *worldLink) RetireCurrentSkinPartition(partition nap.CurrentSkinPartitionReference) error {
	if b == nil || partition.IsNull() {
		return errors.New("SkinPartition retirement lacks its current transport or physical payload")
	}
	request := geometryRequest{operation: retireSkinPartitionGeometry, skinPartition: partition, reply: make(chan geometryReply, 1)}
	return b.retirementGeometryRequest(request).err
}
