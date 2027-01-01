// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/pc24"
)

func (z *OrdinaryZoom) TurnMainCamera(left bool, increment float32) error {
	if err := z.MainCameraControlReady(); err != nil {
		return err
	}
	if z.look.mode != 0 {
		return nil
	}
	b := &z.desired
	if b.BaseTurn != 0 {
		if (left && b.BaseTurn > 0) || (!left && b.BaseTurn < 0) {
			b.BaseTurn = 0
			z.restoreMainCameraAutoTurn()
		}
		return nil
	}
	if left {
		increment = -increment
	}
	radians := float32(pc24.MulWide(float64(increment), math.Float64frombits(0x3f91df46a2529d39)))
	angle, err := cameraSourceNormalizeAngle(radians)
	if err != nil {
		return err
	}
	b.Flags[cameraSourceAutoTurn] = 0
	b.BaseTurn = float32(pc24.MulWide(angle, math.Float64frombits(0x404ca5dc1a63c1f8)))
	return nil
}

func (z *OrdinaryZoom) MainCameraAngles() (turn, pitch float32) {
	return z.desired.BaseTurn, z.desired.BasePitch
}

func (z *OrdinaryZoom) SetMainCameraBaseTurn(degrees float32) error {
	if err := z.MainCameraControlReady(); err != nil {
		return err
	}
	radians := float32(pc24.MulWide(float64(degrees), math.Float64frombits(0x3f91df46a2529d39)))
	angle, err := cameraSourceNormalizeAngle(radians)
	if err != nil {
		return err
	}
	z.desired.BaseTurn = float32(pc24.MulWide(angle, math.Float64frombits(0x404ca5dc1a63c1f8)))
	return nil
}

func (z *OrdinaryZoom) SetMainCameraBasePitch(degrees float32) error {
	if err := z.MainCameraControlReady(); err != nil {
		return err
	}
	z.desired.BasePitch = degrees
	return nil
}

func (z *OrdinaryZoom) restoreMainCameraAutoTurn() {
	z.desired.Flags[cameraSourceAutoTurn] = 0
	if !z.MainCameraSatellite() && !z.MainCameraOrtho() {
		z.desired.Flags[cameraSourceAutoTurn] = 1
	}
}

func (z *OrdinaryZoom) MainCameraSatellite() bool { return z.main != nil && z.main.sourceByte131 != 0 }

func (z *OrdinaryZoom) SetMainCameraSatellite(on bool, c MainCameraStartupCalls, notice func(bool) error) error {
	if err := z.MainCameraControlReady(); err != nil {
		return err
	}
	if z.look.previous >= CameraLookCity && z.look.previous <= CameraLookShrine {
		return nil
	}
	child := z.look.child
	if child == nil || notice == nil {
		return mainCameraUnsupported("camera control requires a child or notification handler")
	}
	if child.enabled == 0 || child.forced != 0 {
		return nil
	}
	m := z.main
	m.sourceByte131 = 0
	if on {
		m.sourceByte131 = 1
	}
	if err := notice(on); err != nil {
		return m.fail(err)
	}
	z.desired.Flags[cameraSourceSpecialPitch] = m.sourceByte131
	z.desired.Flags[cameraSourceSkipCenter] = m.sourceByte131
	z.restoreMainCameraAutoTurn()
	if err := z.desired.rebuild(c.rebuild()); err != nil {
		return m.fail(err)
	}
	m.sourceByte126 = 1
	return nil
}

func (z *OrdinaryZoom) MainCameraOrtho() bool  { return z.desired.Flags[cameraSourceOrthographic] != 0 }
func (z *OrdinaryZoom) MainCameraFlying() bool { return z.look.mode == 1 }

func (z *OrdinaryZoom) SetMainCameraOrtho(on bool, c MainCameraStartupCalls) error {
	if err := z.MainCameraControlReady(); err != nil {
		return err
	}
	flag := uint8(0)
	if on {
		flag = 1
	}
	z.desired.Flags[cameraSourceOrthographic] = flag
	z.restoreMainCameraAutoTurn()
	return z.desired.rebuild(c.rebuild())
}

func (z *OrdinaryZoom) MainCameraMouseFlying() bool { return z.look.mouseFlying }

func (z *OrdinaryZoom) SetMainCameraMouseFlying(on bool) {
	z.look.mouseFlying = on
}

func (z *OrdinaryZoom) CaptureFlightMouse() bool {
	locked, err := z.look.snapshot().Locked()
	return err == nil && !locked && z.look.blocked == 0 && z.MainCameraFlying() && z.MainCameraMouseFlying()
}

func (z *OrdinaryZoom) CycleMainCameraFlying(displacement int, c MainCameraStartupCalls) error {
	if displacement%2 == 0 {
		return nil
	}
	return z.SetMainCameraFlying(!z.MainCameraFlying(), c)
}

func (z *OrdinaryZoom) SetMainCameraFlying(on bool, c MainCameraStartupCalls) error {
	if err := z.MainCameraControlReady(); err != nil {
		return err
	}
	if z.look.blocked != 0 || z.look.mode > 1 || on == z.MainCameraFlying() {
		return nil
	}
	locked, err := z.look.snapshot().Locked()
	if err != nil || locked {
		return err
	}
	if on {
		z.saved.copyFrom(&z.desired)
		z.desired.Flags[cameraSourceSkipCenter] = 1
		if err := c.rebuild().Frustum(&z.desired); err != nil {
			return z.main.fail(err)
		}
		z.look.mode = 1
	} else {
		z.desired.copyFrom(&z.saved)
		z.look.mode = 0
	}
	z.main.sourceByte126 = 1
	return nil
}

func (bank *cameraSourceBank) applyFlightTerrain(sample func([3]float32) (float32, float32, error)) error {
	height, water, err := sample(bank.Eye)
	if err != nil {
		return err
	}
	if bank.Matrix[6] >= 0 {
		return mainCameraUnsupported("flight ray does not face map")
	}
	bank.Eye[2] = max(bank.Eye[2], height+30)
	distance := (water - bank.Eye[2]) / bank.Matrix[6]
	for i := range 2 {
		bank.Target[i] = bank.Eye[i] + distance*bank.Matrix[3*i]
	}
	bank.Target[2] = water
	return nil
}

func (b *cameraSourceBank) flightPitch() float32 {
	return float32(math.Asin(max(-1, min(1, float64(b.Matrix[6])))) * 180 / math.Pi)
}
