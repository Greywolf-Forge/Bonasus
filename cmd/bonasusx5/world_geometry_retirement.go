//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/nap"
)

var _ nap.GeometryDrawRetirementBackend = (*worldLink)(nil)
var _ nap.GeometryDataRetirementBackend = (*worldLink)(nil)
var _ nap.ParticleDataRetirementBackend = (*worldLink)(nil)

func (b *worldLink) RetireGeometryData(data *nap.CurrentGeometryData) error {
	if b == nil || data == nil {
		return errors.New("GeometryData retirement lacks its current transport or physical allocation")
	}
	request := geometryRequest{operation: retireGeometryData, data: data, reply: make(chan geometryReply, 1)}
	return b.retirementGeometryRequest(request).err
}

func (b *worldLink) RetireParticleData(data nap.CurrentParticleDataReference) error {
	if b == nil || data.IsNull() {
		return errors.New("ParticleData retirement lacks its current transport or physical allocation")
	}
	request := geometryRequest{operation: retireParticleGeometryData, particleData: data, reply: make(chan geometryReply, 1)}
	return b.retirementGeometryRequest(request).err
}

func (b *worldLink) RetireCurrentGeometryDraw(draw nap.CurrentGeometryDrawBorrow) error {
	if b == nil {
		return errors.New("Geometry draw retirement lacks its current transport")
	}
	request := geometryRequest{operation: retireCurrentGeometryDraw, geometryDraw: draw,
		drawTail: b.unitCurrentTail.Load(), reply: make(chan geometryReply, 1)}
	return b.retirementGeometryRequest(request).err
}

func (c *unitCurrentCommit) withdrawGeometry(draw nap.CurrentGeometryDrawBorrow) {
	if c.withdrawn || c.value == nil {
		return
	}
	if c.geometry == nil {
		c.geometry = c.value.PacketGeometry()
	}
	if _, used := c.geometry[draw]; used {
		c.withdrawn = true
		c.geometry = nil
	}
}
