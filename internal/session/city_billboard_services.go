//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

func (h *services) setupCityBillboard(p gamecore.Provider, city *cityEntityRuntime) error {
	if h == nil || city == nil || city.binding == nil || city.binding.cityCurrent != city ||
		!city.setupEntered || city.billboard != nil || city.pendingBillboard != nil {
		return errors.New("City Billboard caller lacks its fresh physical parent")
	}
	city.pendingBillboard = new(cityBillboardRuntime)
	if err := city.pendingBillboard.construct(&h.cityBillboards); err != nil {
		return city.fail(err)
	}

	city.billboard, city.pendingBillboard = city.pendingBillboard, nil
	city.billboard.sdkCity = city.binding.sdk
	return h.setupCurrentCityBillboard(p, city.billboard, city.model.tree)
}

func (h *services) setupCurrentCityBillboard(p gamecore.Provider, b *cityBillboardRuntime, tree *nap.CurrentTree) error {
	entered, err := b.beginSetup()
	if err != nil || !entered {
		return err
	}
	if err = b.model.initializeRoot(&b.entityModelMetadata, nap.CurrentModelMetadataCall{Tree: tree}); err != nil {
		return b.fail(err)
	}
	land, ok := h.landscape.(*terrain.Relief)
	if !ok || land == nil {
		return b.fail(errors.New("Billboard position lacks its captured Landscape map"))
	}
	spacing := land.Info0RasterSpacing()
	point, err := b.capturePlotPoint(spacing,
		func() (float32, error) { return h.cityPlotPointY(p, b.sdkCity) },
		func() (float32, error) { return h.cityPlotPointX(p, b.sdkCity) })
	if err != nil {
		return err
	}
	if err = h.positionEntityModel(&b.model, &b.fields, &b.entityModelMetadata, b.spatialOwner, b.spatial, point); err != nil {
		return b.fail(err)
	}
	b.positionCall = nil
	if err = b.acquireArtwork(func() (string, error) {
		return h.currentInterfaceArtPath(p, "INTERFACE_CITY_BAR_MODEL")
	}, h.graphicsAssets); err != nil {
		return err
	}
	return h.setupCityBillboardMeters(p, b)
}

func (h *services) cityBillboardOrigin(plot [3]float32) ([3]float32, error) {
	land, ok := h.landscape.(*terrain.Relief)
	if !ok || land == nil {
		return [3]float32{}, errors.New("city billboard has no landscape for placement")
	}
	c := cityBillboardPositionCall{spacing: land.Info0RasterSpacing()}
	c.storeY(plot[1])
	c.storeX(plot[0])
	return cityModelGroundPoint(land, c.point)
}
