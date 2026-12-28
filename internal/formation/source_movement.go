// SPDX-License-Identifier: MIT
package formation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

var movementPi = math.Float32frombits(0x40490fdb)
var movementHalfPi = math.Float32frombits(0x3fc90fdb)
var movementInverseTau = math.Float32frombits(0x3e22f983)

func movementRound(value float64) float64 {
	whole, part := math.Modf(value)
	if part > .5 {
		return whole + 1
	}
	if part < -.5 {
		return whole - 1
	}
	return whole
}
func movementNormalize(value float32) float64 {
	turns := movementRound(pc24.Mul(float64(value), float64(movementInverseTau)))
	return pc24.Sub(float64(value), pc24.Mul(turns*2, float64(movementPi)))
}
func movementAbout(value, reference float32) float64 {
	quotient := pc24.Mul(pc24.Sub(float64(reference), float64(value)), float64(movementInverseTau))
	return pc24.Add(pc24.Mul(movementRound(quotient)*2, float64(movementPi)), float64(value))
}
func movementLength(p [3]float32) float64 {
	x, y, z := float64(p[0]), float64(p[1]), float64(p[2])
	return pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(z, z), pc24.Mul(y, y)), pc24.Mul(x, x)))
}
func movementSubtract(a, b [3]float32) (out [3]float32) {
	for i := range out {
		out[i] = float32(pc24.Sub(float64(a[i]), float64(b[i])))
	}
	return
}
func movementWrap(p [3]float32, period [2]float32) [3]float32 {
	for i := range period {
		if period[i] > 0 {
			half := pc24.Mul(float64(period[i]), .5)
			if float64(p[i]) > half {
				p[i] = float32(pc24.Sub(float64(p[i]), float64(period[i])))
			} else if float64(p[i]) < -half {
				p[i] = float32(pc24.Add(float64(p[i]), float64(period[i])))
			}
		}
	}
	return p
}

func SourceForward(yaw float32) [3]float32 {
	angle := float32(-pc24.Sub(float64(yaw), float64(movementHalfPi)))
	sin, cos := pc24.SinCos(float64(angle))
	return [3]float32{
		float32(pc24.Add(pc24.Add(pc24.Mul(0, 0), pc24.Mul(float64(sin), 0)), pc24.Mul(float64(cos), 1))),
		float32(pc24.Add(pc24.Add(pc24.Mul(0, 0), pc24.Mul(float64(-sin), 1)), pc24.Mul(float64(cos), 0))),
		float32(pc24.Add(pc24.Add(pc24.Mul(1, 0), pc24.Mul(0, 1)), pc24.Mul(0, 0))),
	}
}

func NewSourceMovement(start, target Figure, speed float32, period [2]float32, ground bool, bank float32) (Movement, error) {
	m := Movement{start: start, target: target, speed: speed, period: period, ground: ground, bank: bank}
	if ground {
		m.start.Point[2], m.target.Point[2] = 0, 0
	}
	err := m.RebuildSource()
	return m, err
}

