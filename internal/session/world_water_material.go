//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func (w *worldWater) selectMaterial(plan fxcontract.WaterPlan, appearance *terrain.WaterAppearance) error {
	if w == nil {
		return errors.New("no WORLD water for material selection")
	}
	if _, err := fxcontract.WaterSamplers(plan); err != nil {
		return err
	}
	if plan.Capability == fxcontract.WaterBTS319 {
		w.normal = nil
		return nil
	}
	if plan.Capability != fxcontract.WaterColonization || appearance == nil ||
		appearance.Normal == "" || appearance.Coast == "" || appearance.Environment == "" ||
		appearance.Grid == "" || !(appearance.Scale > 0) {
		return errors.New("missing inputs for projected water")
	}
	next := waterPlaneSample{scale: appearance.Scale, u: appearance.U, v: appearance.V}
	if _, err := waterRows(next, w.seconds, false); err != nil {
		return err
	}
	w.normal = &next
	return nil
}

func (w *worldWater) materialUV() (presentation.WaterUVObservation, error) {
	out := w.value
	if w.normal == nil {
		return out, nil
	}
	out.PlotUV = out.UV

	for i := range out.UV {
		rows, err := waterRows(*w.normal, w.seconds, i == 1)
		if err != nil {
			return presentation.WaterUVObservation{}, err
		}
		for j := range rows {
			rows[j][3], rows[j][2] = rows[j][2], 0
		}
		out.UV[i] = rows
	}

	return out, nil
}
