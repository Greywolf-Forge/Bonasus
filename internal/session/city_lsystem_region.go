//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
)

type cityRegionInputs struct {
	precision lsystem.DefinitionPrecision
	plotSize  func() (float32, error)
	cuts      func([2]float32, float32, uint32, *[]*lsystem.Circle) error
	swell     func() (float32, error)
}

func (c *cityLSystemRuntime) prepareRegion(in cityRegionInputs) (err error) {
	if c == nil {
		return errors.New("City Region preparation lacks its retained LSystem")
	}
	if c.failure != nil {
		return c.failure
	}
	if !c.ready || c.terminalStarted || c.baseClearEntered {
		return c.fail(errors.New("City Region preparation outside its live LSystem"))
	}
	defer func() {
		if err != nil {
			err = c.fail(err)
		}
	}()
	c.region.Clear()

	tree, node, err := c.graph.node.Borrow().Resolve()
	if err != nil {
		return err
	}
	if in.plotSize == nil {
		return errors.New("City Region reached unavailable SDK PLOT_SIZE")
	}
	plotSize, err := in.plotSize()
	if err != nil {
		return err
	}
	radius, err := lsystem.CityRegionQueryRadius(plotSize, in.precision)
	if err != nil {
		return err
	}
	world, err := tree.World(node)
	if err != nil {
		return err
	}
	if in.cuts == nil {
		return errors.New("City Region reached unavailable physical A4 query")
	}

	var records []*lsystem.Circle
	if err := in.cuts([2]float32{world.Translation[0], world.Translation[1]}, radius, 2, &records); err != nil {
		return err
	}
	for i := 0; i < len(records); i++ {
		record := records[i]
		if record == nil {
			return errors.New("City Region lost a borrowed cut record")
		}
		if err := c.region.AppendInput(record.Center, record.Radius); err != nil {
			return err
		}
	}
	records = nil

	if in.swell == nil {
		return errors.New("City Region reached unavailable REGIONQUERY_SWELL")
	}
	margin, err := in.swell()
	if err != nil {
		return err
	}
	return c.region.RebuildInputAt(margin, in.precision)
}

func (h *services) prepareCityLSystemRegion(p gamecore.Provider, b *entityBinding, c *cityLSystemRuntime, precision lsystem.DefinitionPrecision) error {
	if h == nil || b == nil || c == nil || b.Kind != CityEntity || b.sdk == 0 ||
		c.sdkCity != b.sdk || h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
		return errors.New("City Region preparation outside its actual SDK binding")
	}
	return c.prepareRegion(cityRegionInputs{
		precision: precision,
		plotSize:  func() (float32, error) { return h.cityPlotSizeNow(p) },
		cuts:      h.queryEntityModelCuts,
		swell: func() (float32, error) {
			fader, err := h.detailFader(p, "CITY_LAYOUT_REGIONQUERY_SWELL")
			if err != nil {
				return 0, err
			}
			keys, err := fader.keysNow()
			if err != nil {
				return 0, err
			}
			return keys[0].Value, nil
		},
	})
}
