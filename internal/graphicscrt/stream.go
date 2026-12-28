// SPDX-License-Identifier: MIT

package graphicscrt

import "sync/atomic"

const established uint64 = 1 << 32

type Stream struct{ word atomic.Uint64 }

type Cursor struct {
	stream *Stream
	before uint64
	state  uint32
}

func Coordinate(x, y int) uint32 { return 7297*uint32(x) + 2909*uint32(y) }

func (c *Cursor) Draw() uint16 {
	c.state = c.state*0x343fd + 0x269ec3
	return uint16(c.state >> 16 & 0x7fff)
}

func (s *Stream) Pair(seed uint32) (uint16, uint16) {
	c := Cursor{state: seed}
	first, second := c.Draw(), c.Draw()
	s.word.Store(established | uint64(c.state))
	return first, second
}

func (s *Stream) First(seed uint32) uint16 {
	c := Cursor{state: seed}
	draw := c.Draw()
	s.word.Store(established | uint64(c.state))
	return draw
}

func (s *Stream) Begin() (Cursor, bool) {
	v := s.word.Load()
	return Cursor{stream: s, before: v, state: uint32(v)}, v&established != 0
}
func (c *Cursor) Commit() bool {
	s := c.stream
	c.stream = nil
	return s != nil && c.before&established != 0 && s.word.CompareAndSwap(c.before, established|uint64(c.state))
}
func (s *Stream) State() (uint32, bool) { v := s.word.Load(); return uint32(v), v&established != 0 }

func (s *Stream) Seed(seed uint32) { s.word.Store(established | uint64(seed)) }

func (s *Stream) Lose() { s.word.Store(0) }

func (c *Cursor) Current() uint32 { return c.state }
