// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
)

type PlotRiversideSource struct {
	PlotSize                func() (float32, error)
	Crossing                func(direction int) (bool, error)
	NeighborSameImprovement func(direction int) (bool, error)
	Clockwise               func(direction int) (bool, error)
}

func (s *PlotCurrentBuilder) placeRiverside(wrapper int, source *PlotRiversideSource) (int, error) {
	if source.PlotSize == nil {
		return 0, errors.New("Plot Riverside lacks its reached PLOT_SIZE getter")
	}
	size, err := source.PlotSize()
	if err != nil {
		return 0, err
	}
	half := float32(size * .5)
	directions := [4]int{4, 6, 0, 2}
	crossing := func(direction int) (bool, error) {
		if source.Crossing == nil {
			return false, errors.New("Plot Riverside lacks its reached crossing getter")
		}
		return source.Crossing(direction)
	}
	selected := -1
	for index, direction := range directions {
		crosses, err := crossing(direction)
		if err != nil {
			return 0, err
		}
		if !crosses {
			continue
		}
		if source.NeighborSameImprovement == nil {
			return 0, errors.New("Plot Riverside lacks its reached neighbor getter")
		}
		same, err := source.NeighborSameImprovement(direction)
		if err != nil {
			return 0, err
		}
		if !same {
			selected = index
			break
		}
	}
	if selected < 0 {

		for index, direction := range directions {
			crosses, err := crossing(direction)
			if err != nil {
				return 0, err
			}
			if crosses {
				selected = index
				break
			}
		}
	}
	if selected < 0 {
		return 3, nil
	}

	degrees := [4]float32{90, 180, 270, 0}
	radians := float32(float64(degrees[selected]) * math.Float64frombits(0x3f91df46a2529d39))
	rotation := lsystem.RadiansZRotation(radians)
	local, err := s.tree.Local(wrapper)
	if err != nil {
		return 0, err
	}
	local.Rotation = lsystem.MultiplyInstanceRotations(rotation, local.Rotation, lsystem.DefinitionPrecision24)
	offset := [4][3]float32{{0, -half, 0}, {-half, 0, 0}, {0, half, 0}, {half, 0, 0}}
	for component := range local.Translation {
		local.Translation[component] = float32(local.Translation[component] + offset[selected][component])
	}
	local.Scale = float32(math.Abs(float64(local.Scale)))
	if err := s.tree.SetLocal(wrapper, local); err != nil {
		return 0, err
	}
	if source.Clockwise == nil {
		return 0, errors.New("Plot Riverside lacks its reached flow getter")
	}
	clockwise, err := source.Clockwise(directions[selected])
	if err != nil {
		return 0, err
	}
	if clockwise {
		return 5, nil
	}
	return 3, nil
}
