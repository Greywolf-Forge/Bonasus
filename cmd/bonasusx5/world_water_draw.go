//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/fxcontract"
)

func (w *worldObservation) projectedWater() bool {
	if w == nil || w.surface == nil {
		return false
	}
	m, ok := w.surface.WaterSource()
	return ok && m.Plan.Capability == fxcontract.WaterColonization
}

func (w *worldObservation) checkProjectedWater(tail *unitCurrentCommit) error {
	if !w.projectedWater() {
		return nil
	}
	if tail == nil || tail.world == nil || tail.world.surface == nil || tail.value == nil {
		return errors.New("projected water requires a completed WORLD publication")
	}
	f := &tail.value.Frame
	if f.Ordinal == 0 || f.Incarnation == 0 || f.Incarnation != w.unitIncarnation ||
		tail.world.unitIncarnation != w.unitIncarnation || tail.mark != w.unitMark {
		return errors.New("projected water has no matching Unit frame")
	}
	m, _ := w.surface.WaterSource()
	source, ok := tail.world.surface.WaterSource()
	if !ok || source.Plan != m.Plan || source.Appearance != m.Appearance {
		return errors.New("projected water publication belongs to another material")
	}

	if tail.value.Water == nil || tail.value.WaterSunDiffuse == nil {
		return errors.New("projected water lacks the accepted rows or Sun")
	}
	return nil
}
