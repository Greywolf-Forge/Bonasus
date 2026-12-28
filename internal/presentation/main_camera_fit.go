// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/pc24"
)

type MainCameraFitCalls struct {
	MaximumFader, SmallestMaximum func() (float32, error)
	ViewConfiguration             func(stars *uint8) (uint8, error)
	FirstCapBaselineRadius        func() (float32, error)
	Contour                       func() ([4]float32, error)
	CommitMaximum                 func(float32) error
}

func (z *OrdinaryZoom) FitMainCameraMaximum(c MainCameraFitCalls) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || !m.initialized {
		return m.fail(mainCameraUnsupported("camera fit: main camera is uninitialized"))
	}
	sameOwner := func() error {
		live, liveErr := z.mainCameraLive()
		if liveErr != nil {
			return m.fail(liveErr)
		}
		if live != m {
			return m.fail(mainCameraUnsupported("camera fit: main camera changed during reload"))
		}
		return nil
	}
	fader, err := cameraSourceReadFloat(c.MaximumFader, "camera fit: first maximum fade value")
	if err != nil {
		return m.fail(err)
	}
	if err = sameOwner(); err != nil {
		return err
	}
	if c.ViewConfiguration == nil {
		return m.fail(mainCameraUnsupported("camera fit: globe view is unavailable"))
	}
	var stars uint8
	round, err := c.ViewConfiguration(&stars)
	if err != nil {
		return m.fail(err)
	}
	if err = sameOwner(); err != nil {
		return err
	}
	m.sourceByte134, m.sourceByte134Known = round, true
	var fitted float32
	if round != 0 {
		if !z.desired.frustumKnown {
			return m.fail(mainCameraUnsupported("camera fit: desired frustum is uninitialized"))
		}

		planes := z.desired.Frustum
		radius, readErr := cameraSourceReadFloat(c.FirstCapBaselineRadius, "camera fit: globe cap extent")
		if readErr != nil {
			return m.fail(readErr)
		}
		if err = sameOwner(); err != nil {
			return err
		}
		fitted, err = mainCameraRoundMaximum(planes, fader, radius)
	} else {
		world, readErr := m.camera.World()
		if readErr != nil {
			return m.fail(readErr)
		}
		camera, readErr := m.camera.State()
		if readErr != nil {
			return m.fail(readErr)
		}
		fitted, err = mainCameraFlatMaximum(world.Rotation, camera.Frustum, fader, c.Contour)
	}
	if err != nil {
		return m.fail(err)
	}
	if err = sameOwner(); err != nil {
		return err
	}

	smallest, err := cameraSourceReadFloat(c.SmallestMaximum, "camera fit: smallest maximum")
	if err != nil {
		return m.fail(err)
	}
	if err = sameOwner(); err != nil {
		return err
	}
	maximum := fitted
	if !(smallest < fitted) {
		maximum = smallest
	}
	if c.CommitMaximum == nil {
		return m.fail(mainCameraUnsupported("camera fit: no maximum distance update callback"))
	}
	if err = c.CommitMaximum(maximum); err != nil {
		return m.fail(err)
	}
	return sameOwner()
}

func mainCameraFlatMaximum(rotation [9]float32, planes [6]float32, fader float32, contour func() ([4]float32, error)) (float32, error) {

	for _, value := range rotation {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return 0, mainCameraUnsupported("camera fit: world rotation must be finite")
		}
	}
	for _, value := range planes[:4] {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return 0, mainCameraUnsupported("camera fit: frustum must be finite")
		}
	}
	f := func(value float32) float64 { return float64(value) }
	forward := [3]float32{rotation[0], rotation[3], rotation[6]}
	right := [3]float32{rotation[2], rotation[5], rotation[8]}
	up := [3]float32{rotation[1], rotation[4], rotation[7]}
	ray := func(axis [3]float32, amount float32) [3]float32 {

		return [3]float32{
			float32(pc24.Add(f(forward[0]), pc24.Mul(f(axis[0]), f(amount)))),
			float32(pc24.Add(f(forward[1]), pc24.Mul(f(axis[1]), f(amount)))),
			float32(pc24.Add(f(forward[2]), f(float32(pc24.Mul(f(axis[2]), f(amount)))))),
		}
	}
	directions := [5][3]float32{forward, ray(right, planes[0]), ray(right, planes[1]), ray(up, planes[2]), ray(up, planes[3])}
	var hits [5][3]float32
	for index, direction := range directions {
		if direction[2] == 0 {
			return 0, mainCameraUnsupported("camera fit: ray is parallel to the target plane")
		}

		t := pc24.Div(pc24.Sub(0, 1), f(direction[2]))
		x := pc24.Mul(t, f(direction[0]))
		y, zz := float32(pc24.Mul(t, f(direction[1]))), float32(pc24.Mul(t, f(direction[2])))
		hits[index] = [3]float32{float32(pc24.Add(x, 0)), float32(pc24.Add(f(y), 0)), float32(pc24.Add(f(zz), 1))}
	}
	center := hits[0]
	dx, dy, dz := -f(center[0]), -f(center[1]), pc24.Sub(1, f(center[2]))
	length := float32(pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(dx, dx), pc24.Mul(dz, dz)), pc24.Mul(dy, dy))))
	if contour == nil {
		return 0, mainCameraUnsupported("camera fit: terrain is unavailable")
	}
	bounds, err := contour()
	if err != nil {
		return 0, err
	}
	width := math.Abs(pc24.Sub(f(bounds[1]), f(bounds[0])))
	height := math.Abs(pc24.Sub(f(bounds[2]), f(bounds[3])))
	xfit := float32(pc24.Div(width, pc24.Sub(f(hits[2][0]), f(hits[1][0]))))
	ywide := pc24.Div(height, pc24.Sub(f(hits[3][1]), f(hits[4][1])))
	yfit := float32(ywide)
	fit := xfit
	if ywide < f(xfit) {
		fit = yfit
	}
	value := float32(pc24.Mul(pc24.Mul(f(length), f(fit)), f(fader)))
	if math.IsNaN(f(value)) || math.IsInf(f(value), 0) {
		return 0, mainCameraUnsupported("camera fit: result must be finite")
	}
	return value, nil
}

func mainCameraRoundMaximum(planes [6]float32, fader, radius float32) (float32, error) {
	for _, v := range []float32{planes[0], planes[1], planes[2], planes[3], fader, radius} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return 0, mainCameraUnsupported("camera fit: circular fit requires finite inputs")
		}
	}
	value := pc24.RoundCameraMaximum(planes[0], planes[1], planes[2], planes[3], fader, radius)
	if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
		return 0, mainCameraUnsupported("camera fit: circular fit result must be finite")
	}
	return value, nil
}
