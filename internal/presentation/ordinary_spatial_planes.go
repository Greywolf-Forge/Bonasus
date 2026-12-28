// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

func (f WorldFrame) EntitySpatialPlanes() (planes [6]EntitySpatialPlane, err error) {
	word := func(v float64) (float32, error) {
		stored := float32(v)
		if math.IsNaN(float64(stored)) || math.IsInf(float64(stored), 0) {
			return 0, errors.New("spatial camera packet exceeds finite binary32 admission")
		}
		return stored, nil
	}
	var eye, forward, right, up [3]float32

	for _, pair := range []struct {
		source [3]float64
		target *[3]float32
	}{
		{f.Eye, &eye}, {f.Forward, &forward}, {f.Right, &right}, {f.Up, &up},
	} {
		for axis, value := range pair.source {
			if (*pair.target)[axis], err = word(value); err != nil {
				return planes, err
			}
		}
	}
	var frustum [6]float32
	for index, value := range [6]float64{f.Near, f.Far, f.Left, f.RightEdge, f.Top, f.Bottom} {
		if frustum[index], err = word(value); err != nil {
			return planes, err
		}
	}
	publish := func(index int, normal, point [3]float32) error {

		planes[index].Normal = normal
		planes[index].Distance = sourceSpatialPlaneDistance(normal, point)
		for _, value := range [4]float32{normal[0], normal[1], normal[2], planes[index].Distance} {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return fmt.Errorf("source spatial plane %d exceeds finite store admission", index)
			}
		}
		return nil
	}
	for index := 0; index < 2; index++ {
		var point, normal [3]float32
		for axis := range point {
			product := pc24.Mul(float64(forward[axis]), float64(frustum[index]))

			if axis != 0 {
				product = float64(float32(product))
			}
			point[axis] = float32(pc24.Add(product, float64(eye[axis])))
			normal[axis] = forward[axis]
			if index == 1 {
				normal[axis] = -normal[axis]
			}
		}
		if err = publish(index, normal, point); err != nil {
			return planes, err
		}
	}
	for index := 2; index < 6; index++ {
		axis := right
		if index >= 4 {
			axis = up
		}
		negativeAxis := index == 3 || index == 4
		if f.Orthographic {
			point, normal := eye, axis
			for k := range axis {
				point[k] = float32(pc24.Add(float64(eye[k]), pc24.Mul(float64(axis[k]), float64(frustum[index]))))
				if negativeAxis {
					normal[k] = -normal[k]
				}
			}
			if err = publish(index, normal, point); err != nil {
				return planes, err
			}
			continue
		}
		normal := sourceSpatialSideNormal(forward, axis, frustum[index], negativeAxis)
		if err = publish(index, normal, eye); err != nil {
			return planes, err
		}
	}
	return planes, nil
}

func sourceSpatialPlaneDistance(normal, point [3]float32) float32 {
	z := pc24.Mul(float64(normal[2]), float64(point[2]))
	y := pc24.Mul(float64(normal[1]), float64(point[1]))
	x := pc24.Mul(float64(normal[0]), float64(point[0]))
	return float32(pc24.Add(pc24.Add(z, y), x))
}

func sourceSpatialSideNormal(forward, axis [3]float32, edge float32, negativeAxis bool) [3]float32 {
	e := float64(edge)
	inverse := pc24.Div(1, pc24.Sqrt(pc24.Add(pc24.Mul(e, e), 1)))
	forwardScale := -pc24.Mul(inverse, e)
	if negativeAxis {
		forwardScale = -forwardScale
		inverse = -inverse
	}
	var normal [3]float32
	for index := range normal {

		axisProduct := float64(float32(pc24.Mul(float64(axis[index]), inverse)))
		forwardProduct := pc24.Mul(float64(forward[index]), forwardScale)
		if index != 2 {
			forwardProduct = float64(float32(forwardProduct))
		}
		normal[index] = float32(pc24.Add(forwardProduct, axisProduct))
	}
	return normal
}
