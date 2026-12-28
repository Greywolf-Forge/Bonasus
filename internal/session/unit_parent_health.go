// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func makeUnitParentHealth(tree *nap.CurrentTree, parent int, bar *presentation.UnitHealthBar) (*nap.CurrentHealthModel, error) {
	if tree == nil || parent < 0 || bar == nil {
		return nil, errors.New("Parent health constructor lacks its actual tree/data")
	}
	model, err := tree.NewHealthModel(func() (nap.NIFTriShapeDataRaw, lsystem.DefinitionTransform, error) {
		return unitParentHealthStreams(bar, true)
	})
	if err != nil {
		return model, err
	}
	return model, tree.Attach(parent, model.Root(), false)
}

func unitParentHealthStreams(bar *presentation.UnitHealthBar, constructor bool) (nap.NIFTriShapeDataRaw, lsystem.DefinitionTransform, error) {
	var data nap.NIFTriShapeDataRaw
	local := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
	if bar == nil || bar.Count <= 0 || int64(bar.Count) > (math.MaxUint16-4)/4 {
		return data, local, errors.New("Parent health geometry exceeds the physical uint16 stream")
	}
	vertices, indices := bar.CurrentGeometry(constructor)
	return meterGeometryStreams(vertices, indices, constructor, [3]float32{bar.Width * -.5, -5, 0})
}

func updateUnitParentHealthStreams(model *nap.CurrentHealthModel, bar *presentation.UnitHealthBar) error {
	if model == nil || bar == nil {
		return errors.New("Parent health update lacks its physical owner")
	}
	if !bar.Visible {
		return model.SetVisible(false)
	}
	data, local, err := unitParentHealthStreams(bar, false)
	if err != nil {
		return err
	}
	return model.UpdateStreams(data, local)
}
