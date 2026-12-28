// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type CurrentTerrainSample func(point [3]float32, followNormal, clampToWater bool) (height float32, normal [3]float32, err error)

type currentAlignment struct {
	object                     int
	followNormal, clampToWater bool
}

func normalizeCurrentDirection(value [3]float32) ([3]float32, error) {
	x, y, z := float64(value[0]), float64(value[1]), float64(value[2])
	length := pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(x, x), pc24.Mul(y, y)), pc24.Mul(z, z)))
	if math.IsNaN(length) || math.IsInf(length, 0) {
		return [3]float32{}, errors.New("nonfinite CURRENT terrain normal length")
	}
	if length <= float64(math.Float32frombits(0x358637bd)) {
		return [3]float32{}, nil
	}
	inv := pc24.Div(1, length)
	return [3]float32{float32(pc24.Mul(x, inv)), float32(pc24.Mul(y, inv)), float32(pc24.Mul(z, inv))}, nil
}

func (s *CurrentTree) AlignToTerrain(id int, followNormal, clampToWater bool, heightOffset float32, sample CurrentTerrainSample) error {
	if !s.valid(id) || sample == nil || !finite32(heightOffset) {
		return errors.New("invalid CURRENT terrain alignment receiver")
	}
	const precision = lsystem.DefinitionPrecision24
	node := s.nodes[id]
	parent := plotIdentity()
	if node.parent >= 0 {
		parent = s.nodes[node.parent].world
	}
	point := lsystem.InstancePoint(parent, node.local.Translation, precision)
	parentRotation, localRotation := plotIdentity(), plotIdentity()
	parentRotation.Rotation, localRotation.Rotation = parent.Rotation, node.local.Rotation
	world, err := lsystem.ComposeInstanceTransform(parentRotation, localRotation, precision)
	if err != nil {
		return err
	}
	height, normal, err := sample([3]float32{point[0], point[1], 0}, followNormal, clampToWater)
	if err != nil {
		return err
	}
	if !finite32(height) {
		return errors.New("nonfinite CURRENT terrain height")
	}
	point[2] = float32(pc24.Add(float64(height), float64(heightOffset)))
	if !finite32(point[2]) {
		return errors.New("nonfinite CURRENT aligned translation")
	}
	if followNormal {
		for _, v := range normal {
			if !finite32(v) {
				return errors.New("nonfinite CURRENT terrain normal")
			}
		}
		forward := [3]float32{world.Rotation[1], world.Rotation[4], world.Rotation[7]}
		cross := func(a, b [3]float32) [3]float32 {
			return [3]float32{
				float32(pc24.Sub(pc24.Mul(float64(a[1]), float64(b[2])), pc24.Mul(float64(a[2]), float64(b[1])))),
				float32(pc24.Sub(pc24.Mul(float64(a[2]), float64(b[0])), pc24.Mul(float64(a[0]), float64(b[2])))),
				float32(pc24.Sub(pc24.Mul(float64(a[0]), float64(b[1])), pc24.Mul(float64(a[1]), float64(b[0])))),
			}
		}
		right := cross(forward, normal)
		nextForward := cross(normal, right)

		right, err = normalizeCurrentDirection(right)
		if err != nil {
			return err
		}
		nextForward, err = normalizeCurrentDirection(nextForward)
		if err != nil {
			return err
		}
		normal, err = normalizeCurrentDirection(normal)
		if err != nil {
			return err
		}
		world.Rotation = [9]float32{right[0], nextForward[0], normal[0], right[1], nextForward[1], normal[1], right[2], nextForward[2], normal[2]}
	}

	source := parent
	if parent.Scale == 0 {
		if err := lsystem.ValidateInstanceTransform(parent); err != nil {
			return err
		}
		if !followNormal {
			return nil
		}
		source = parentRotation
	}
	inverse, err := lsystem.InverseInstanceTransform(source, precision)
	if err != nil {
		return err
	}
	if parent.Scale != 0 {
		node.local.Translation = lsystem.InstancePoint(inverse, point, precision)
	}
	if followNormal {
		inverseRotation := plotIdentity()
		inverseRotation.Rotation = inverse.Rotation
		local, err := lsystem.ComposeInstanceTransform(inverseRotation, world, precision)
		if err != nil {
			return err
		}
		node.local.Rotation = local.Rotation
	}
	return nil
}
