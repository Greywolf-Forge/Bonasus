// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func newInlineState(clock KFController) inlineState {
	return inlineState{first: -math.MaxFloat32, last: -math.MaxFloat32,
		scaled: -math.MaxFloat32, forced: clock.Flags&0x40 != 0}
}

func (s *inlineState) time(c KFController, input float32, cache *InlineTimeCache) (float32, bool, error) {
	if c.Flags&0x20 != 0 {
		return s.scaled, false, nil
	}
	c.Flags |= 0x80
	return s.checkTime(c, input, cache)
}

func (s *inlineState) checkTime(c KFController, input float32, cache *InlineTimeCache) (float32, bool, error) {
	if c.Flags&8 == 0 || s.last == input && !s.forced {
		return s.scaled, false, nil
	}
	if !finite32(input) {
		return 0, false, errors.New("nonfinite inline caller time")
	}
	if c.Flags&0x80 == 0 {
		s.forced = false
		return s.scaled, true, nil
	}
	at, err := s.computeTime(c, input, cache)
	if err != nil {
		return 0, false, err
	}
	if at == s.scaled && !s.forced {
		return at, false, nil
	}
	s.scaled, s.forced = at, false
	return at, true, nil
}

func (s *inlineState) computeTime(c KFController, input float32, cache *InlineTimeCache) (float32, error) {
	if cache == nil {
		return 0, errors.New("inline clock lacks process time cache")
	}
	if s.first == -math.MaxFloat32 {
		s.first = input
	}
	delta := float64(input)
	if s.last == -math.MaxFloat32 {
		s.accumulated = 0
		if c.Flags&1 != 0 {
			delta = 0
		}
	} else {
		delta = pc24.Sub(float64(input), float64(s.last))
	}
	accumulated := pc24.Add(pc24.Mul(delta, float64(c.Frequency)), float64(s.accumulated))
	s.last, s.accumulated = input, float32(accumulated)
	raw := float32(pc24.Add(accumulated, float64(c.Phase)))
	cycle := c.Flags >> 1 & 3
	if !cache.live {
		cache.cycle, cache.live = 3, true
	}
	if cache.cycle == cycle && cache.start == c.Start && cache.stop == c.Stop && cache.raw == raw {
		return cache.result, nil
	}
	cache.cycle, cache.start, cache.stop, cache.raw = cycle, c.Start, c.Stop, raw
	if c.Stop != -math.MaxFloat32 && c.Start != math.MaxFloat32 {
		switch cycle {
		case 0:
			span := float32(pc24.Sub(float64(c.Stop), float64(c.Start)))
			if span == 0 {
				raw = c.Start
			} else {
				value := pc24.Add(math.Mod(pc24.Sub(float64(raw), float64(c.Start)), float64(span)), float64(c.Start))
				raw = float32(value)
				if value < float64(c.Start) {
					raw = float32(pc24.Add(float64(span), float64(raw)))
				}
			}
		case 1:
			span := float32(pc24.Sub(float64(c.Stop), float64(c.Start)))
			if span == 0 {
				raw = c.Start
			} else {
				period := float32(pc24.Add(float64(span), float64(span)))
				value := math.Mod(float64(raw), float64(period))
				if value < 0 {
					value = pc24.Add(value, float64(period))
				}
				if value > float64(span) {
					value = pc24.Sub(float64(period), value)
				}
				raw = float32(pc24.Add(value, float64(c.Start)))
			}
		}
	}
	if raw > c.Stop {
		raw = c.Stop
	} else if raw < c.Start {
		raw = c.Start
	}
	if c.Flags&0x10 != 0 {
		raw = float32(pc24.Sub(float64(c.Stop), pc24.Sub(float64(raw), float64(c.Start))))
	}
	if !finite32(raw) {
		return 0, errors.New("nonfinite inline cycle result")
	}
	cache.result = raw
	return raw, nil
}
