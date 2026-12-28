package lsystem

import (
	"fmt"
	"math"
)

func CityModelAnchor(instance [3]float32, owner DefinitionTransform, artTranslation [3]float32, p DefinitionPrecision) ([3]float32, error) {
	if !p.valid() {
		return [3]float32{}, fmt.Errorf("explicit admitted City model precision required")
	}
	for _, values := range [][]float32{instance[:2], owner.Rotation[:], owner.Translation[:], {owner.Scale}, artTranslation[:]} {
		for _, v := range values {
			if !finiteRegion(v) {
				return [3]float32{}, fmt.Errorf("unadmitted City model anchor input")
			}
		}
	}
	anchor := cityModelFramePoint([2]float32{instance[0], instance[1]}, owner, p)
	for axis := range anchor {
		anchor[axis] = float32(p.add(float64(artTranslation[axis]), float64(anchor[axis])))
	}
	return anchor, nil
}

func cityModelFramePoint(point [2]float32, frame DefinitionTransform, p DefinitionPrecision) [3]float32 {
	return InstancePoint(frame, [3]float32{point[0], point[1], 0}, p)
}

func CityModelScale(artScale, methodScale, buildingScale float32, p DefinitionPrecision) (float32, error) {
	return cityScaleProduct(artScale, methodScale, buildingScale, p)
}

func cityScaleProduct(artScale, methodScale, buildingScale float32, p DefinitionPrecision) (float32, error) {
	if !p.valid() || !finiteRegion(artScale) || !finiteRegion(methodScale) || !finiteRegion(buildingScale) {
		return 0, fmt.Errorf("unadmitted City model scale input/profile")
	}
	return float32(p.mul(p.mul(float64(artScale), float64(methodScale)), float64(buildingScale))), nil
}

type CityModelPlacementInput struct {
	OwnerRotation, ArtRefRotation [9]float32
	Anchor                        [3]float32
	PlotPoint                     [2]float32
	EffectiveScale                float32
}

func ComposeCityModelTransform(local DefinitionTransform, input CityModelPlacementInput, p DefinitionPrecision) (DefinitionTransform, error) {
	if !p.valid() {
		return DefinitionTransform{}, fmt.Errorf("explicit admitted City model precision required")
	}
	for _, values := range [][]float32{input.OwnerRotation[:], input.ArtRefRotation[:], input.Anchor[:2], input.PlotPoint[:], {input.EffectiveScale}} {
		for _, v := range values {
			if !finiteRegion(v) {
				return DefinitionTransform{}, fmt.Errorf("unadmitted City model placement input")
			}
		}
	}
	parent := DefinitionTransform{Rotation: nativeMultiplyRotation(input.OwnerRotation, input.ArtRefRotation, p), Scale: input.EffectiveScale}
	for axis := range input.PlotPoint {
		parent.Translation[axis] = float32(p.sub(float64(input.Anchor[axis]), float64(input.PlotPoint[axis])))
	}
	out, err := ComposeInstanceTransform(parent, local, p)
	if err != nil {
		return DefinitionTransform{}, err
	}
	out.Scale = math.Float32frombits(math.Float32bits(out.Scale) & 0x7fffffff)
	return out, nil
}

type CityModelGroundInput struct {
	CurvatureBias, TerrainHeight, ReferenceHeight float32
	TerrainNormal, WorldUp                        [3]float32
}

func ProjectCityModelGround(transform DefinitionTransform, input CityModelGroundInput, p DefinitionPrecision) (DefinitionTransform, error) {
	return projectCityGround(transform, input, false, false, p)
}
func ProjectCityGoalGround(transform DefinitionTransform, input CityModelGroundInput, water bool, p DefinitionPrecision) (DefinitionTransform, error) {
	return projectCityGround(transform, input, true, water, p)
}
func projectCityGround(transform DefinitionTransform, input CityModelGroundInput, goal, water bool, p DefinitionPrecision) (DefinitionTransform, error) {
	if !p.valid() {
		return DefinitionTransform{}, fmt.Errorf("explicit admitted City model ground precision required")
	}
	for _, values := range [][]float32{transform.Translation[:], input.TerrainNormal[:], input.WorldUp[:], {input.CurvatureBias, input.TerrainHeight, input.ReferenceHeight}} {
		for _, v := range values {
			if !finiteRegion(v) {
				return DefinitionTransform{}, fmt.Errorf("unadmitted City model ground input")
			}
		}
	}
	term := func(axis int) float64 { return p.mul(float64(input.TerrainNormal[axis]), float64(input.WorldUp[axis])) }
	dot := p.add(p.add(term(2), term(1)), term(0))
	bias := p.add(p.mul(-float64(input.CurvatureBias), dot), float64(input.CurvatureBias))
	height := p.sub(float64(input.TerrainHeight), float64(input.ReferenceHeight))
	correction := height
	if !water {
		if goal {
			correction = p.sub(p.add(bias, float64(input.TerrainHeight)), float64(input.ReferenceHeight))
		} else {
			correction = p.add(bias, height)
		}
	}
	for axis := range transform.Translation {
		delta := float32(p.mul(float64(input.WorldUp[axis]), correction))
		transform.Translation[axis] = float32(p.add(float64(delta), float64(transform.Translation[axis])))
	}
	return transform, nil
}
