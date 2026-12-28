// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func cameraWord(v float64) float64 { return float64(float32(v)) }

func (f WorldFrame) cameraProjection() ([16]float32, error) {
	var out [16]float32
	for _, v := range [][3]float64{f.Eye, f.Forward, f.Up, f.Right} {
		for _, x := range v {
			if math.IsNaN(cameraWord(x)) || math.IsInf(cameraWord(x), 0) {
				return out, errors.New("nonfinite applied camera word")
			}
		}
	}
	left, right, top, bottom, near, far := cameraWord(f.Left), cameraWord(f.RightEdge), cameraWord(f.Top), cameraWord(f.Bottom), cameraWord(f.Near), cameraWord(f.Far)
	if !(left < right && bottom < top && 0 < near && near < far) {
		return out, errors.New("invalid applied perspective camera")
	}
	dot := func(axis [3]float64) float64 {
		return -pc24.Add(pc24.Add(pc24.Mul(cameraWord(f.Eye[2]), cameraWord(axis[2])), pc24.Mul(cameraWord(f.Eye[1]), cameraWord(axis[1]))), pc24.Mul(cameraWord(f.Eye[0]), cameraWord(axis[0])))
	}
	rightDot, upDot, directionDot := cameraWord(dot(f.Right)), cameraWord(dot(f.Up)), dot(f.Forward)
	sumLR, sumTB := cameraWord(pc24.Add(left, right)), pc24.Add(top, bottom)
	inverseX, inverseY, inverseZ := cameraWord(pc24.Div(1, pc24.Sub(right, left))), cameraWord(pc24.Div(1, pc24.Sub(top, bottom))), cameraWord(pc24.Div(1, pc24.Sub(far, near)))
	xScale := pc24.Add(inverseX, inverseX)
	xOffset := -pc24.Mul(inverseX, sumLR)
	yScale, yOffset := cameraWord(pc24.Add(inverseY, inverseY)), cameraWord(-pc24.Mul(inverseY, sumTB))
	if f.Orthographic {

		for i := range 3 {
			out[i] = float32(pc24.Mul(xScale, cameraWord(f.Right[i])))
			out[4+i] = float32(pc24.Mul(yScale, cameraWord(f.Up[i])))
			out[8+i] = float32(pc24.Mul(inverseZ, cameraWord(f.Forward[i])))
		}
		out[3] = float32(pc24.Add(xOffset, pc24.Mul(xScale, rightDot)))
		out[7] = float32(pc24.Add(yOffset, pc24.Mul(yScale, upDot)))
		out[11] = float32(pc24.Mul(inverseZ, pc24.Sub(directionDot, near)))
		out[15] = 1
	} else {
		zScale := cameraWord(pc24.Mul(inverseZ, far))
		for i := range 3 {
			direction := cameraWord(f.Forward[i])
			out[i] = float32(pc24.Add(pc24.Mul(direction, xOffset), pc24.Mul(xScale, cameraWord(f.Right[i]))))
			out[4+i] = float32(pc24.Add(pc24.Mul(yOffset, direction), pc24.Mul(yScale, cameraWord(f.Up[i]))))
			out[8+i] = float32(pc24.Mul(zScale, direction))
			out[12+i] = float32(direction)
		}
		out[3] = float32(pc24.Add(pc24.Mul(xOffset, directionDot), pc24.Mul(xScale, rightDot)))
		out[7] = float32(pc24.Add(pc24.Mul(yOffset, directionDot), pc24.Mul(yScale, upDot)))
		out[11] = float32(pc24.Add(-pc24.Mul(zScale, near), pc24.Mul(zScale, directionDot)))
		out[15] = float32(directionDot)
	}
	for _, v := range out {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return out, errors.New("camera projection exceeded its binary32 store")
		}
	}
	return out, nil
}

