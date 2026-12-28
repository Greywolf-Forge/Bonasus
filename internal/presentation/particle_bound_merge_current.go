// SPDX-License-Identifier: MIT
package presentation

import (
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type particleBoundLocal struct {
	values   [4]float32
	external [4]bool
}

func (a *particleBoundLocal) raw(component int, value float32) {
	a.values[component] = value
	a.external[component] = true
}
func (a *particleBoundLocal) derived(component int, value float32) {
	a.values[component] = value
	a.external[component] = false
}
func (a *particleBoundLocal) fp(component int, phase string) (float64, error) {
	value := a.values[component]
	if a.external[component] {
		return particleBoundFinite(value, phase)
	}
	return float64(value), nil
}

type particleBoundOperand struct {
	buffer *particleBoundBuffer
	index  uint32
	av     nap.CurrentAVReference
	world  bool
}

func particleBoundField(bound *nap.NIFBoundingSphere, component int) float32 {
	switch component {
	case 0:
		return bound.Center.X
	case 1:
		return bound.Center.Y
	case 2:
		return bound.Center.Z
	default:
		return bound.Radius
	}
}
func (b particleBoundOperand) read(component int, phase string) (float32, error) {
	if b.world {
		value, err := b.av.ReadWorldBoundComponent(component)
		if err != nil {
			return 0, fmt.Errorf("%s WorldBound: %w", phase, err)
		}
		return value, nil
	}
	bucket, err := b.buffer.bucket(b.index)
	if err != nil {
		return 0, fmt.Errorf("%s bucket: %w", phase, err)
	}
	return particleBoundField(bucket, component), nil
}
func (b particleBoundOperand) fp(component int, phase string) (float64, error) {
	value, err := b.read(component, phase)
	if err != nil {
		return 0, err
	}
	return particleBoundFinite(value, phase)
}

func particleBoundFinite(value float32, phase string) (float64, error) {
	if math.Float32bits(value)&0x7f800000 == 0x7f800000 {
		return 0, fmt.Errorf("%s external FP operand %08x is outside the finite profile", phase, math.Float32bits(value))
	}
	return float64(value), nil
}
func particleBoundAdd(a, b float64, phase string) (float64, error) {
	if math.IsInf(a, 0) && math.IsInf(b, 0) && math.Signbit(a) != math.Signbit(b) {
		return 0, fmt.Errorf("%s reaches invalid opposite-infinity ADD", phase)
	}
	return pc24.Add(a, b), nil
}
func particleBoundSub(a, b float64, phase string) (float64, error) {
	if math.IsInf(a, 0) && math.IsInf(b, 0) && math.Signbit(a) == math.Signbit(b) {
		return 0, fmt.Errorf("%s reaches invalid same-infinity SUB", phase)
	}
	return pc24.Sub(a, b), nil
}
func particleBoundMul(a, b float64, phase string) (float64, error) {
	if a == 0 && math.IsInf(b, 0) || b == 0 && math.IsInf(a, 0) {
		return 0, fmt.Errorf("%s reaches invalid zero-times-infinity MUL", phase)
	}
	return pc24.Mul(a, b), nil
}
func particleBoundDiv(a, b float64, phase string) (float64, error) {
	if b == 0 || math.IsInf(a, 0) && math.IsInf(b, 0) {
		return 0, fmt.Errorf("%s reaches a zero divisor or invalid infinity quotient", phase)
	}
	return pc24.Div(a, b), nil
}
func particleBoundSqrt(a float64, phase string) (float64, error) {
	if a < 0 {
		return 0, fmt.Errorf("%s reaches invalid negative FSQRT", phase)
	}
	return pc24.Sqrt(a), nil
}

type particleBoundMergeFrame struct {
	phase                                    string
	accumulator                              *particleBoundLocal
	operand                                  particleBoundOperand
	delta                                    [3]float32
	distanceSquared                          float32
	diffWide                                 float64
	diff32                                   float32
	diffProduct                              float64
	firstNegative, productLess               bool
	distance, numerator, denominator, factor float64
	xProduct                                 float64
	yProduct, zProduct                       float32
	center                                   [3]float32
}
type particleBoundMergePrefixError struct {
	cause error
	frame *particleBoundMergeFrame
}

func (e *particleBoundMergePrefixError) Error() string { return e.cause.Error() }
func (e *particleBoundMergePrefixError) Unwrap() error { return e.cause }

func mergeCurrentParticleBound(a *particleBoundLocal, b particleBoundOperand, frame *particleBoundMergeFrame) (returned error) {
	frame.accumulator, frame.operand = a, b
	defer func() {
		if returned != nil {
			returned = &particleBoundMergePrefixError{cause: returned, frame: frame}
		}
	}()
	loadA := [3]string{"merge bounds read first x", "merge bounds read first y", "merge bounds read first z"}
	loadB := [3]string{"merge bounds read second x", "merge bounds read second y", "merge bounds read second z"}
	spill := [3]string{"merge bounds round delta x", "merge bounds round delta y", "merge bounds round delta z"}
	for c := 0; c < 3; c++ {
		frame.phase = loadA[c]
		x, err := a.fp(c, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = loadB[c]
		y, err := b.fp(c, frame.phase)
		if err != nil {
			return err
		}
		delta, err := particleBoundSub(x, y, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = spill[c]
		frame.delta[c] = float32(delta)
	}
	frame.phase = "merge bounds square x"
	x2, err := particleBoundMul(float64(frame.delta[0]), float64(frame.delta[0]), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds square z"
	z2, err := particleBoundMul(float64(frame.delta[2]), float64(frame.delta[2]), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds sum xz"
	distance2, err := particleBoundAdd(x2, z2, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds square y"
	y2, err := particleBoundMul(float64(frame.delta[1]), float64(frame.delta[1]), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds sum xyz"
	distance2, err = particleBoundAdd(distance2, y2, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds round distance"
	frame.distanceSquared = float32(distance2)
	frame.phase = "merge bounds second radius"
	radiusB, err := b.fp(3, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds first radius"
	radiusA, err := a.fp(3, frame.phase)
	if err != nil {
		return err
	}
	frame.diffWide, err = particleBoundSub(radiusB, radiusA, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds round difference"
	frame.diff32 = float32(frame.diffWide)
	frame.phase = "merge bounds square difference"
	frame.diffProduct, err = particleBoundMul(frame.diffWide, float64(frame.diff32), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds compare radius"
	frame.firstNegative = frame.diff32 < 0
	frame.phase = "merge bounds compare distance"
	frame.productLess = frame.diffProduct < float64(frame.distanceSquared)

	frame.phase = "merge bounds select radius"
	if !frame.firstNegative {
		frame.phase = "merge bounds containment"
		if !frame.productLess {
			reads := [4]string{"merge bounds load x", "merge bounds load y", "merge bounds load z", "merge bounds load r"}
			stores := [4]string{"merge bounds copy x", "merge bounds copy y", "merge bounds copy z", "merge bounds copy r"}
			for c := 0; c < 4; c++ {
				frame.phase = reads[c]
				value, err := b.read(c, frame.phase)
				if err != nil {
					return err
				}
				frame.phase = stores[c]
				a.raw(c, value)
			}
			frame.phase = "merge bounds finish copy"
			return nil
		}
	} else {
		frame.phase = "merge bounds check overlap"
		if !frame.productLess {
			return nil
		}
	}
	frame.phase = "merge bounds distance"
	frame.distance, err = particleBoundSqrt(float64(frame.distanceSquared), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds compare tolerance"
	if frame.distance > float64(math.Float32frombits(0x358637bd)) {
		frame.phase = "merge bounds numerator"
		frame.numerator, err = particleBoundSub(frame.distance, float64(frame.diff32), frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "merge bounds denominator"
		frame.denominator, err = particleBoundAdd(frame.distance, frame.distance, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "merge bounds factor"
		frame.factor, err = particleBoundDiv(frame.numerator, frame.denominator, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "merge bounds scale x"
		frame.xProduct, err = particleBoundMul(float64(frame.delta[0]), frame.factor, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "merge bounds scale y"
		yProduct, err := particleBoundMul(float64(frame.delta[1]), frame.factor, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "merge bounds round y"
		frame.yProduct = float32(yProduct)
		frame.phase = "merge bounds scale z"
		zProduct, err := particleBoundMul(float64(frame.delta[2]), frame.factor, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "merge bounds round z"
		frame.zProduct = float32(zProduct)
		frame.phase = "merge bounds center x"
		bx, err := b.fp(0, frame.phase)
		if err != nil {
			return err
		}
		x, err := particleBoundAdd(frame.xProduct, bx, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "merge bounds round center x"
		frame.center[0] = float32(x)
		frame.phase = "merge bounds center y"
		by, err := b.fp(1, frame.phase)
		if err != nil {
			return err
		}
		y, err := particleBoundAdd(float64(frame.yProduct), by, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "merge bounds round center y"
		frame.center[1] = float32(y)
		frame.phase = "merge bounds center z"
		bz, err := b.fp(2, frame.phase)
		if err != nil {
			return err
		}
		z, err := particleBoundAdd(float64(frame.zProduct), bz, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "merge bounds store x"
		a.derived(0, frame.center[0])
		frame.phase = "merge bounds store y"
		a.derived(1, frame.center[1])
		frame.phase = "merge bounds round center z"
		frame.center[2] = float32(z)
		frame.phase = "merge bounds store z"
		a.derived(2, frame.center[2])
	}
	frame.phase = "merge bounds get first radius"
	radiusA, err = a.fp(3, frame.phase)
	if err != nil {
		return err
	}
	radius, err := particleBoundAdd(frame.distance, radiusA, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds get second radius"
	radiusB, err = b.fp(3, frame.phase)
	if err != nil {
		return err
	}
	radius, err = particleBoundAdd(radius, radiusB, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds merged radius"
	radius, err = particleBoundMul(radius, 0.5, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "merge bounds store radius"
	a.derived(3, float32(radius))
	frame.phase = "merge bounds finish"
	return nil
}
