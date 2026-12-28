// SPDX-License-Identifier: MIT
package lsystem

import "errors"

type CityLayoutResult struct {
	Source    *CitySources
	Buildings map[int32][3]float32
	Complete  bool
}

func CityBuildingPoint(local [3]float32, frame DefinitionTransform, precision DefinitionPrecision) ([3]float32, error) {
	local[2] = 0
	if !finiteRegion(local[0]) || !finiteRegion(local[1]) {
		return [3]float32{}, errors.New("City building point has nonfinite source XY")
	}
	if err := ValidateInstanceTransform(frame); err != nil {
		return [3]float32{}, err
	}
	point := InstancePoint(frame, local, precision)
	for _, v := range point {
		if !finiteRegion(v) {
			return [3]float32{}, errors.New("City building point exceeds finite source domain")
		}
	}
	return point, nil
}

func (o *InstanceOwner) CityBuildingPoints(frame DefinitionTransform, precision DefinitionPrecision) (map[int32][3]float32, error) {
	instances, err := o.EnumerateInstances()
	if err != nil {
		return nil, err
	}
	var points map[int32][3]float32
	for _, instance := range instances {
		id := int32(instance.Application[2])
		if !instance.Applied || id < 0 {
			continue
		}
		if _, found := points[id]; found {
			continue
		}
		point, err := CityBuildingPoint(instance.Transform.Translation, frame, precision)
		if err != nil {
			return nil, err
		}
		if points == nil {
			points = make(map[int32][3]float32)
		}
		points[id] = point
	}
	return points, nil
}
