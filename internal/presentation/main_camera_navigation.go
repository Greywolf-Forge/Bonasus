// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

const (
	MainCameraKeyUp       int32 = 100
	MainCameraKeyPageUp   int32 = 101
	MainCameraKeyLeft     int32 = 102
	MainCameraKeyRight    int32 = 103
	MainCameraKeyDown     int32 = 105
	MainCameraKeyPageDown int32 = 106
)

type MainCameraNavigationCalls struct {
	ScrollObservation            *MainCameraScroll
	Zoom                         MainCameraRelativeZoomCalls
	MaximumScroll, MinimumScroll func() (float32, error)
	WindowScrolling              func() (bool, error)
	KeyDown                      func(int32) (bool, error)
	MinimapPoint                 func([3]float32, func() ([3]float32, error)) ([3]float32, error)
	NearestPoint                 func([3]float32) ([3]float32, error)
}

func (z *OrdinaryZoom) NavigateMainCamera(in MapNavigation, width, height int32, originalDelta float32, c MainCameraNavigationCalls) (bool, error) {
	if c.ScrollObservation != nil {
		*c.ScrollObservation = MainCameraScroll{}
	}
	m, err := z.mainCameraLive()
	if err != nil {
		return false, err
	}
	if !m.sourceBirth || !m.initialized {
		return false, m.fail(mainCameraUnsupported("camera navigation: main camera is uninitialized"))
	}
	if z.look.blocked != 0 {
		return false, nil
	}
	if z.look.mode > 1 {
		return false, m.fail(mainCameraUnsupported("ordinary input reached unbound nonzero Main mode"))
	}
	delta := originalDelta
	if delta > math.Float32frombits(0x3e99999a) {
		delta = math.Float32frombits(0x3e99999a)
	}
	if z.look.previous >= CameraLookCity && z.look.previous <= CameraLookShrine {
		return false, nil
	}
	child := z.look.child
	if child == nil {
		return false, m.fail(mainCameraUnsupported("camera navigation: child camera is missing"))
	}
	if child.enabled == 0 || child.forced != 0 {
		return false, nil
	}

	same := func() error {
		live, err := z.mainCameraLive()
		if err != nil {
			return err
		}
		if live != m {
			return mainCameraUnsupported("camera navigation: callback replaced the camera")
		}
		return nil
	}
	freshFloat := func(read func() (float32, error), label string) func() (float32, error) {
		return func() (float32, error) {
			value, err := cameraSourceReadFloat(read, label)
			if err != nil {
				return value, err
			}
			return value, same()
		}
	}
	key := func(code int32) (bool, error) {
		if c.KeyDown == nil {
			return false, mainCameraUnsupported("camera navigation: key state is unavailable")
		}
		value, err := c.KeyDown(code)
		if err != nil {
			return value, err
		}
		return value, same()
	}
	zoom := z.desired.Zoom
	maximum, err := freshFloat(c.MaximumScroll, "camera navigation: maximum scroll speed")()
	if err != nil {
		return false, m.fail(err)
	}
	minimum, err := freshFloat(c.MinimumScroll, "camera navigation: minimum scroll speed")()
	if err != nil {
		return false, m.fail(err)
	}
	speed := float32(pc24.Add(
		pc24.Mul(pc24.Sub(1, float64(zoom)), float64(minimum)),
		pc24.Mul(float64(maximum), float64(zoom)),
	))

	var up, right [3]float32
	smooth := z.desired.SmoothTurn
	if smooth == 0 {
		yaw, err := cameraSourceYaw(smooth,
			freshFloat(c.Zoom.Zoom.Startup.MaximumYaw, "camera navigation: maximum yaw"),
			freshFloat(c.Zoom.Zoom.Startup.MinimumYaw, "camera navigation: minimum yaw"))
		if err != nil {
			return false, m.fail(err)
		}
		degrees := pc24.Add(yaw, float64(z.desired.BaseTurn))
		radians := float32(-pc24.MulWide(degrees, math.Float64frombits(0x3f91df46a2529d39)))
		rotation := lsystem.RadiansZRotation(radians)
		up = lsystem.RotateInstanceVector(rotation, [3]float32{0, 1, 0}, lsystem.DefinitionPrecision24)
		right = lsystem.RotateInstanceVector(rotation, [3]float32{1, 0, 0}, lsystem.DefinitionPrecision24)
	} else {
		physical, err := m.camera.World()
		if err != nil {
			return false, m.fail(err)
		}
		right = [3]float32{physical.Rotation[2], physical.Rotation[5], physical.Rotation[8]}
		up = nap.CurrentUnitCross([3]float32{0, 0, 1}, right)
		physical, err = m.camera.World()
		if err != nil {
			return false, m.fail(err)
		}
		right = [3]float32{physical.Rotation[2], physical.Rotation[5], physical.Rotation[8]}
	}
	scrolling := in.Fullscreen
	if !scrolling {
		if c.WindowScrolling == nil {
			return false, m.fail(mainCameraUnsupported("camera navigation: MouseScrolling setting is unavailable"))
		}
		scrolling, err = c.WindowScrolling()
		if err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
	}

	edges := scrolling && !z.CaptureFlightMouse()
	x, y := float32(in.X), float32(in.Y)
	var velocity [3]float32
	upHeld := edges && float64(y) < pc24.Add(10, 0)
	if !upHeld {
		upHeld, err = key(MainCameraKeyUp)
		if err != nil {
			return false, m.fail(err)
		}
	}
	if upHeld {
		for i := range 3 {
			velocity[i] = float32(pc24.Mul(float64(up[i]), float64(speed)))
		}
	}
	downHeld := edges && float64(y) > pc24.Sub(float64(height-1), 10)
	if !downHeld {
		downHeld, err = key(MainCameraKeyDown)
		if err != nil {
			return false, m.fail(err)
		}
	}
	if downHeld {
		for i := range 2 {
			velocity[i] = float32(pc24.Sub(float64(velocity[i]), pc24.Mul(float64(up[i]), float64(speed))))
		}
		productZ := float32(pc24.Mul(float64(up[2]), float64(speed)))
		velocity[2] = float32(pc24.Sub(float64(velocity[2]), float64(productZ)))
	}
	leftHeld, err := key(MainCameraKeyLeft)
	if err != nil {
		return false, m.fail(err)
	}
	if edges && float64(x) < pc24.Add(10, 0) || leftHeld && !in.Ctrl && !in.Shift {
		for i := range 2 {
			velocity[i] = float32(pc24.Sub(float64(velocity[i]), pc24.Mul(float64(right[i]), float64(speed))))
		}
		productZ := float32(pc24.Mul(float64(right[2]), float64(speed)))
		velocity[2] = float32(pc24.Sub(float64(velocity[2]), float64(productZ)))
	}
	rightHeld, err := key(MainCameraKeyRight)
	if err != nil {
		return false, m.fail(err)
	}
	velocityZ := float64(velocity[2])
	if edges && float64(x) > pc24.Sub(float64(width-1), 10) || rightHeld && !in.Ctrl && !in.Shift {
		for i := range 2 {
			velocity[i] = float32(pc24.Add(pc24.Mul(float64(right[i]), float64(speed)), float64(velocity[i])))
		}
		productZ := float32(pc24.Mul(float64(right[2]), float64(speed)))
		velocityZ = pc24.Add(float64(productZ), float64(velocity[2]))
	}
	travelX := pc24.Mul(float64(velocity[0]), float64(delta))
	travelY := pc24.Mul(float64(velocity[1]), float64(delta))
	travelZ := float32(pc24.Mul(velocityZ, float64(delta)))
	target := z.desired.Target
	target[0] = float32(pc24.Add(travelX, float64(target[0])))
	target[1] = float32(pc24.Add(float64(target[1]), travelY))
	target[2] = float32(pc24.Add(float64(target[2]), float64(travelZ)))
	if c.MinimapPoint == nil {
		return false, m.fail(mainCameraUnsupported("camera navigation: minimap is unavailable"))
	}
	target, err = c.MinimapPoint(target, func() ([3]float32, error) {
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
		return false, m.fail(mainCameraUnsupported("camera navigation: nearest image query is missing"))
	}
	target, err = c.NearestPoint(target)
	if err != nil {
		return false, m.fail(err)
	}
	if err = same(); err != nil {
		return false, m.fail(err)
	}
	z.desired.Target[0] = target[0]
	z.desired.Target[1] = target[1]
	z.desired.Target[2] = target[2]

	pageUp, err := key(MainCameraKeyPageUp)
	if err != nil {
		return false, m.fail(err)
	}
	if pageUp {
		step := float32(pc24.Mul(float64(delta), .5))
		if _, err = z.ChangeMainCameraZoom(step, false, c.Zoom); err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
	}
	pageDown, err := key(MainCameraKeyPageDown)
	if err != nil {
		return false, m.fail(err)
	}
	if pageDown {
		step := float32(pc24.Mul(float64(delta), .5))
		if _, err = z.ChangeMainCameraZoom(step, true, c.Zoom); err != nil {
			return false, m.fail(err)
		}
		if err = same(); err != nil {
			return false, m.fail(err)
		}
	}
	smooth = z.desired.SmoothTurn
	if z.MainCameraFlying() {
		startup := c.Zoom.Zoom.Startup
		if z.CaptureFlightMouse() && (in.FlightDX != 0 || in.FlightDY != 0) {
			if err = z.rotateFlightMouse(in, startup); err != nil {
				return false, m.fail(err)
			}
		}
		if in.Shift && leftHeld != rightHeld {
			step := delta * 60
			if leftHeld {
				step = -step
			}
			z.desired.BaseTurn += step
		}
		z.desired.SmoothTurn = 0
		if err = z.desired.rebuild(c.Zoom.Zoom.Startup.rebuild()); err != nil {
			return false, m.fail(err)
		}
		return true, same()
	}
	rightHeld, err = key(MainCameraKeyRight)
	if err != nil {
		return false, m.fail(err)
	}
	if rightHeld && in.Shift {
		smooth = float32(pc24.Add(float64(smooth), float64(delta)))
	}
	leftHeld, err = key(MainCameraKeyLeft)
	if err != nil {
		return false, m.fail(err)
	}
	if leftHeld && in.Shift {
		smooth = float32(pc24.Sub(float64(smooth), float64(delta)))
	}
	if smooth == z.desired.SmoothTurn {
		z.desired.SmoothTurn = cameraSourceDecaySmoothTurn(z.desired.SmoothTurn, delta)
	} else {
		if smooth < -1 {
			smooth = -1
		} else if smooth > 1 {
			smooth = 1
		}
		z.desired.SmoothTurn = smooth
	}
	if err = z.desired.rebuild(c.Zoom.Zoom.Startup.rebuild()); err != nil {
		return false, m.fail(err)
	}
	if err = same(); err != nil {
		return false, m.fail(err)
	}
	if c.ScrollObservation != nil &&
		z.look.mode == 0 && z.look.previous == CameraLookNormal && smooth == 0 &&
		speed > 0 && !math.IsInf(float64(speed), 0) {
		*c.ScrollObservation = MainCameraScroll{Speed: speed, Right: right, Up: up, Edges: edges,
			Sampled: z.CanStepMainScroll(), Desired: z.desired.Target}
		if !c.ScrollObservation.Sampled && z.ordinaryScrollOwner() {
			c.ScrollObservation.Lens = CameraZoomCurrent{Known: true, Value: z.desired.Zoom}
		}
	}
	return true, nil
}

func cameraSourceDecaySmoothTurn(smooth, delta float32) float32 {
	if smooth > 0 {
		value := float32(pc24.Sub(float64(smooth), float64(delta)))
		if value > 0 {
			return value
		}
		return 0
	}
	value := pc24.Add(float64(delta), float64(smooth))
	if value < 0 {
		return float32(value)
	}
	return 0
}

func (z *OrdinaryZoom) rotateFlightMouse(in MapNavigation, c MainCameraStartupCalls) error {
	b := &z.desired
	if err := b.rebuild(c.rebuild()); err != nil {
		return err
	}
	eye := b.Eye
	scale := float32(.003 * 180 / math.Pi)
	if in.Shift {
		scale *= .5
	}
	b.BaseTurn -= in.FlightDX * scale
	if b.Flags[cameraSourceSpecialPitch] == 0 {
		pitch := b.flightPitch()
		b.BasePitch += max(-90, min(-1, pitch-in.FlightDY*scale)) - pitch
	}
	if err := b.rebuild(c.rebuild()); err != nil {
		return err
	}
	for i := range b.Target {
		b.Target[i] += eye[i] - b.Eye[i]
	}
	return nil
}
