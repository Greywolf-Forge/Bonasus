//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

func citySpatialRadius(readPlotSize func() (float32, error)) (float32, error) {
	if readPlotSize == nil {
		return 0, errors.New("City vA8 lacks its reached PLOT_SIZE getter")
	}
	size, err := readPlotSize()
	if err != nil {
		return 0, err
	}
	return float32(pc24.Mul(float64(size), float64(math.Float32frombits(0x3f4ccccd)))), nil
}

func (c *cityEntityRuntime) spatialLocal() (lsystem.DefinitionTransform, error) {
	root, err := c.model.borrowRoot()
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	return entitySpatialLocal(c.model.tree, root, nil)
}

func (c *cityEntityRuntime) spatialCenter() ([3]float32, error) {
	local, err := c.spatialLocal()
	return local.Translation, err
}

func (h *services) registerCityEntity(p gamecore.Provider, c *cityEntityRuntime, mask uint32) error {
	if h == nil || c == nil || c.binding == nil || c.binding.cityCurrent != c ||
		!c.constructed || c.retired || c.model.tree == nil {
		return errors.New("City registration lost its physical owner")
	}
	if c.failure != nil {
		return c.failure
	}
	b := c.binding
	entry, err := newEntitySpatialDescriptor(b, &b.unitFields)
	if err != nil {
		return c.fail(err)
	}
	b.unitSpatialHost, b.unitSpatial = h, entry
	root, err := c.model.borrowRoot()
	if err != nil {
		return c.fail(err)
	}
	if err := initializeEntitySpatialDescriptorWithLocal(c.model.tree, root, &b.unitFields,
		func() (float32, error) { return detailFloat(p, "EFFECT_DEFAULT_SIZE") },
		func() (float32, error) {
			return citySpatialRadius(func() (float32, error) { return h.cityPlotSizeNow(p) })
		},
		c.spatialCenter, c.spatialLocal); err != nil {
		return c.fail(err)
	}
	b.unitTimeOrdinal, b.unitSpatialOwner, err = h.registerEngineEntity(entry, mask)
	if err != nil {
		return c.fail(err)
	}
	return nil
}