func (m *Movement) RebuildSource() error {
	if m == nil || !finite(m.speed) || m.speed <= 0 || !finite(m.start.Yaw) || !finite(m.target.Yaw) || !finite(m.bank) {
		return errors.New("invalid source Unit movement speed/heading")
	}
	for _, point := range [][3]float32{m.start.Point, m.target.Point} {
		for _, v := range point {
			if !finite(v) {
				return errors.New("nonfinite source Unit movement point")
			}
		}
	}
	for _, v := range m.period {
		if !finite(v) || v < 0 {
			return errors.New("invalid source Unit movement world period")
		}
	}
	delta := movementWrap(movementSubtract(m.target.Point, m.start.Point), m.period)
	for i := range delta {
		m.target.Point[i] = float32(pc24.Add(float64(delta[i]), float64(m.start.Point[i])))
	}
	m.count = 0
	add := func(p [3]float32) { m.controls[m.count] = p; m.count++ }
	if m.ground {
		m.target.Point[2] = m.start.Point[2]
		delta = movementSubtract(m.target.Point, m.start.Point)
		distance := movementLength(delta)
		storedDistance := float32(distance)
		controlDistance := float32(pc24.Mul(distance, float64(math.Float32frombits(0x3ecccccd))))
		sd, td := SourceForward(m.start.Yaw), SourceForward(m.target.Yaw)
		var sc, tc, middle [3]float32
		for i := range sc {
			sc[i] = float32(pc24.Mul(float64(controlDistance), float64(sd[i])))
			tc[i] = float32(pc24.Mul(float64(controlDistance), float64(td[i])))
		}
		mid := float32(movementNormalize(float32(pc24.Mul(pc24.Add(movementAbout(m.start.Yaw, m.target.Yaw), float64(m.target.Yaw)), .5))))
		md := SourceForward(mid)
		half := pc24.Mul(float64(storedDistance), .5)
		for i := range middle {
			middle[i] = float32(pc24.Mul(half, float64(md[i])))
		}
		turn := float32(movementNormalize(float32(pc24.Sub(float64(m.start.Yaw), float64(m.target.Yaw)))))
		add(m.start.Point)
		var point [3]float32
		for i := range point {
			half := pc24.Mul(float64(sc[i]), .5)
			if i == 2 {
				half = float64(float32(half))
			}
			point[i] = float32(pc24.Add(half, float64(m.start.Point[i])))
		}
		add(point)
		for i := range point {
			point[i] = float32(pc24.Add(float64(sc[i]), float64(m.start.Point[i])))
		}
		add(point)
		if math.Abs(float64(turn)) >= float64(math.Float32frombits(0x3fa78d36)) {
			for i := range point {
				first := pc24.Add(float64(sc[i]), float64(m.start.Point[i]))
				if i == 2 {
					first = float64(float32(first))
				}
				point[i] = float32(pc24.Add(first, float64(middle[i])))
			}
			add(point)
		}
		for i := range point {
			point[i] = float32(pc24.Sub(float64(m.target.Point[i]), float64(tc[i])))
		}
		add(point)
		for i := range point {
			half := pc24.Mul(float64(tc[i]), .5)
			if i == 2 {
				half = float64(float32(half))
			}
			point[i] = float32(pc24.Sub(float64(m.target.Point[i]), half))
		}
		add(point)
	} else {
		add(m.start.Point)
	}
	add(m.target.Point)
	distanceTime := float32(pc24.Div(movementLength(delta), float64(m.speed)))
	turnTime := float32(pc24.Mul(math.Abs(movementNormalize(float32(pc24.Sub(float64(m.target.Yaw), float64(m.start.Yaw))))), float64(movementInverseTau)))
	m.duration = float64(max(distanceTime, turnTime))
	if !finite(float32(m.duration)) || m.duration < 0 {
		return errors.New("source Unit movement duration overflow")
	}
	for _, p := range m.controls[:m.count] {
		for _, v := range p {
			if !finite(v) {
				return errors.New("source Unit movement control overflow")
			}
		}
	}
	return nil
}

