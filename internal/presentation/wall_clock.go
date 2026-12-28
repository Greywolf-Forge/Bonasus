// SPDX-License-Identifier: MIT
package presentation

import (
	"math"
	"sync/atomic"
)

type WallClock struct{ word atomic.Uint64 }

func wallMotionWord(m WallMotion) uint64 {
	return uint64(m.Phase)<<32 | uint64(math.Float32bits(m.Height))
}
func unpackWallMotion(v uint64) WallMotion {
	return WallMotion{Phase: uint32(v >> 32), Height: math.Float32frombits(uint32(v))}
}
func NewWallClock(m WallMotion) *WallClock {
	c := new(WallClock)
	c.word.Store(wallMotionWord(m))
	return c
}
func (c *WallClock) Read() WallMotion { return unpackWallMotion(c.word.Load()) }
func (c *WallClock) Sink() {
	for {
		v := c.word.Load()
		m := unpackWallMotion(v)
		if m.Phase == WallRetired || m.Phase == WallSinking {
			return
		}
		m.Phase = WallSinking
		if c.word.CompareAndSwap(v, wallMotionWord(m)) {
			return
		}
	}
}
func (c *WallClock) Advance(delta float32) (WallMotion, bool, error) {
	for {
		v := c.word.Load()
		m := unpackWallMotion(v)
		updated, e := m.Advance(delta)
		if e != nil || !updated {
			return m, updated, e
		}
		if c.word.CompareAndSwap(v, wallMotionWord(m)) {
			return m, true, nil
		}
	}
}
