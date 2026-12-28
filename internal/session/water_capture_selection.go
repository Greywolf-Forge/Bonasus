//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "plot_art.h"
*/
import "C"

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/presentation"
)

func (c unitSpatialPoseCalls) plotIsWater(plot uintptr) (bool, error) {
	if c.host == nil {
		return false, errors.New("water caster query outside its SDK owner")
	}
	scratch := c.host.takeUnitQuery()
	defer c.host.releaseUnitQuery(scratch)
	if C.x5_plot_is_water_v1(c.provider.Handle, c.provider.Base, C.uintptr_t(plot), &scratch.value.integer, &scratch.failure) == 0 {
		return false, errors.New(C.GoString(&scratch.failure.text[0]))
	}
	return scratch.value.integer != 0, Check(c.provider)
}

func waterUnitCaster(refract, hasPlot bool, water, fighting func() (bool, error)) (bool, error) {
	if !hasPlot {
		return false, nil
	}
	wet, err := water()
	if err != nil || !wet || !refract {
		return wet && err == nil, err
	}
	return fighting()
}

func waterPlotCaster(refract bool, state plotVisibleState, water func() (bool, error), bonus func(int) (bool, error)) (bool, error) {
	if !refract {
		if state.improvement == -1 {
			return false, nil
		}
		return water()
	}
	if state.bonus == -1 {
		return false, nil
	}
	if bonus == nil {
		return false, errors.New("visible bonus has no water capture art reader")
	}
	return bonus(int(state.bonus))
}

func (c unitSpatialPoseCalls) waterCaster(role string, m presentation.EntitySpatialModel, art *waterBonusProfile) (bool, error) {
	if role != fxcontract.CaptureReflection && role != fxcontract.CaptureRefraction {
		return false, fmt.Errorf("unknown water capture role %q", role)
	}
	refract := role == fxcontract.CaptureRefraction
	switch v := m.(type) {
	case *unitSubRuntime:
		if v == nil {
			return false, errors.New("nil water capture Unit Sub")
		}
		_, _, _, call, err := c.physical(v)
		if err != nil {
			return false, err
		}
		q, err := call.queries.currentPlot()
		if err != nil {
			return false, err
		}
		return waterUnitCaster(refract, q.plot != 0, func() (bool, error) {
			if err := q.check(); err != nil {
				return false, err
			}
			return c.plotIsWater(q.plot)
		}, func() (bool, error) { return projectedWaterTransmission(q.fighting, q.belowWater) })
	case *entityBinding:
		if v == nil {
			return false, errors.New("nil water capture entity")
		}
		if v.Kind != PlotParentEntity {
			return false, nil
		}
		parent, err := c.host.sourcePlotEntity(c.provider, v)
		if err != nil {
			return false, err
		}
		return waterPlotCaster(refract, parent.plotVisible,
			func() (bool, error) { return c.plotIsWater(parent.sdk) },
			func(id int) (bool, error) { return c.waterBonusCaster(art, id) })
	case *ordinaryEffectModel, *worldFlagRecord, *yieldSymbolOwner, *mapSignRecord:

		return false, nil
	default:
		return false, fmt.Errorf("unknown water capture candidate %T", m)
	}
}

func projectedWaterTransmission(fighting, belowWater func() (bool, error)) (bool, error) {
	active, err := fighting()
	if err != nil || active {
		return active, err
	}
	return belowWater()
}
