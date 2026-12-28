//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type cityEmbeddedMeter struct {
	bank     presentation.CurrentMeterBank
	physical *nap.CurrentMeterModel
}

func (m *cityEmbeddedMeter) construct(tree *nap.CurrentTree, width, height float32, count uint32) error {
	if m == nil || tree == nil || m.physical != nil {
		return errors.New("City meter lacks its fresh embedded allocation/CURRENT owner")
	}
	if err := m.bank.InitializeBank(width, height, count, 0, true); err != nil {
		return err
	}
	var err error
	m.physical, err = tree.NewMeterModel(func() (nap.NIFTriShapeDataRaw, lsystem.DefinitionTransform, error) {

		vertices, indices, err := m.bank.ConstructorGeometry()
		if err != nil {
			return nap.NIFTriShapeDataRaw{}, lsystem.DefinitionTransform{}, err
		}
		return meterGeometryStreams(vertices, indices, true, [3]float32{
			float32(pc24.Mul(float64(m.bank.Width), -.5)),
			float32(pc24.Mul(float64(m.bank.Height), -.5)), 0,
		})
	})
	return err
}

func (m *cityEmbeddedMeter) close() error {
	if m == nil || m.physical == nil {
		return errors.New("City meter terminal lacks its reached physical constructor")
	}
	if err := m.physical.Close(); err != nil {
		return err
	}
	return m.bank.ReleaseStorage()
}

func (h *services) setupCityBillboardMeters(p gamecore.Provider, b *cityBillboardRuntime) error {
	if h == nil || b == nil || !b.setupEntered || b.sdkCity == 0 || b.model.tree == nil {
		return errors.New("City meters lack their fresh reached Billboard caller")
	}
	if b.failure != nil {
		return b.failure
	}
	if b.meterColors != nil {
		return errors.New("City meter construction already entered")
	}
	count, err := h.cityMeterTypeCount(p)
	if err != nil {
		return b.fail(err)
	}
	if err = b.food.construct(b.model.tree, cityBillboardMeterWidth, cityBillboardMeterHeight, count); err != nil {
		return b.fail(err)
	}
	if err = b.food.bank.SetBackground([4]float32{}); err != nil {
		return b.fail(err)
	}
	if err = b.food.physical.SetVisible(false); err != nil {
		return b.fail(err)
	}
	b.meterColors, err = newCityMeterColors()
	if err != nil {
		return b.fail(err)
	}
	if err = h.fillCityMeterColors(p, b.sdkCity, b.meterColors, true); err != nil {
		return b.fail(err)
	}
	if err = b.meterColors.store(&b.food.bank); err != nil {
		return b.fail(err)
	}
	count, err = h.cityMeterTypeCount(p)
	if err != nil {
		return b.fail(err)
	}
	if err = b.production.construct(b.model.tree, cityBillboardMeterWidth, cityBillboardMeterHeight, count); err != nil {
		return b.fail(err)
	}
	if err = b.production.bank.SetBackground([4]float32{}); err != nil {
		return b.fail(err)
	}
	if err = b.production.physical.SetVisible(false); err != nil {
		return b.fail(err)
	}
	if err = h.fillCityMeterColors(p, b.sdkCity, b.meterColors, false); err != nil {
		return b.fail(err)
	}
	if err = b.meterColors.store(&b.production.bank); err != nil {
		return b.fail(err)
	}
	style, err := h.engineSettings.CityBarStyle()
	if err != nil {
		return b.fail(err)
	}
	if err = b.buildGeneratedDisplay(style.Model); err != nil {
		return err
	}
	return h.setupCityBillboardTexts(p, b, style)
}
