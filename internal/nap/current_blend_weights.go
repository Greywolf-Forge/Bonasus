// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
)

func (b *currentBlend) normalize() error {
	if b == nil {
		return errors.New("nil CURRENT blend")
	}
	if b.flags&4 == 0 {
		return nil
	}
	b.flags &^= 4
	if b.count == 0 {
		return nil
	}
	if b.count == 1 {
		if int(b.single) >= len(b.slots) || b.slots[b.single].track == nil {
			return errors.New("CURRENT blend single slot is absent")
		}
		b.slots[b.single].normalized = 1
		return nil
	}
	if b.count == 2 {
		return b.normalizeTwo()
	}
	add, sub, mul, div := pc24.Add, pc24.Sub, pc24.Mul, pc24.Div
	if b.highSum == currentBlendUnset {
		b.highSum, b.nextSum, b.highEase = 0, 0, 0
		for _, slot := range b.slots {
			if slot.track == nil {
				continue
			}
			product := mul(float64(slot.weight), float64(slot.ease))
			if slot.priority == b.high {
				b.highSum = float32(add(product, float64(b.highSum)))
				if b.highEase < slot.ease {
					b.highEase = slot.ease
				}
			} else if slot.priority == b.next {
				b.nextSum = float32(add(product, float64(b.nextSum)))
			}
		}
	}
	complementWide := sub(1, float64(b.highEase))
	complement := float32(complementWide)
	denominator := add(mul(complementWide, float64(b.nextSum)), mul(float64(b.highSum), float64(b.highEase)))
	inverse := float64(0)
	if denominator > 0 {
		inverse = div(1, denominator)
	}
	for i := range b.slots {
		slot := &b.slots[i]
		if slot.track == nil {
			continue
		}
		if slot.priority == b.high {
			slot.normalized = float32(mul(mul(mul(float64(slot.ease), float64(slot.weight)), float64(b.highEase)), inverse))
		} else if slot.priority == b.next {
			slot.normalized = float32(mul(mul(mul(float64(slot.ease), float64(slot.weight)), inverse), float64(complement)))
		} else {
			slot.normalized = 0
		}
	}
	if b.threshold > 0 {
		sum := float64(0)
		for i := range b.slots {
			slot := &b.slots[i]
			if slot.track == nil || slot.normalized == 0 {
				continue
			}
			if slot.normalized < b.threshold {
				slot.normalized = 0
			}
			sum = add(sum, float64(slot.normalized))
		}
		if sum != 1 {
			inverse = 0
			if sum > 0 {
				inverse = div(1, sum)
			}
			for i := range b.slots {
				if b.slots[i].normalized != 0 {
					b.slots[i].normalized = float32(mul(inverse, float64(b.slots[i].normalized)))
				}
			}
		}
	}
	if b.flags&2 != 0 {
		best, value := -1, float32(-1)

		for i := range b.slots {
			if value < b.slots[i].normalized {
				best, value = i, b.slots[i].normalized
			}
			b.slots[i].normalized = 0
		}
		if best < 0 {
			return errors.New("CURRENT highest-only blend has no native selectable weight")
		}
		b.slots[best].normalized = 1
	}
	return nil
}

func (b *currentBlend) normalizeTwo() error {
	var a, c *currentBlendSlot
	for i := range b.slots {
		if b.slots[i].track != nil {
			if a == nil {
				a = &b.slots[i]
			} else {
				c = &b.slots[i]
				break
			}
		}
	}
	if a == nil || c == nil {
		return errors.New("CURRENT two-input blend lost physical slots")
	}
	add, sub, mul, div := pc24.Add, pc24.Sub, pc24.Mul, pc24.Div
	left := float32(mul(float64(a.weight), float64(a.ease)))
	right := float32(mul(float64(c.weight), float64(c.ease)))
	if left == 0 && right == 0 {
		a.normalized, c.normalized = 0, 0
		return nil
	}
	if a.priority > c.priority {
		if a.ease == 1 {
			a.normalized, c.normalized = 1, 0
			return nil
		}
		complement := sub(1, float64(a.ease))
		inverse := div(1, add(mul(float64(left), float64(a.ease)), mul(complement, float64(right))))
		a.normalized = float32(mul(mul(inverse, float64(a.ease)), float64(left)))
		c.normalized = float32(mul(mul(inverse, complement), float64(right)))
	} else if a.priority < c.priority {
		if c.ease == 1 {
			a.normalized, c.normalized = 0, 1
			return nil
		}
		complement := sub(1, float64(c.ease))
		inverse := div(1, add(mul(float64(left), complement), mul(float64(right), float64(c.ease))))
		a.normalized = float32(mul(mul(inverse, complement), float64(left)))
		c.normalized = float32(mul(mul(inverse, float64(right)), float64(c.ease)))
	} else {
		inverse := div(1, add(float64(right), float64(left)))
		a.normalized = float32(mul(float64(left), inverse))
		c.normalized = float32(mul(inverse, float64(right)))
	}
	if b.flags&2 != 0 {
		if a.normalized < c.normalized {
			a.normalized, c.normalized = 0, 1
		} else {
			a.normalized, c.normalized = 1, 0
		}
		return nil
	}
	if b.threshold > 0 {
		leftDropped := a.normalized < b.threshold
		if leftDropped {
			a.normalized = 0
		}
		if c.normalized < b.threshold {

			c.normalized = 1
			return nil
		}
		if leftDropped {
			c.normalized = 1
		}
	}
	return nil
}
