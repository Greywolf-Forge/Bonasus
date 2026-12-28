//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func (b *cityBillboardRuntime) currentBillboardSpatial() (*services, gamecore.Provider, error) {
	client := activeClient.Load()
	if client == nil || client.host == nil {
		return nil, gamecore.Provider{}, errors.New("Billboard spatial query lacks its actual Host")
	}
	h := client.host
	if err := Check(client.provider); err != nil {
		return h, client.provider, err
	}
	if err := h.checkBillboardOwner(b); err != nil {
		return h, client.provider, err
	}
	if b.terminalPhase != 0 {
		return h, client.provider, errors.New("Billboard spatial query reached its stopped terminal")
	}
	if b.failure != nil {
		return h, client.provider, b.failure
	}
	parent := h.entities.byHolder[h.entities.bySDK[b.sdkCity]]
	if parent.unitSpatialHost != h {
		return h, client.provider, errors.New("Billboard parent belongs to another spatial Host")
	}
	if _, err := currentUnitSpatialOwner(h, b.spatialOwner); err != nil {
		return h, client.provider, err
	}
	return h, client.provider, nil
}

func billboardSpatialError(b *cityBillboardRuntime, phase string, err error) error {
	if err == nil {
		return nil
	}
	if b != nil {
		err = b.fail(err)
	}
	return &cityFrameFailure{phase: "Billboard " + phase, cause: err}
}

func (b *cityBillboardRuntime) SpatialVisible() (bool, error) {
	h, _, err := b.currentBillboardSpatial()
	if err != nil {
		return false, billboardSpatialError(b, "v9C owner", err)
	}
	visible, err := evaluateCityBillboardSpatialVisible(
		func() (byte, error) { return h.cityGlobeByte("128") },
		func() uint32 { return uint32(h.render.mask) })
	return visible, billboardSpatialError(b, "v9C visibility", err)
}

func (b *cityBillboardRuntime) SpatialReady() (bool, error) {
	h, p, err := b.currentBillboardSpatial()
	if err != nil {
		return false, billboardSpatialError(b, "v54 owner", err)
	}
	ready, err := evaluateCityBillboardSpatialReady(cityBillboardSpatialCalls{host: h, provider: p, billboard: b})
	return ready, billboardSpatialError(b, "v54 readiness", err)
}

type cityBillboardSpatialCalls struct {
	host      *services
	provider  gamecore.Provider
	billboard *cityBillboardRuntime
}

func (q cityBillboardSpatialCalls) revealed() (bool, error) {
	return q.host.cityBillboardSpatialRevealed(q.provider, q.billboard)
}
func (q cityBillboardSpatialCalls) detailMode() (uint32, error) {
	return q.host.currentDetailMode()
}
func (q cityBillboardSpatialCalls) visitDetail() error {
	_, err := q.host.borrowCurrentDetailManager()
	return err
}
func (q cityBillboardSpatialCalls) globeF4() (byte, error) {
	return q.host.cityGlobeByte("F4")
}
func (q cityBillboardSpatialCalls) commonReady() (bool, error) {
	return unitSpatialReady(&q.billboard.fields, q.host.readSpatialVisibilityDD)
}
