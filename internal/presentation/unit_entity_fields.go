// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type UnitEntityFields struct {
	Flags                                              uint32
	Time, Remaining, PoseTime, PoseDelta, Rate         float32
	DelayedVisible                                     *bool
	CurrentScale, TargetScale, ScaleRate, HeightOffset float32
	Descriptor                                         *UnitSpatialDescriptor
}
type UnitSpatialDescriptor struct {
	Center [3]float32
	Radius float32
}

func NewUnitEntityFields() UnitEntityFields {
	return UnitEntityFields{Flags: 2, Rate: 1, CurrentScale: 1, TargetScale: 1, ScaleRate: math.MaxFloat32}
}
func (f *UnitEntityFields) Setup() { f.Flags |= 0x61 }
func (f *UnitEntityFields) Visible(value bool) {
	if value {
		f.Flags |= 0x20
	} else {
		f.Flags &^= 0x20
	}
}
func (f *UnitEntityFields) Hidden(value bool) {
	if value {
		f.Flags |= 0x40
	} else {
		f.Flags &^= 0x40
	}
}
func (f *UnitEntityFields) PoseEnabled() bool { return f.Flags&6 != 0 && f.Flags&0x40 == 0 }
func (f *UnitEntityFields) FinishUpdate()     { f.Flags &^= 2 }
func (f *UnitEntityFields) AdvanceTime(delta float32) error {
	if !unitPathFinite(float64(delta)) || delta < 0 || !unitPathFinite(float64(f.Rate)) {
		return errors.New("invalid Unit registered TIME delta/rate")
	}
	product := pc24.Mul(float64(delta), float64(f.Rate))
	next := float32(pc24.Add(product, float64(f.Time)))
	remaining := float64(f.Remaining)
	expire := false
	if remaining > 0 {
		remaining = pc24.Sub(remaining, product)
		expire = remaining <= 0
	}
	if !unitPathFinite(float64(next)) || !unitPathFinite(float64(float32(remaining))) {
		return errors.New("Unit TIME store overflow")
	}
	if expire && f.DelayedVisible == nil {
		return errors.New("Unit visibility countdown reached unobserved +24")
	}
	f.Time, f.Remaining = next, float32(remaining)
	if expire {
		f.Visible(*f.DelayedVisible)
	}
	return nil
}
func (f *UnitEntityFields) AdvancePose(delta float32) error {
	if !unitPathFinite(float64(delta)) || delta < 0 || !unitPathFinite(float64(f.Rate)) {
		return errors.New("invalid Unit POSE delta/rate")
	}
	product := pc24.Mul(float64(delta), float64(f.Rate))
	storedDelta := float32(product)

	next := float32(pc24.Add(product, float64(f.PoseTime)))
	if !unitPathFinite(float64(next)) || !unitPathFinite(float64(storedDelta)) {
		return errors.New("Unit POSE store overflow")
	}
	f.PoseDelta, f.PoseTime = storedDelta, next
	return nil
}

