// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/presentation"
)

func currentWaterSelectionPublication(publication *presentation.UnitFramePublication, height float32, viewer, team int) ([2]*presentation.WaterSelection, error) {
	var pair [2]*presentation.WaterSelection
	if publication == nil || publication.Frame.Incarnation == 0 || publication.Frame.Ordinal == 0 ||
		publication.Water == nil || publication.WaterSunDiffuse == nil {
		return pair, errors.New("full Water publication lacks its current frame, UV or Sun prefix")
	}
	if viewer < 0 || team < 0 || int(int32(viewer)) != viewer || int(int32(team)) != team {
		return pair, errors.New("full Water has no exact active viewer/team")
	}
	if _, _, err := currentWaterUVValues(*publication.Water); err != nil {
		return pair, err
	}
	for _, value := range *publication.WaterSunDiffuse {
		if !currentTextureFinite(float64(value)) {
			return pair, errors.New("full Water Sun observation is nonfinite")
		}
	}
	mirror, below, err := publication.Frame.Camera.WaterViews(height)
	if err != nil {
		return pair, err
	}
	pair = [2]*presentation.WaterSelection{publication.Reflection, publication.Refraction}
	for role, selected := range pair {
		expectedRole := fxcontract.CaptureReflection
		expectedView := mirror
		if role == 1 {
			expectedRole, expectedView = fxcontract.CaptureRefraction, below
		}
		if selected == nil || selected.Role != expectedRole ||
			selected.Incarnation != publication.Frame.Incarnation || selected.Ordinal != publication.Frame.Ordinal ||
			selected.Viewer != int32(viewer) || selected.Team != int32(team) || selected.View != expectedView {
			return [2]*presentation.WaterSelection{}, fmt.Errorf("Water %s selection differs from its actual publication, perspective or camera", expectedRole)
		}
		if len(selected.Images) == 0 {
			return [2]*presentation.WaterSelection{}, fmt.Errorf("Water %s selection has no reached landscape images", expectedRole)
		}

		for index, image := range selected.Images {
			base := image.Camera
			base.Eye[0], base.Eye[1] = expectedView.Camera.Eye[0], expectedView.Camera.Eye[1]
			if base != expectedView.Camera || image.Slot.X < -1 || image.Slot.X > 1 ||
				image.Slot.Y < -1 || image.Slot.Y > 1 {
				return [2]*presentation.WaterSelection{}, fmt.Errorf("Water %s image %d changed non-wrap camera operands", expectedRole, index)
			}
			if _, err := image.Camera.EntitySpatialPlanes(); err != nil {
				return [2]*presentation.WaterSelection{}, err
			}
			for prior := 0; prior < index; prior++ {
				if selected.Images[prior].Slot == image.Slot {
					return [2]*presentation.WaterSelection{}, errors.New("Water selection repeats a landscape image slot")
				}
			}
			for _, caster := range image.Casters {
				if caster.Serial == 0 {
					return [2]*presentation.WaterSelection{}, errors.New("Water caster has no physical identity")
				}
				switch caster.Kind {
				case presentation.WaterUnitSub:
					if caster.MemberOrdinal < 0 {
						return [2]*presentation.WaterSelection{}, errors.New("Water Unit Sub has no physical member ordinal")
					}
				case presentation.WaterPlotParent:
					if caster.MemberOrdinal != 0 {
						return [2]*presentation.WaterSelection{}, errors.New("Water Plot Parent carries a fabricated Unit member")
					}
				default:
					return [2]*presentation.WaterSelection{}, errors.New("Water selection contains an unknown caster kind")
				}
			}
		}
	}
	return pair, nil
}