func (m Movement) sourceCurve(t float32, derivative int) [3]float32 {
	return sourceCurve(m.controls, m.count, t, derivative)
}
func sourceCurve(controls [7][3]float32, count int, t float32, derivative int) [3]float32 {
	points := controls
	oneMinus := pc24.Sub(1, float64(t))
	for ; count > 1; count-- {
		for i := 0; i < count-1; i++ {
			a, b := points[i], points[i+1]
			if derivative > 0 {
				points[i] = movementSubtract(b, a)
				continue
			}
			points[i][0] = float32(pc24.Add(pc24.Mul(float64(b[0]), float64(t)), pc24.Mul(float64(a[0]), oneMinus)))
			points[i][1] = float32(pc24.Add(pc24.Mul(float64(b[1]), float64(t)), float64(float32(pc24.Mul(float64(a[1]), oneMinus)))))
			points[i][2] = float32(pc24.Add(float64(float32(pc24.Mul(float64(b[2]), float64(t)))), float64(float32(pc24.Mul(float64(a[2]), oneMinus)))))
		}
		derivative--
	}
	return points[0]
}
func (m Movement) SourceSample(elapsed float32) (Figure, float32, error) {
	if !finite(elapsed) || elapsed < 0 || !finite(float32(m.duration)) || m.duration < 0 {
		return Figure{}, 0, errors.New("invalid source Unit movement sample time")
	}
	if m.duration == 0 {
		return m.target, m.bank, nil
	}
	t := float32(pc24.Div(float64(elapsed), m.duration))
	result := m.start
	result.Point = m.sourceCurve(t, 0)
	first := m.sourceCurve(t, 1)
	magnitude := float32(movementLength(first))
	bank := float32(pc24.Add(pc24.Mul(float64(t), float64(m.bank)), pc24.Mul(pc24.Sub(1, float64(t)), 0)))
	if magnitude == 0 {
		relative := movementAbout(m.start.Yaw, m.target.Yaw)
		mixed := float32(pc24.Add(pc24.Mul(pc24.Sub(1, float64(t)), relative), pc24.Mul(float64(t), float64(m.target.Yaw))))
		result.Yaw = float32(movementNormalize(mixed))
	} else {
		if !m.ground && first[0] == 0 && first[1] == 0 {
			result.Yaw = 0
		} else {
			wrapped := movementWrap(first, m.period)
			result.Yaw = pc24.Atan2Add(wrapped[1], wrapped[0], movementHalfPi)
		}
		second := m.sourceCurve(t, 2)
		reciprocal := pc24.Div(1, float64(magnitude))
		secondX := float32(pc24.Mul(float64(second[0]), reciprocal))
		secondY := pc24.Mul(reciprocal, float64(second[1]))
		firstX := float32(pc24.Mul(float64(first[0]), reciprocal))
		firstY := pc24.Mul(reciprocal, float64(first[1]))
		cross := pc24.Sub(pc24.Mul(secondY, float64(firstX)), pc24.Mul(float64(secondX), firstY))
		bank = float32(pc24.Add(-cross, float64(bank)))
	}
	if !finite(result.Yaw) || !finite(bank) {
		return result, bank, errors.New("source Unit movement tangent overflow")
	}
	for _, v := range result.Point {
		if !finite(v) {
			return result, bank, errors.New("source Unit movement sample overflow")
		}
	}
	return result, bank, nil
}
func (m Movement) SourceDuration() float32 { return float32(m.duration) }
func (m Movement) SourceTarget() Figure    { return m.target }
func (m Movement) SourceGround() bool      { return m.ground }
func (m *Movement) SourceDurationStore(value float32) error {
	if !finite(value) || value < 0 {
		return errors.New("invalid source command duration store")
	}
	m.duration = float64(value)
	return nil
}
func (m *Movement) SourceTargetYaw(value float32) { m.target.Yaw = value }

func (m *Movement) SourceTargetPoint(value [3]float32) { m.target.Point = value }
func SourceMovementMidYaw(from, to Figure, period [2]float32) float32 {
	delta := movementSubtract(to.Point, from.Point)
	yaw := float32(pc24.Mul(pc24.Add(float64(from.Yaw), float64(to.Yaw)), .5))
	if delta[0] != 0 || delta[1] != 0 {
		delta = movementWrap(delta, period)
		yaw = pc24.Atan2Add(delta[1], delta[0], movementHalfPi)
	}
	return yaw
}
func SourceMovementJoinYaw(previous, mid float32) float32 {
	return float32(movementNormalize(float32(pc24.Mul(pc24.Add(movementAbout(previous, mid), float64(mid)), .5))))
}

func (m Movement) SourceSamplePosition(elapsed float32) ([3]float32, error) {
	if !finite(elapsed) || elapsed < 0 || !finite(float32(m.duration)) || m.duration < 0 {
		return [3]float32{}, errors.New("invalid source Unit position sample time")
	}
	if m.duration == 0 {
		return m.target.Point, nil
	}
	t := float32(pc24.Div(float64(elapsed), m.duration))
	point := m.sourceCurve(t, 0)
	for _, v := range point {
		if !finite(v) {
			return point, errors.New("source Unit position sample overflow")
		}
	}
	return point, nil
}
