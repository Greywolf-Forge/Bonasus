// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/pc24"

func (z *OrdinaryZoom) MainCameraChangedForMinimap() (bool, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return false, err
	}
	if !m.sourceBirth || !m.initialized {
		return false, m.fail(mainCameraUnsupported("minimap: change query requires an initialized camera"))
	}
	return m.sourceByte125 != 0, nil
}

func (z *OrdinaryZoom) MainCameraMinimapCorners(readWater func() (float32, error)) ([4][3]float32, error) {
	var points [4][3]float32
	m, err := z.mainCameraLive()
	if err != nil {
		return points, err
	}
	if !m.sourceBirth || !m.initialized {
		return points, m.fail(mainCameraUnsupported("minimap: corner projection requires an initialized camera"))
	}
	same := func() error {
		live, err := z.mainCameraLive()
		if err != nil {
			return err
		}
		if live != m {
			return mainCameraUnsupported("minimap query lost the captured Main receiver")
		}
		return nil
	}
	state, err := m.camera.State()
	if err != nil {
		return points, m.fail(err)
	}
	old := state.Viewport
	if err = z.applyMainCameraSource(&z.desired); err != nil {
		return points, m.fail(err)
	}
	if err = same(); err != nil {
		return points, m.fail(err)
	}
	corners := [4][2]float32{{old[0], old[2]}, {old[0], old[3]}, {old[1], old[2]}, {old[1], old[3]}}
	for i, corner := range corners {

		state, err := m.camera.State()
		if err != nil {
			return points, m.fail(err)
		}
		world, err := m.camera.World()
		if err != nil {
			return points, m.fail(err)
		}
		origin, direction, err := mainCameraViewportRay(state, world.Translation, world.Rotation, corner)
		if err != nil {
			return points, m.fail(err)
		}
		if readWater == nil {
			return points, m.fail(mainCameraUnsupported("minimap: water level is unavailable"))
		}
		water, err := readWater()
		if err != nil {
			return points, m.fail(err)
		}
		if err = same(); err != nil {
			return points, m.fail(err)
		}
		if !mainCameraRayFinite(water) || direction[2] == 0 {
			return points, m.fail(mainCameraUnsupported("minimap: viewing ray is non-finite or parallel to water"))
		}
		distance := pc24.Div(pc24.Sub(float64(water), float64(origin[2])), float64(direction[2]))
		x := pc24.Mul(float64(direction[0]), distance)
		y := float32(pc24.Mul(float64(direction[1]), distance))
		zz := float32(pc24.Mul(float64(direction[2]), distance))
		points[i] = [3]float32{
			float32(pc24.Add(x, float64(origin[0]))),
			float32(pc24.Add(float64(origin[1]), float64(y))),
			float32(pc24.Add(float64(zz), float64(origin[2]))),
		}
		for _, value := range points[i] {
			if !mainCameraRayFinite(value) {
				return points, m.fail(mainCameraUnsupported("minimap: water intersection cannot be represented"))
			}
		}
	}

	if err = z.applyMainCameraSource(&z.current); err != nil {
		return points, m.fail(err)
	}
	if err = same(); err != nil {
		return points, m.fail(err)
	}
	return points, nil
}

func (z *OrdinaryZoom) MainCameraMinimapYaw(maximum, minimum func() (float32, error)) (float64, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return 0, err
	}
	if !m.sourceBirth || !m.initialized {
		return 0, m.fail(mainCameraUnsupported("minimap: heading requires an initialized camera"))
	}
	smooth, base := z.current.SmoothTurn, z.current.BaseTurn
	fresh := func(read func() (float32, error)) func() (float32, error) {
		return func() (float32, error) {
			value, err := cameraSourceReadFloat(read, "minimap: yaw range")
			if err != nil {
				return value, err
			}
			live, err := z.mainCameraLive()
			if err != nil {
				return value, err
			}
			if live != m {
				return value, mainCameraUnsupported("minimap: camera changed during yaw calculation")
			}
			return value, nil
		}
	}
	yaw, err := cameraSourceYaw(smooth, fresh(maximum), fresh(minimum))
	if err != nil {
		return 0, m.fail(err)
	}
	return pc24.Add(yaw, float64(base)), nil
}
