package lsystem

import (
	"fmt"

	"bonasusx5/internal/pc24"
)

type CityRootPoseInput struct {
	PlotPoint                                     [2]float32
	PlotSize, LayoutSize, RootWidth, TwistRadians float32
	TerrainHeight, WaterHeight                    float32
	BodyWorld                                     DefinitionTransform
}

type CityRootPose struct {
	World, RelativeToBody DefinitionTransform
}

func ComposeCityRootPose(in CityRootPoseInput, p DefinitionPrecision) (CityRootPose, error) {
	var zero CityRootPose
	if !p.valid() {
		return zero, fmt.Errorf("explicit admitted City root precision required")
	}
	for _, v := range []float32{in.PlotPoint[0], in.PlotPoint[1], in.PlotSize, in.LayoutSize, in.RootWidth, in.TwistRadians, in.TerrainHeight, in.WaterHeight} {
		if !finiteRegion(v) {
			return zero, fmt.Errorf("unadmitted City root input")
		}
	}
	if in.RootWidth == 0 {
		return zero, fmt.Errorf("unadmitted City root width/radians")
	}
	inverse, err := InverseInstanceTransform(in.BodyWorld, p)
	if err != nil {
		return zero, err
	}
	scale := cityRootScale(in.PlotSize, in.LayoutSize, in.RootWidth, p)
	height := CityRootHeight(in.TerrainHeight, in.WaterHeight)
	world := cityRootWorld(in.PlotPoint, height, scale, in.TwistRadians)
	if err := ValidateInstanceTransform(world); err != nil {
		return zero, err
	}
	relative, err := ComposeInstanceTransform(inverse, world, p)
	if err != nil {
		return zero, err
	}
	if err := ValidateInstanceTransform(relative); err != nil {
		return zero, err
	}
	return CityRootPose{World: world, RelativeToBody: relative}, nil
}

func nativeRadiansZRotation(rad float32) [9]float32 {
	s, c := pc24.SinCos(float64(rad))
	return [9]float32{c, s, 0, -s, c, 0, 0, 0, 1}
}

func nativeRadiansXRotation(rad float32) [9]float32 {
	s, c := pc24.SinCos(float64(rad))
	return [9]float32{1, 0, 0, 0, c, s, 0, -s, c}
}

func CityRootScale(plotSize, layoutSize, rootWidth float32, p DefinitionPrecision) (float32, error) {
	if !p.valid() || !finiteRegion(plotSize) || !finiteRegion(layoutSize) || !finiteRegion(rootWidth) || rootWidth == 0 {
		return 0, fmt.Errorf("unadmitted City root scale operands")
	}
	scale := cityRootScale(plotSize, layoutSize, rootWidth, p)
	if !finiteRegion(scale) {
		return 0, fmt.Errorf("City root scale exceeds finite source domain")
	}
	return scale, nil
}

func cityRootScale(plotSize, layoutSize, rootWidth float32, p DefinitionPrecision) float32 {
	product := p.mul(float64(plotSize), float64(layoutSize))
	return float32(p.div(p.add(product, product), float64(rootWidth)))
}

func CityRootHeight(terrainHeight, waterHeight float32) float32 {
	if waterHeight > terrainHeight {
		return waterHeight
	}
	return terrainHeight
}

func cityRootWorld(point [2]float32, height, scale, twist float32) DefinitionTransform {
	return DefinitionTransform{Rotation: nativeRadiansZRotation(twist), Translation: [3]float32{point[0], point[1], height}, Scale: scale}
}

func CityRootWorld(point [2]float32, height, scale, twist float32) (DefinitionTransform, error) {
	for _, value := range []float32{point[0], point[1], height, scale, twist} {
		if !finiteRegion(value) {
			return DefinitionTransform{}, fmt.Errorf("unadmitted City root world operand")
		}
	}
	world := cityRootWorld(point, height, scale, twist)
	return world, ValidateInstanceTransform(world)
}