func cameraProjectionInside(point [3]float32, m [16]float32) bool {
	dot := func(i int) float64 {
		return pc24.Add(pc24.Add(pc24.Add(pc24.Mul(float64(m[i+2]), float64(point[2])), pc24.Mul(float64(m[i+1]), float64(point[1]))), pc24.Mul(float64(m[i]), float64(point[0]))), float64(m[i+3]))
	}
	depth := dot(12)
	var x, y float64
	if depth > float64(math.Float32frombits(0x3727c5ac)) {
		reciprocal := pc24.Div(1, depth)
		x = cameraWord(pc24.Mul(reciprocal, cameraWord(dot(0))))
		y = cameraWord(pc24.Mul(reciprocal, cameraWord(dot(4))))
	} else {
		depth = dot(12)
		if depth < 0 {
			depth = -depth
		}
		reciprocal := pc24.Div(1, depth)
		x, y = pc24.Mul(dot(0), reciprocal), pc24.Mul(dot(4), reciprocal)
	}
	return x >= -1 && x <= 1 && y >= -1 && y <= 1
}

func selectHealthScaleCamera(point [3]float32, cameras []WorldFrame) (int, error) {
	if len(cameras) == 0 {
		return -1, errors.New("scale camera selection reached an empty range")
	}
	if len(cameras) == 1 {
		return 0, nil
	}
	chosen, bestInside, bestDistance := 0, false, float32(0)
	for i, camera := range cameras {
		matrix, err := camera.cameraProjection()
		if err != nil {
			return 0, err
		}
		inside := cameraProjectionInside(point, matrix)
		var delta [3]float64
		for axis := range delta {
			delta[axis] = pc24.Sub(cameraWord(camera.Eye[axis]), float64(point[axis]))
		}
		distance := pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(delta[2], delta[2]), pc24.Mul(delta[1], delta[1])), pc24.Mul(delta[0], delta[0])))
		if i == 0 || inside == bestInside && distance < float64(bestDistance) || inside && !bestInside {
			chosen, bestInside, bestDistance = i, inside, float32(distance)
		}
	}
	return chosen, nil
}

func HealthBillboardDivisor(point [3]float32, cameras []WorldFrame, width int) (float64, error) {
	if len(cameras) == 0 {
		return 1, nil
	}
	index, err := selectHealthScaleCamera(point, cameras)
	if err != nil {
		return 0, err
	}
	camera := cameras[index]
	var delta [3]float64
	for i := range delta {
		delta[i] = pc24.Sub(float64(point[i]), cameraWord(camera.Eye[i]))
	}
	depth := pc24.Add(pc24.Add(pc24.Mul(cameraWord(camera.Forward[2]), delta[2]), pc24.Mul(cameraWord(camera.Forward[1]), delta[1])), pc24.Mul(cameraWord(camera.Forward[0]), delta[0]))
	epsilon := float64(math.Float32frombits(0x3727c5ac))
	var sx, sy float32
	if depth < epsilon && depth > -epsilon {
		sx, sy = math.MaxFloat32, math.MaxFloat32
	} else {
		if depth < epsilon {
			depth = -depth
		}
		extent := pc24.Div(125, depth)
		diameter := pc24.Add(extent, extent)
		sx = float32(pc24.Div(diameter, pc24.Sub(cameraWord(camera.RightEdge), cameraWord(camera.Left))))
		sy = float32(pc24.Div(diameter, pc24.Sub(cameraWord(camera.Top), cameraWord(camera.Bottom))))
	}
	if math.IsNaN(float64(sx)) || math.IsNaN(float64(sy)) {
		return 1, nil
	}
	if width <= 0 || int64(width) > math.MaxInt32 {
		return 0, errors.New("billboard scale lost its actual renderer width")
	}
	pixels := pc24.Mul(pc24.Mul(float64(width), float64(sx)), float64(math.Float32frombits(0x3c03126f)))
	low := float64(math.Float32frombits(0x3dcccccd))
	if pixels < low {
		return low, nil
	}
	if pixels > 25 {
		return 25, nil
	}
	return pixels, nil
}
