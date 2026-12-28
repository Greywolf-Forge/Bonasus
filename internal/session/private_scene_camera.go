//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

var privateSceneInitialOrbit = [9]float32{0, 0, 1, 1, 0, 0, 0, 1, 0}

func (s *PrivateScene) cameraPreset() {
	s.targetX, s.targetY = 0, 0
	switch s.spec.CameraMode {
	case 0:
		s.yaw, s.elevation, s.targetZ = 30, 0, 28
	case 1:
		s.yaw, s.elevation, s.targetZ = -30, 30, 28
	case 2:
		s.yaw, s.elevation, s.targetZ = -20, 15, 0
	case 3:
		s.yaw, s.elevation, s.targetZ = 20, 7, 23
		if s.spec.Show == 4 {
			s.yaw = 200
		}
	default:
		s.yaw, s.elevation, s.targetZ = -30, 15, 28
	}
}

func privateSceneRotationZ(angle float32) [9]float32 {
	sin, cos := pc24.SinCos(float64(angle))
	return [9]float32{cos, sin, 0, -sin, cos, 0, 0, 0, 1}
}
func privateSceneAmphibRotation() [9]float32 {
	return privateSceneRotationZ(math.Float32frombits(0x4016cbe4))
}

func (s *PrivateScene) initializeCamera() error {

	if s.camera == nil {
		return errors.New("private viewport requires its physical embedded Camera")
	}
	viewport, ok := any(s.camera).(interface{ SetViewport([4]float32) error })
	if !ok {
		return errors.New("private embedded Camera.SetViewport is unbound")
	}
	if err := viewport.SetViewport([4]float32{0,
		pc24.Int32Ratio(s.spec.Width, s.allocationWidth), 1,
		pc24.OneMinusInt32Ratio(s.spec.Height, s.allocationHeight)}); err != nil {
		return err
	}
	aspect := pc24.Int32Ratio(s.spec.Width, s.spec.Height)
	hx, hy := pc24.DiagonalLensExtents(45, aspect)
	if err := s.camera.SetFrustum([6]float32{-hx, hx, hy, -hy, 5, 5000}, false); err != nil {
		return err
	}
	state, err := s.camera.State()
	if err != nil {
		return err
	}
	s.distance = float32(pc24.Div(70, pc24.Sub(float64(state.Frustum[2]), float64(state.Frustum[3]))))
	world, err := s.camera.World()
	if err != nil {
		return err
	}
	if err := s.camera.SetLocal([3]float32{0, -s.distance, 0}, world.Rotation); err != nil {
		return err
	}
	if err := s.camera.Update(0, true); err != nil {
		return err
	}

	if _, err := s.camera.LookAt([3]float32{}, [3]float32{0, 0, 1}); err != nil {
		return err
	}
	return s.camera.Update(0, true)
}

func privateSceneClamp(value, low, high float32) float32 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func (s *PrivateScene) orbitCamera() error {
	for _, v := range []float32{s.yaw, s.elevation, s.distance, s.targetX, s.targetY, s.targetZ} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return errors.New("private camera has nonfinite source orbit operands")
		}
	}
	minimumZ := float32(10)
	if s.spec.CameraMode == 3 {
		minimumZ = 20
	}
	if s.targetZ < minimumZ {
		s.targetZ = minimumZ
	}
	s.targetX = privateSceneClamp(s.targetX, -100, 100)
	s.targetY = privateSceneClamp(s.targetY, -100, 100)
	s.targetZ = privateSceneClamp(s.targetZ, -100, 100)
	minimumDistance := float32(60)
	if s.spec.CameraMode == 2 || s.spec.CameraMode == 3 {
		minimumDistance = 75
	}
	s.distance = privateSceneClamp(s.distance, minimumDistance, 500)
	minimumElevation := float32(-15)
	switch s.spec.CameraMode {
	case 0:
		minimumElevation = 0
	case 1:
		minimumElevation = -30
	case 2:
		minimumElevation = -5
	case 3:
		minimumElevation = 7
	}
	s.elevation = privateSceneClamp(s.elevation, minimumElevation, 80)
	yaw, elevation := pc24.DegreesToRadians(s.yaw), pc24.DegreesToRadians(s.elevation)
	sa, ca := pc24.SinCos(float64(yaw))
	a := [9]float32{ca, 0, -sa, 0, 1, 0, sa, 0, ca}
	b := privateSceneRotationZ(elevation)
	m := lsystem.MultiplyInstanceRotations(lsystem.MultiplyInstanceRotations(privateSceneInitialOrbit, a, lsystem.DefinitionPrecision24), b, lsystem.DefinitionPrecision24)
	target := [3]float32{s.targetX, s.targetY, s.targetZ}
	var position [3]float32
	for i := range 3 {
		product := pc24.Mul(float64(s.distance), float64(m[i*3]))
		if i == 2 {
			product = float64(float32(product))
		}
		position[i] = float32(pc24.Sub(float64(target[i]), product))
	}
	if position[2] < 2 {

		var direction [3]float32
		for i := range 3 {
			direction[i] = float32(pc24.Sub(float64(target[i]), float64(position[i])))
		}
		x, y, z := float64(direction[0]), float64(direction[1]), float64(direction[2])
		length := pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(x, x), pc24.Mul(y, y)), pc24.Mul(z, z)))
		if length > float64(math.Float32frombits(0x358637bd)) {
			inverse := pc24.Div(1, length)
			for i := range 3 {
				direction[i] = float32(pc24.Mul(float64(direction[i]), inverse))
			}
		} else {
			direction = [3]float32{}
		}
		factor := pc24.Div(pc24.Sub(2, float64(position[2])), float64(direction[2]))
		for i := range 3 {
			product := pc24.Mul(factor, float64(direction[i]))
			if i != 0 {
				product = float64(float32(product))
			}
			position[i] = float32(pc24.Add(product, float64(position[i])))
		}
	}
	if err := s.camera.SetLocal(position, m); err != nil {
		return err
	}
	return s.camera.Update(0, true)
}
