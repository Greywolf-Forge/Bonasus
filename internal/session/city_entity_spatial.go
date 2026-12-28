//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

func (binding *entityBinding) currentCitySpatial() (*services, *cityEntityRuntime, error) {
	if binding == nil || binding.Kind != CityEntity || binding.cityCurrent == nil {
		return nil, nil, errors.New("City spatial callback lacks its physical City owner")
	}
	c, h := binding.cityCurrent, binding.unitSpatialHost
	if c.binding != binding || !c.constructed || c.retired || c.commonTerminalStep != 0 || h == nil {
		return h, c, errors.New("City spatial callback reached a retired, base-terminal or foreign owner")
	}
	if c.failure != nil {
		return h, c, c.failure
	}
	return h, c, nil
}

func (binding *entityBinding) citySpatialVisible() (bool, error) {
	h, c, err := binding.currentCitySpatial()
	if err != nil {
		return false, cityFrameError(c, "v9C visibility", err)
	}
	if _, err := currentUnitSpatialOwner(h, binding.unitSpatialOwner); err != nil {
		return false, cityFrameError(c, "v9C WORLD owner", err)
	}
	visible, err := evaluateCitySpatialVisible(
		func() (byte, error) { return h.cityGlobeByte("128") },
		func() uint32 { return uint32(h.render.mask) })
	return visible, cityFrameError(c, "v9C visibility", err)
}

func (binding *entityBinding) citySpatialReady() (bool, error) {
	h, c, err := binding.currentCitySpatial()
	if err != nil {
		return false, cityFrameError(c, "v54 readiness", err)
	}
	client := activeClient.Load()
	if client == nil || client.host != h {
		return false, cityFrameError(c, "v54 readiness", errors.New("City readiness outside its SDK host"))
	}
	ready, err := evaluateCitySpatialReady(citySpatialCalls{host: h, provider: client.provider, city: c})
	return ready, cityFrameError(c, "v54 readiness", err)
}

type citySpatialCalls struct {
	host     *services
	provider gamecore.Provider
	city     *cityEntityRuntime
}

func (q citySpatialCalls) revealed() (bool, error) {
	return q.host.citySpatialRevealed(q.provider, q.city)
}
func (q citySpatialCalls) horizontalExtent() (float32, error) {
	land, ok := q.host.landscape.(*terrain.Relief)
	if !ok || land == nil {
		return 0, errors.New("City visibility lacks its actual Landscape")
	}
	width, err := land.Info0RasterWidth()
	if err != nil {
		return 0, err
	}
	spacing := land.Info0RasterSpacing()[0]
	return citySpatialHorizontalExtent(width, spacing, land.PlotSize()), nil
}
func (q citySpatialCalls) visibilityAt(at float32) (float64, error) {
	return q.host.currentDetailAt(q.provider, "CITY_VISIBILITY", at)
}
func (q citySpatialCalls) detailMode() (uint32, error) { return q.host.currentDetailMode() }
func (q citySpatialCalls) globeF4() (byte, error)      { return q.host.cityGlobeByte("F4") }
func (q citySpatialCalls) commonReady() (bool, error) {
	return unitSpatialReady(&q.city.binding.unitFields, q.host.readSpatialVisibilityDD)
}

func (h *services) cityGlobeByte(field string) (byte, error) {
	globe, err := h.currentGlobeRenderer()
	if err != nil {
		return 0, err
	}
	if globe == nil {
		return 0, errors.New("City visibility reached NULL physical Engine+98")
	}
	switch field {
	case "128":
		return globe.PhysicalByte128()
	case "F4":
		return globe.PhysicalByteF4()
	default:
		return 0, errors.New("City visibility requested an unknown physical Globe byte")
	}
}
