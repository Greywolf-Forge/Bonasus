// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

type ordinaryEffectClock struct {
	limit, elapsed, maxStop float32
	first                   bool
}

func newOrdinaryEffectClock() ordinaryEffectClock { return ordinaryEffectClock{first: true} }
func effectFinite(v float32) bool                 { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
func (c *ordinaryEffectClock) update(delta float32, modelRate func() (float32, error)) error {
	if c.first {
		c.first = false
	} else {
		if modelRate == nil {
			return errors.New("ordinary effect has no physical model Rate")
		}
		rate, err := modelRate()
		if err != nil {
			return err
		}
		if !effectFinite(delta) || !effectFinite(rate) || !effectFinite(c.elapsed) {
			return errors.New("ordinary effect TIME operands exceed finite admission")
		}
		next := float32(pc24.Add(pc24.Mul(float64(delta), float64(rate)), float64(c.elapsed)))
		if !effectFinite(next) {
			return errors.New("ordinary effect TIME store exceeds finite admission")
		}
		c.elapsed = next
	}
	if !effectFinite(c.limit) {
		return errors.New("ordinary effect limit exceeds finite admission")
	}
	if c.limit >= 0 {
		if !effectFinite(c.elapsed) || !effectFinite(c.maxStop) {
			return errors.New("ordinary effect wrap operands exceed finite admission")
		}
		if c.elapsed >= c.maxStop {

			next := float32(pc24.Sub(float64(c.elapsed), float64(c.maxStop)))
			if !effectFinite(next) {
				return errors.New("ordinary effect elapsed wrap exceeds finite admission")
			}
			c.elapsed = next
			limit := float32(pc24.Sub(float64(c.limit), float64(c.maxStop)))
			if !effectFinite(limit) {
				return errors.New("ordinary effect limit wrap exceeds finite admission")
			}
			c.limit = limit
		}
	}
	return nil
}
func (c *ordinaryEffectClock) expired() (bool, error) {
	if !effectFinite(c.limit) || !effectFinite(c.elapsed) {
		return false, errors.New("ordinary effect expiry operands exceed finite admission")
	}
	threshold := c.limit
	if c.limit < 0 {
		threshold = c.maxStop
	}
	if !effectFinite(threshold) {
		return false, errors.New("ordinary effect expiry threshold exceeds finite admission")
	}
	return c.elapsed >= threshold, nil
}
