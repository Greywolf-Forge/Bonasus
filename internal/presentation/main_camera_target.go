// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/pc24"
	"math"
)

type MainCameraTargetCalls struct {
	Startup                MainCameraStartupCalls
	TargetPoint            func([3]float32, int32) ([3]float32, error)
	MinimapPoint           func([3]float32, func() ([3]float32, error)) ([3]float32, error)
	NearestPoint           func([3]float32) ([3]float32, error)
	FirstCopyMinimap       func() error
	CityNoPitch            func() (int32, error)
	CityDistance, CityTurn func() (float32, error)
	ShrineDistance         func() (float32, error)
	BattleDistance         func() (float32, error)
	BattleDirection        func() ([3]float32, error)
	NumDirections          func() (int32, error)
}

func (z *OrdinaryZoom) SelectMainCameraTarget(point [3]float32, kind int32, c MainCameraTargetCalls) (bool, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return false, err
	}
	if !m.sourceBirth || !m.initialized {
		return false, m.fail(mainCameraUnsupported("camera target: main camera is uninitialized"))
	}

	if z.look.blocked != 0 || z.look.mode != 0 && z.look.mode != 1 {
		return false, nil
	}
	same := func() error {
		live, err := z.mainCameraLive()
		if err != nil {
			return err
		}
		if live != m {
			return mainCameraUnsupported("camera target: callback replaced the camera")
		}
		return nil
	}
	m.sourceByte125 = 1

	if err = z.RestoreMainCamera(c.Startup); err != nil {
		return false, m.fail(err)
	}
	if err = same(); err != nil {
		return false, m.fail(err)
	}
	if c.TargetPoint == nil {
		return false, m.fail(mainCameraUnsupported("camera target: terrain target is unavailable"))
	}
	point, err = c.TargetPoint(point, kind)
	if err != nil {
		return false, m.fail(err)
	}
	if err = same(); err != nil {
		return false, m.fail(err)
	}
	if kind == CameraLookHotseat {
		kind = CameraLookImmediate
	} else if !z.look.copyCurrent {
		if c.MinimapPoint == nil {
			return false, m.fail(mainCameraUnsupported("camera target: selected minimap is unavailable"))
		}
		point, err = c.MinimapPoint(point, func() ([3]float32, error) {
			if err := same(); err != nil {
				return [3]float32{}, err
			}
			return z.current.Target, nil
		})
		if err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
		if c.NearestPoint == nil {
			return false, m.fail(mainCameraUnsupported("camera target: nearest image query is missing"))
		}
		point, err = c.NearestPoint(point)
		if err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
	}
	z.look.previous = kind
	switch kind {
	case CameraLookShrine:

		z.saved.copyFrom(&z.desired)
		z.desired.Target = point
		z.desired.Flags[cameraSourceAutoTurn] = 0
		distance, err := cameraSourceReadFloat(c.ShrineDistance, "camera target: CAMERA_SHRINE_ZOOM_IN_DISTANCE")
		if err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
		if c.Startup.Maximum == nil {
			return false, m.fail(mainCameraUnsupported("camera startup: maximum distance query is missing"))
		}
		fresh := func(read func() (float32, error), label string) func() (float32, error) {
			return func() (float32, error) {
				value, err := cameraSourceReadFloat(read, label)
				if err != nil {
					return value, err
				}
				return value, same()
			}
		}
		zoom, err := cameraSourceInverse(distance, c.Startup.Maximum, fresh(c.Startup.Minimum, "camera frame completion: minimum distance"))
		if err != nil {
			return false, m.fail(err)
		}
		z.desired.Zoom = float32(zoom)
		turn, err := cameraSourceInverseYaw(-60,
			fresh(c.Startup.MaximumYaw, "camera target: maximum yaw"),
			fresh(c.Startup.MinimumYaw, "camera target: minimum yaw"))
		if err != nil {
			return false, m.fail(err)
		}
		z.desired.Center = [2]float32{math.Float32frombits(0x3e19999a), math.Float32frombits(0x3ef02222)}
		z.desired.centerKnown = true
		z.desired.SmoothTurn = float32(turn)
		if z.look.mode != 0 {
			return false, m.fail(mainCameraUnsupported("camera target: missing shrine view update in mode 1"))
		}
		if err = z.desired.rebuild(c.Startup.rebuild()); err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
	case CameraLookCity:

		z.saved.copyFrom(&z.desired)
		z.desired.Target = point
		z.desired.Flags[cameraSourceAutoTurn] = 0
		if c.CityNoPitch == nil {
			return false, m.fail(mainCameraUnsupported("camera target: CAMERA_CITY_NO_PITCH is unavailable"))
		}
		noPitch, err := c.CityNoPitch()
		if err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
		z.desired.Flags[cameraSourceSpecialPitch] = 0
		if noPitch != 0 {
			z.desired.Flags[cameraSourceSpecialPitch] = 1
		}
		distance, err := cameraSourceReadFloat(c.CityDistance, "camera target: CAMERA_CITY_ZOOM_IN_DISTANCE")
		if err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
		if c.Startup.Maximum == nil {
			return false, m.fail(mainCameraUnsupported("camera startup: maximum distance query is missing"))
		}
		zoom, err := cameraSourceInverse(distance, c.Startup.Maximum, func() (float32, error) {
			value, err := cameraSourceReadFloat(c.Startup.Minimum, "camera frame completion: minimum distance")
			if err != nil {
				return value, err
			}
			return value, same()
		})
		if err != nil {
			return false, m.fail(err)
		}
		z.desired.Zoom = float32(zoom)
		turn, err := cameraSourceReadFloat(c.CityTurn, "camera target: CAMERA_CITY_TURN")
		if err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}

		if turn < -1 {
			turn = -1
		} else if turn > 1 {
			turn = 1
		}
		mode := z.look.mode
		z.desired.SmoothTurn = turn
		z.desired.Center = [2]float32{math.Float32frombits(0x3f000000), math.Float32frombits(0x3f08d555)}
		z.desired.centerKnown = true
		z.desired.Flags[cameraSourceSkipCenter] = 1
		if mode != 0 {
			return false, m.fail(mainCameraUnsupported("camera target: missing city view update in mode 1"))
		}
		if err = z.desired.rebuild(c.Startup.rebuild()); err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
		m.sourceByte126 = 1
	case CameraLookBattle, CameraLookBattleZoom:

		z.saved.copyFrom(&z.desired)
		z.desired.Target = point
		if kind == CameraLookBattleZoom {
			z.desired.Flags[cameraSourceAutoTurn] = 0
			distance, err := cameraSourceReadFloat(c.BattleDistance, "camera target: CAMERA_BATTLE_ZOOM_IN_DISTANCE")
			if err != nil {
				return false, m.fail(err)
			}
			if err = same(); err != nil {
				return false, m.fail(err)
			}
			if c.Startup.Maximum == nil {
				return false, m.fail(mainCameraUnsupported("camera startup: maximum distance query is missing"))
			}
			fresh := func(read func() (float32, error), label string) func() (float32, error) {
				return func() (float32, error) {
					value, err := cameraSourceReadFloat(read, label)
					if err != nil {
						return value, err
					}
					return value, same()
				}
			}
			zoom, err := cameraSourceInverse(distance, c.Startup.Maximum, fresh(c.Startup.Minimum, "camera frame completion: minimum distance"))
			if err != nil {
				return false, m.fail(err)
			}
			z.desired.Zoom = float32(zoom)
			if c.BattleDirection == nil {
				return false, m.fail(mainCameraUnsupported("camera target: battle direction is unavailable"))
			}
			direction, err := c.BattleDirection()
			if err != nil {
				return false, m.fail(err)
			}
			if err = same(); err != nil {
				return false, m.fail(err)
			}
			angle, err := cameraSourceBattleAngle(direction)
			if err != nil {
				return false, m.fail(err)
			}
			count := func() (int32, error) {
				if c.NumDirections == nil {
					return 0, mainCameraUnsupported("camera target: SDK direction count is unavailable")
				}
				value, err := c.NumDirections()
				if err != nil {
					return value, err
				}
				return value, same()
			}
			attack, err := cameraSourceDirection(angle, count)
			if err != nil {
				return false, m.fail(err)
			}

			yaw, err := cameraSourceYaw(z.desired.SmoothTurn,
				fresh(c.Startup.MaximumYaw, "camera navigation: maximum yaw"),
				fresh(c.Startup.MinimumYaw, "camera navigation: minimum yaw"))
			if err != nil {
				return false, m.fail(err)
			}
			viewAngle := float32(pc24.Add(float64(z.desired.BaseTurn), yaw))
			view, err := cameraSourceDirection(viewAngle, count)
			if err != nil {
				return false, m.fail(err)
			}
			relative := attack - view
			if relative < 0 {
				n, err := count()
				if err != nil {
					return false, m.fail(err)
				}
				relative += n
			}
			turns := [...]float32{45, 35, -40, -30, -45, 35, 30, -30}
			if relative < 0 || relative >= int32(len(turns)) {
				return false, m.fail(mainCameraUnsupported("camera target: battle direction exceeds the eight camera angles"))
			}
			turn, err := cameraSourceInverseYaw(turns[relative],
				fresh(c.Startup.MaximumYaw, "camera target: maximum yaw"),
				fresh(c.Startup.MinimumYaw, "camera target: minimum yaw"))
			if err != nil {
				return false, m.fail(err)
			}
			z.desired.Center = [2]float32{math.Float32frombits(0x3f000000), math.Float32frombits(0x3ebceeee)}
			z.desired.centerKnown = true
			z.desired.SmoothTurn = float32(turn)
		}
		if z.look.mode != 0 {
			return false, m.fail(mainCameraUnsupported("camera target: missing battle view update in mode 1"))
		}
		if err = z.desired.rebuild(c.Startup.rebuild()); err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
	case CameraLookNormal, CameraLookImmediate:
		z.desired.Target[0], z.desired.Target[1] = point[0], point[1]
		if kind == CameraLookImmediate {
			z.look.previous = CameraLookNormal
		}
		z.desired.Target[2] = point[2]
		auto := uint8(0)
		if m.sourceByte131 == 0 && z.desired.Flags[cameraSourceOrthographic] == 0 {
			auto = 1
		}
		z.desired.Flags[cameraSourceAutoTurn] = auto
		if z.look.mode != 0 {
			return false, m.fail(mainCameraUnsupported("camera target: missing view update in mode 1"))
		}
		if err = z.desired.rebuild(c.Startup.rebuild()); err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
		if kind == CameraLookImmediate {
			m.sourceMode128 = 2
		}
	default:
		return false, m.fail(mainCameraUnsupported("camera target: unsupported target type"))
	}
	if z.look.copyCurrent {
		z.current.copyFrom(&z.desired)
		z.look.copyCurrent = false
		if c.FirstCopyMinimap == nil {
			return false, m.fail(mainCameraUnsupported("camera target: minimap update is unavailable"))
		}
		if err = c.FirstCopyMinimap(); err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
	}
	return true, nil
}
