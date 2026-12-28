//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func (h *services) cityDetailOwnerNow() (*detailManager, error) {
	if h == nil || !h.unitFrame.initialized {
		return nil, errors.New("City reached Detail before application construction")
	}
	manager := h.unitFrame.detailManager
	if _, err := manager.currentMode(); err != nil {
		return nil, err
	}
	return manager, nil
}

func (h *services) constructCityEntity(b *entityBinding, identity uintptr) error {
	if h == nil || b == nil || b.Kind != CityEntity || b.cityCurrent != nil {
		return errors.New("City Create lacks a fresh physical entity binding")
	}
	c := &cityEntityRuntime{binding: b, identity: identity}
	b.cityCurrent = c
	provider := func() (gamecore.Provider, error) {
		live := activeClient.Load()
		if live == nil || live.host != h {
			return gamecore.Provider{}, errors.New("City callback outside its SDK host")
		}
		return live.provider, nil
	}
	return c.construct(h.cityDetailOwnerNow, func() error {
		p, err := provider()
		if err != nil {
			return c.fail(err)
		}
		return c.reload(func(city uintptr) error { return h.citySetLayoutDirty(p, city, true) })
	}, func(old, next uint32) error {
		p, err := provider()
		if err != nil {
			return c.fail(err)
		}
		return h.changeCityDetail(p, c, old, next)
	})
}

func (h *services) setupCurrentCityEntity(p gamecore.Provider, b *entityBinding) error {
	c := b.cityCurrent
	entered, err := c.beginSetup(
		func(city uintptr) error { return h.citySetupSDKPrelude(p, city) },
		func() (int32, error) { return h.cityFoundTimeNow(p) })
	if err != nil || !entered {
		return err
	}
	if h.graphicsAssets == nil {
		return c.fail(errors.New("City Setup has no canonical CurrentAssets"))
	}
	tree, err := h.graphicsAssets.NewPlotTree()
	if err != nil {
		return c.fail(err)
	}
	if err := c.model.initializeRoot(&b.entityModelMetadata, nap.CurrentModelMetadataCall{Tree: tree}); err != nil {
		return c.fail(err)
	}
	point, err := h.cityPlotPoint(p, b.sdk)
	if err != nil {
		return c.fail(err)
	}
	if err := h.positionCitySetup(c, [3]float32{point[0], point[1], 0}); err != nil {
		return c.fail(err)
	}
	if err := c.model.setImmediateScale(&b.unitFields, 1); err != nil {
		return c.fail(err)
	}

	c.pendingLayout = new(cityLSystemRuntime)
	if err := h.constructCityLSystem(p, b, tree, c.pendingLayout); err != nil {
		return c.fail(err)
	}
	c.layout, c.pendingLayout = c.pendingLayout, nil
	parent, err := c.model.borrowRoot()
	if err != nil {
		return c.fail(err)
	}
	childTree, child, err := c.layout.graph.node.Borrow().Resolve()
	if err != nil {
		return c.fail(err)
	}
	if childTree != tree {
		return c.fail(errors.New("City F8 belongs to another namespace"))
	}
	if err := tree.Attach(parent, child, false); err != nil {
		return c.fail(err)
	}

	group := tree.NewNode("")
	ref, err := tree.AVReference(group)
	if err != nil {
		return c.fail(err)
	}
	if err := c.group84.Set(ref); err != nil {
		return c.fail(err)
	}
	parent, err = c.model.borrowRoot()
	if err != nil {
		return c.fail(err)
	}
	if err := tree.Attach(parent, group, false); err != nil {
		return c.fail(err)
	}

	if err := h.setupCityBillboard(p, c); err != nil {
		return c.fail(err)
	}
	if err := c.prepareSetupRegistration(h.currentDetailMode, func(old, next uint32) error {
		return h.changeCityDetail(p, c, old, next)
	}); err != nil {
		return err
	}
	if err := h.registerCityEntity(p, c, 3); err != nil {
		return err
	}
	if err := c.model.releaseConstructorLocal(); err != nil {
		return c.fail(err)
	}
	c.setupComplete = true
	return nil
}

func (h *services) positionCitySetup(c *cityEntityRuntime, point [3]float32) error {
	b := c.binding
	return h.positionEntityModel(&c.model, &b.unitFields, &b.entityModelMetadata, b.unitSpatialOwner, b.unitSpatial, point)
}

func (h *services) positionEntityModel(model *cityModelRoot, fields *presentation.UnitEntityFields, metadata *entityModelMetadata, owner *presentation.EntitySpatialOwner, entry *presentation.EntitySpatialEntry, point [3]float32) error {
	root, err := model.borrowRoot()
	if err != nil {
		return err
	}

	if root < 0 {
		return nil
	}
	land, ok := h.landscape.(*terrain.Relief)
	if !ok || land == nil {
		return errors.New("City position has no physical Landscape")
	}
	point, err = cityModelGroundPoint(land, point)
	if err != nil {
		return err
	}

	root, err = model.borrowRoot()
	if err != nil {
		return err
	}
	local, err := model.tree.Local(root)
	if err != nil {
		return err
	}
	if local.Translation == point {
		return nil
	}
	local.Translation = point
	if err := model.tree.SetLocal(root, local); err != nil {
		return err
	}
	fields.Flags |= 2
	if err := relocateEntitySpatial(h, owner, entry, fields, point); err != nil {
		return err
	}
	if metadata.metadata.HasContourGeometry() {
		return &nap.UnsupportedCurrent{Operation: "city position requires contour projection"}
	}
	return nil
}

func cityModelGroundPoint(land *terrain.Relief, point [3]float32) ([3]float32, error) {
	water := land.WaterElevation()
	height, err := land.HeightAt(point, false)
	if err != nil {
		return [3]float32{}, err
	}
	if height < water {
		height = water
	}
	point[2] = float32(pc24.Add(float64(height), float64(point[2])))
	return point, nil
}
