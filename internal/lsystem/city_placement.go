package lsystem

import (
	"fmt"
)

type CityNodePlacementContext struct {
	OwnerTransform DefinitionTransform
	NodeWateriness float32
	WaterLevel     float32
	Precision      DefinitionPrecision
	TerrainHeight  func([3]float32) (float32, error)
	RegionAllows   func([2]float32) (bool, error)
}

func EvaluateCityNodeBlocked(input InstanceFootprintInput, ctx CityNodePlacementContext) (bool, error) {
	return nodeFootprintBlocked(input, ctx, true, true)
}

func nodeFootprintBlocked(input InstanceFootprintInput, ctx CityNodePlacementContext, water, region bool) (bool, error) {
	points, err := InstanceFootprintCorners(input, ctx.Precision)
	if err != nil {
		return false, err
	}
	if !finiteRegion(ctx.NodeWateriness) {
		return false, fmt.Errorf("unadmitted City node wateriness")
	}
	factor := float32(ctx.Precision.sub(1, float64(ctx.NodeWateriness)))
	for _, corner := range points {
		var local [3]float32
		for axis := range corner {
			center := input.Transform.Translation[axis]
			delta := float32(ctx.Precision.sub(float64(corner[axis]), float64(center)))
			scaled := float32(ctx.Precision.mul(float64(delta), float64(factor)))
			local[axis] = float32(ctx.Precision.add(float64(scaled), float64(center)))
		}
		world, err := cityPlacementWorldPoint(local, ctx.OwnerTransform, ctx.Precision)
		if err != nil {
			return false, err
		}
		if water {
			if !finiteRegion(ctx.WaterLevel) || ctx.TerrainHeight == nil {
				return false, fmt.Errorf("explicit admitted City water/terrain query required")
			}
			height, err := ctx.TerrainHeight(world)
			if err != nil {
				return false, err
			}
			if !finiteRegion(height) {
				return false, fmt.Errorf("unadmitted City terrain height")
			}
			if height < ctx.WaterLevel {
				return true, nil
			}
		}
		if !region {
			continue
		}
		if ctx.RegionAllows == nil {
			return false, fmt.Errorf("explicit City region query required")
		}
		allowed, err := ctx.RegionAllows([2]float32{world[0], world[1]})
		if err != nil {
			return false, err
		}
		if !allowed {
			return true, nil
		}
	}
	return false, nil
}

func cityPlacementWorldPoint(local [3]float32, owner DefinitionTransform, p DefinitionPrecision) ([3]float32, error) {
	for _, values := range [][]float32{local[:], owner.Rotation[:], owner.Translation[:], {owner.Scale}} {
		for _, v := range values {
			if !finiteRegion(v) {
				return [3]float32{}, fmt.Errorf("unadmitted City placement transform")
			}
		}
	}
	rotated := nativeRotateVector(owner.Rotation, local, p)

	return nativeScaleTranslateVector(rotated, owner.Scale, owner.Translation, [3]bool{false, false, true}, p), nil
}

func EvaluateCityProductionApplication(attributes []AttributePayload, context CityContext, parent DefinitionDimensions, children []DefinitionDimensions, maximumBlockedRatio float32, p DefinitionPrecision, blocked func(int) (bool, error)) (bool, error) {
	pass, err := cityDefinitionAllowed(attributes, context, false)
	if err != nil || !pass {
		return pass, err
	}
	if !finiteRegion(parent.Width) {
		return false, fmt.Errorf("unadmitted parent width")
	}
	if parent.Width > 2 {
		return true, nil
	}
	if !finiteRegion(parent.Height) {
		return false, fmt.Errorf("unadmitted parent height")
	}
	if parent.Height > 2 {
		return true, nil
	}
	if !p.valid() {
		return false, fmt.Errorf("explicit admitted City production precision required")
	}
	area := float32(p.mul(float64(parent.Height), float64(parent.Width)))
	badArea := float32(0)
	for index := range children {
		if blocked == nil {
			return false, fmt.Errorf("explicit City blocked-node query required")
		}
		bad, err := blocked(index)
		if err != nil {
			return false, err
		}
		if bad {
			dimensions := children[index]
			if !finiteRegion(dimensions.Width) || !finiteRegion(dimensions.Height) {
				return false, fmt.Errorf("unadmitted reached child area")
			}

			product := p.mul(float64(dimensions.Height), float64(dimensions.Width))
			badArea = float32(p.add(product, float64(badArea)))
		}
	}
	if !finiteRegion(maximumBlockedRatio) {
		return false, fmt.Errorf("unadmitted City production wateriness")
	}

	if badArea == 0 && area == 0 {
		return true, nil
	}
	return p.div(float64(badArea), float64(area)) <= float64(maximumBlockedRatio), nil
}

func CityProductionAllowed() bool               { return true }
func CityLayoutShouldStop(remaining int32) bool { return remaining <= 0 }
