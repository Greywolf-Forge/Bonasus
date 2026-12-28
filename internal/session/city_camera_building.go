//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (c *cityEntityRuntime) cameraBuildingPoint(building int32) ([3]float32, bool, error) {
	var zero [3]float32
	if c == nil || c.binding == nil || c.binding.cityCurrent != c ||
		c.binding.Kind != CityEntity || c.identity == 0 {
		return zero, false, &nap.UnsupportedCurrent{Operation: "city camera target lacks a city type"}
	}
	if c.failure != nil {
		return zero, false, c.failure
	}
	if !c.constructed || c.retired || c.terminalEntered || building < 0 {
		return zero, false, errors.New("City building query reached an unavailable owner or invalid branch")
	}
	layout := c.layout
	if layout == nil {
		return zero, false, nil
	}
	if layout.failure != nil {
		return zero, false, layout.failure
	}
	if !layout.entered || !layout.ready || layout.terminalStarted ||
		layout.baseClearEntered || layout.sdkCity != c.binding.sdk || layout.instances == nil {
		return zero, false, errors.New("City building query lacks its live constructed instance owner")
	}
	instances, err := layout.instances.EnumerateInstances()
	if err != nil {
		return zero, false, err
	}

	var selected *lsystem.Instance
	for _, instance := range instances {
		if instance.Applied && instance.Application[2] == uint32(building) {
			selected = instance
			break
		}
	}
	if selected == nil {
		return zero, false, nil
	}
	if selected.Owner != layout.instances || layout.library == nil || layout.library.definition == nil {
		return zero, false, errors.New("City building point lost its selected instance frame owner")
	}
	point, err := lsystem.CityBuildingPoint(selected.Transform.Translation, layout.pose.World, layout.library.definition.Geometry.Precision)
	return point, err == nil, err
}
