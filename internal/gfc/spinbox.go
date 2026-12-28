package gfc

import "math"

type SpinBox struct {
	Value, Increment, Maximum, Minimum float32
}

func (s *SpinBox) Set(candidate float32) bool {
	if s.Value == candidate {
		return false
	}
	s.Value = candidate
	if s.Value < s.Minimum {
		s.Value = s.Minimum
	}
	if s.Value > s.Maximum {
		s.Value = s.Maximum
	}
	return true
}

func (s *SpinBox) Step(up bool) bool {
	x, step := s.Value, s.Increment
	candidate := float32(x - step)
	if up {
		candidate = float32(x + step)
	}
	bound := candidate > s.Minimum
	if up {
		bound = candidate < s.Maximum
	}
	if step > 0 && math.Mod(float64(x), float64(step)) != 0 && bound {
		quotient := float64(float32(x / step))
		var k float64
		if up {
			if x < 0 {
				k = math.Ceil(quotient)
			} else {
				k = math.Floor(quotient) + 1
			}
		} else {
			if x > 0 {
				k = math.Floor(quotient)
			} else {
				k = math.Ceil(quotient) - 1
			}
		}
		candidate = float32(k * float64(step))
	}
	return s.Set(candidate)
}

func (s SpinBox) ReturnValue() int32 {
	v := float64(s.Value)
	if math.IsNaN(v) || v < math.MinInt32 || v >= float64(math.MaxInt32)+1 {
		return math.MinInt32
	}
	return int32(v)
}