func (f *UnitEntityFields) ModelScale(local *lsystem.DefinitionTransform, base float64) (bool, error) {
	if local == nil || !unitPathFinite(base) {
		return false, errors.New("Unit model scale lacks current root/base")
	}
	epsilon := float64(math.Float32frombits(0x38d1b717))
	if f.CurrentScale == f.TargetScale {
		candidate := pc24.Mul(base, float64(f.CurrentScale))
		if candidate > pc24.Sub(float64(local.Scale), epsilon) && candidate < pc24.Add(float64(local.Scale), epsilon) {
			return false, nil
		}
	}
	wideDifference := pc24.Sub(float64(f.TargetScale), float64(f.CurrentScale))
	difference := float32(wideDifference)
	sign := float64(1)
	if wideDifference < 0 {
		sign = -1
	}
	step := float32(pc24.Mul(pc24.Mul(sign, float64(f.ScaleRate)), float64(f.PoseDelta)))
	clamped := step

	if difference > 0 {
		if step < 0 {
			clamped = 0
		} else if step > difference {
			clamped = difference
		}
	} else if step > 0 {
		clamped = 0
	} else if step < difference {
		clamped = difference
	}
	small := pc24.Sub(float64(clamped), epsilon) < 0 && pc24.Add(float64(clamped), epsilon) > 0
	near := pc24.Sub(float64(f.CurrentScale), epsilon) < float64(f.TargetScale) && float64(f.TargetScale) < pc24.Add(float64(f.CurrentScale), epsilon)
	current := f.TargetScale
	if !small || !near {
		current = float32(pc24.Add(float64(clamped), float64(f.CurrentScale)))
	}

	f.CurrentScale = current
	if !unitPathFinite(float64(f.CurrentScale)) {
		return true, errors.New("Unit current scale store overflow")
	}
	oldScale := local.Scale
	signedScale := pc24.Mul(base, float64(f.CurrentScale))
	local.Scale = float32(math.Abs(signedScale))
	if !unitPathFinite(float64(local.Scale)) {
		return true, errors.New("Unit model local scale store overflow")
	}
	descriptor := f.Descriptor
	f.Flags |= 2
	if descriptor == nil {
		return true, nil
	}
	reciprocal := pc24.Div(1, float64(oldScale))
	descriptor.Radius = float32(pc24.Mul(pc24.Mul(reciprocal, float64(descriptor.Radius)), signedScale))
	if !unitPathFinite(float64(descriptor.Radius)) {
		return true, errors.New("Unit retained descriptor radius store overflow")
	}
	wideHeight := pc24.Mul(pc24.Mul(reciprocal, float64(f.HeightOffset)), signedScale)
	f.HeightOffset = float32(wideHeight)
	if !unitPathFinite(float64(f.HeightOffset)) {
		return true, errors.New("Unit retained descriptor height store overflow")
	}
	wideZ := pc24.Add(wideHeight, float64(local.Translation[2]))
	descriptor.Center[0] = local.Translation[0]
	storedZ := float32(wideZ)
	descriptor.Center[1] = local.Translation[1]
	descriptor.Center[2] = storedZ
	if !unitPathFinite(float64(descriptor.Center[0])) || !unitPathFinite(float64(descriptor.Center[1])) || !unitPathFinite(float64(descriptor.Center[2])) {
		return true, errors.New("Unit retained descriptor center stores overflow")
	}
	return true, nil
}

func (f WorldFrame) UnitScaleDistance() (float32, error) {
	var delta [3]float64
	for axis := range delta {
		eye, target := float32(f.Eye[axis]), float32(f.Target[axis])
		if !unitPathFinite(float64(eye)) || !unitPathFinite(float64(target)) {
			return 0, errors.New("Unit scale camera coordinate outside finite binary32")
		}
		delta[axis] = pc24.Sub(float64(eye), float64(target))
	}
	squared := pc24.Add(pc24.Add(pc24.Mul(delta[2], delta[2]), pc24.Mul(delta[0], delta[0])), pc24.Mul(delta[1], delta[1]))
	distance := float32(pc24.Sqrt(squared))
	if !unitPathFinite(float64(distance)) || distance <= 0 {
		return 0, errors.New("Unit scale camera has no finite positive physical distance")
	}
	return distance, nil
}

func (c DetailCurve) UnitScaleAt(distance float32) (float32, error) {
	if len(c) == 0 || !unitPathFinite(float64(distance)) || distance < 0 {
		return 0, errors.New("Unit scale lacks current physical camera distance/curve")
	}
	for i, p := range c {
		if !unitPathFinite(float64(p.At)) || !unitPathFinite(float64(p.Value)) || i > 0 && p.At <= c[i-1].At {
			return 0, errors.New("invalid authored UNIT_SCALE keys")
		}
	}
	wide, err := c.SourceAt(distance)
	if err != nil {
		return 0, err
	}
	value := float32(wide)
	if !unitPathFinite(float64(value)) {
		return 0, errors.New("UNIT_SCALE arithmetic overflow")
	}
	return value, nil
}
