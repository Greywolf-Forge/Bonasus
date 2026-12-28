package lsystem

import (
	"fmt"
	"math"
)

type CityGoalProductionChild struct {
	Definition int
	Dimensions DefinitionDimensions
}

func EvaluateCityGoalProductionPriority(goalDefinition int, goalDimensions DefinitionDimensions, key float32, children []CityGoalProductionChild, random func(uint16) uint16, p DefinitionPrecision) (float32, error) {
	if !p.valid() || goalDefinition < 0 || !finiteRegion(key) {
		return 0, fmt.Errorf("admitted City goal score inputs required")
	}
	validDimensions := func(d DefinitionDimensions) bool {
		return d.Width >= 0 && d.Height >= 0 && finiteRegion(d.Width) && finiteRegion(d.Height)
	}
	if !validDimensions(goalDimensions) {
		return 0, fmt.Errorf("admitted City goal dimensions required")
	}
	sum, larger := float64(0), float32(0)
	for _, child := range children {
		if child.Definition < 0 || !validDimensions(child.Dimensions) {
			return 0, fmt.Errorf("admitted City goal child required")
		}
		area := float32(p.mul(float64(goalDimensions.Height), float64(goalDimensions.Width)))
		childArea := float32(p.mul(float64(child.Dimensions.Height), float64(child.Dimensions.Width)))
		if child.Definition == goalDefinition || area == childArea {
			sum = p.add(sum, float64(key))
		} else if area < childArea {
			larger = float32(p.mul(float64(key), .5))
		}
	}
	stored := float32(sum)
	draw := random(^uint16(0))
	fraction := p.mul(float64(draw), float64(math.Float32frombits(0x37800080)))
	jitter := p.mul(fraction, float64(math.Float32frombits(0x3a83126f)))
	value := float32(p.add(jitter, p.add(float64(larger), float64(stored))))
	return value, nil
}

func EvaluateCityGoalExplore(input InstanceFootprintInput, goal DefinitionDimensions, attributes []AttributePayload, p DefinitionPrecision) (bool, error) {
	matches := func(angle float32) (bool, error) {
		for _, a := range attributes {
			switch a.Class {
			case "Rotation":
				if a.Rotation == nil {
					return false, fmt.Errorf("missing City goal Rotation payload")
				}
				pass, err := a.Rotation.MatchesAtPrecision(angle, math.Float32frombits(0x3dcccccd), p)
				if err != nil || !pass {
					return pass, err
				}
			case "Era", "ArtStyle", "Scalar", "ScalarList":

			default:
				return false, fmt.Errorf("unadmitted compiled City goal attribute %q", a.Class)
			}
		}
		return true, nil
	}
	zero, err := matches(0)
	if err != nil {
		return false, err
	}
	ninety, err := matches(90)
	if err != nil {
		return false, err
	}
	dimensions, err := InstanceFootprintDimensions(input, p)
	if err != nil {
		return false, err
	}
	if goal.Width < 0 || goal.Height < 0 || !finiteRegion(goal.Width) || !finiteRegion(goal.Height) {
		return false, fmt.Errorf("admitted City goal fit dimensions required")
	}
	direct := goal.Width <= dimensions.Width && goal.Height <= dimensions.Height
	swapped := goal.Width <= dimensions.Height && goal.Height <= dimensions.Width
	if zero && !ninety {
		return direct, nil
	}
	if !zero && ninety {
		return swapped, nil
	}
	return direct || swapped, nil
}

func EvaluateCityGoalProductionApplication(attributes []AttributePayload, context CityContext) (bool, error) {
	return cityDefinitionAllowed(attributes, context, true)
}
