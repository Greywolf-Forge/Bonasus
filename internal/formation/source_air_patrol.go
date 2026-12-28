// SPDX-License-Identifier: MIT
package formation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type SourceAirPatrol struct {
	controls               [7][3]float32
	count                  int
	radius, period, offset float32
}

func (p *SourceAirPatrol) StorePeriod(speed, factor, plotSize float32) error {
	if p == nil || !finite(speed) || speed <= 0 || !finite(factor) || !finite(plotSize) {
		return errors.New("invalid source Air patrol constructor operands")
	}
	radius := pc24.Mul(pc24.Mul(float64(plotSize), float64(factor)), .5)
	p.radius = float32(radius)
	p.period = float32(pc24.Div(pc24.Mul(radius, float64(math.Float32frombits(0x40c90fdb))), float64(speed)))
	if !finite(p.radius) || !finite(p.period) || p.period == 0 {
		return errors.New("source Air patrol period outside admitted numerical domain")
	}
	return nil
}

func (p *SourceAirPatrol) StoreOffset(random float32) error {
	if p == nil || !finite(random) {
		return errors.New("invalid source Air patrol random value")
	}
	p.offset = float32(pc24.Mul(float64(random), float64(p.period)))
	if !finite(p.offset) {
		return errors.New("source Air patrol offset overflow")
	}
	return nil
}

func (p *SourceAirPatrol) BuildControls(center [3]float32) error {
	if p == nil || p.count != 0 {
		return errors.New("Air patrol control vector constructed twice")
	}
	for _, word := range center {
		if !finite(word) {
			return errors.New("nonfinite Air patrol center")
		}
	}
	x, y, r := float64(center[0]), float64(center[1]), float64(p.radius)
	twiceNegative := pc24.Mul(r, -2)
	storedNegative := float32(twiceNegative)
	points := [6][3]float32{
		{float32(pc24.Add(r, x)), center[1], center[2]},
		{float32(pc24.Add(r, x)), float32(pc24.Add(r, y)), center[2]},
		{float32(pc24.Add(twiceNegative, x)), float32(pc24.Add(pc24.Add(r, r), y)), center[2]},
		{float32(pc24.Add(float64(storedNegative), x)), float32(pc24.Add(float64(storedNegative), y)), center[2]},
		{float32(pc24.Add(r, x)), float32(pc24.Add(-r, y)), center[2]},
		{float32(pc24.Add(r, x)), center[1], center[2]},
	}
	for _, point := range points {
		for _, word := range point {
			if !finite(word) {
				return errors.New("Air patrol control vector overflow")
			}
		}
		p.controls[p.count] = point
		p.count++
	}
	return nil
}

func (p *SourceAirPatrol) ReleaseControls() {
	if p != nil {
		p.controls = [7][3]float32{}
		p.count = 0
	}
}

func (p *SourceAirPatrol) phase(relative *float32) (float32, error) {
	if p == nil || p.count != 6 || !finite(p.period) || p.period == 0 {
		return 0, errors.New("Air patrol sample lacks its constructed controls/period")
	}
	numerator := float64(p.offset)
	if relative != nil {
		if !finite(*relative) {
			return 0, errors.New("nonfinite Air patrol queue-relative time")
		}
		numerator = pc24.Add(float64(*relative), numerator)
	}
	q := pc24.Div(numerator, float64(p.period))

	whole := math.Trunc(q)
	if math.IsNaN(q) || whole < -2147483648 || whole > 2147483647 {
		whole = -2147483648
	}
	t := float32(pc24.Sub(q, whole))
	if !finite(t) {
		return t, errors.New("nonfinite Air patrol phase")
	}
	return t, nil
}

func (p *SourceAirPatrol) curve(t float32, derivative int) [3]float32 {
	return sourceCurve(p.controls, p.count, t, derivative)
}
func (p *SourceAirPatrol) InitialPoint() ([3]float32, error) {
	t, err := p.phase(nil)
	if err != nil {
		return [3]float32{}, err
	}
	return p.curve(t, 0), nil
}

func (p *SourceAirPatrol) InitialYaw(wrap func([3]float32) ([3]float32, error)) (float32, error) {
	t, err := p.phase(nil)
	if err != nil {
		return 0, err
	}
	if wrap == nil {
		return 0, errors.New("air patrol yaw requires map wrapping")
	}
	tangent, err := wrap(p.curve(t, 1))
	if err != nil {
		return 0, err
	}
	yaw := pc24.Atan2Add(tangent[1], tangent[0], movementHalfPi)
	if !finite(yaw) {
		return yaw, errors.New("Air patrol yaw overflow")
	}
	return yaw, nil
}

func sourcePatrolCross(first, second [3]float32) float64 {
	reciprocal := pc24.Div(1, movementLength(first))
	secondX := float32(pc24.Mul(float64(second[0]), reciprocal))
	secondY := pc24.Mul(reciprocal, float64(second[1]))
	firstX := float32(pc24.Mul(float64(first[0]), reciprocal))
	firstY := pc24.Mul(reciprocal, float64(first[1]))
	return pc24.Sub(pc24.Mul(secondY, float64(firstX)), pc24.Mul(float64(secondX), firstY))
}
func (p *SourceAirPatrol) InitialBank() (float32, error) {
	t, err := p.phase(nil)
	if err != nil {
		return 0, err
	}
	first, second := p.curve(t, 1), p.curve(t, 2)
	bank := float32(-sourcePatrolCross(first, second))
	if !finite(bank) {
		return bank, errors.New("Air patrol bank outside admitted numerical domain")
	}
	return bank, nil
}

type AirPatrolStep struct {
	Point   [3]float32
	tangent [3]float32
	cross   float32
}

func (p *SourceAirPatrol) StepSample(relative float32, wrap func([3]float32) ([3]float32, error)) (AirPatrolStep, error) {
	var sample AirPatrolStep
	t, err := p.phase(&relative)
	if err != nil {
		return sample, err
	}
	sample.Point = p.curve(t, 0)
	first := p.curve(t, 1)
	if wrap == nil {
		return sample, errors.New("air patrol step requires map wrapping")
	}
	sample.tangent, err = wrap(first)
	if err != nil {
		return sample, err
	}
	second := p.curve(t, 2)
	sample.cross = float32(sourcePatrolCross(first, second))
	sample.Point[2] = 0
	for _, word := range sample.Point {
		if !finite(word) {
			return sample, errors.New("Air patrol Step position overflow")
		}
	}
	return sample, nil
}
func (s AirPatrolStep) Heading() (float32, float32, error) {
	yaw, bank := pc24.Atan2Add(s.tangent[1], s.tangent[0], movementHalfPi), -s.cross
	if !finite(yaw) || !finite(bank) {
		return yaw, bank, errors.New("Air patrol Step heading overflow")
	}
	return yaw, bank, nil
}
