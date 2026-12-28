package window

import (
	"bonasusx5/internal/gfc"
	"time"
)

type disabledCellID struct{ screen, allocation, birth uint64 }
type disabledCellState struct {
	phase   uint8
	seconds float32
	present bool
}

func (s *disabledCellState) tick(dt float32) {
	if s.phase == 3 {
		return
	}
	old := s.phase
	if old == 0 || old == 1 && !s.present {
		s.phase++
	} else if old == 2 {
		s.phase = 3
		return
	}
	s.seconds = float32(s.seconds + dt)
	duration := float32(1)
	if old == 0 {
		duration = 0
	}
	if s.seconds > duration {
		if s.phase == 1 {
			s.seconds = float32(s.seconds - duration)
		} else {
			s.phase = 3
		}
	}
}

func (s disabledCellState) factor() (uint8, bool) {
	if s.phase != 1 || !s.present {
		return 0, false
	}
	q := int(uint8(int32(float32(s.seconds * float32(255)))))
	return uint8((129 * (255 - q) >> 8) + (129 * q >> 8)), true
}

type disabledCellClock struct {
	frame   *gfc.Frame
	cells   map[disabledCellID]disabledCellState
	pulses  map[disabledCellID]pulseCellState
	origin  time.Time
	lastMS  uint32
	started bool
}

func (c *disabledCellClock) prepare(frame *gfc.Frame) (map[disabledCellID]disabledCellState, error) {
	next := make(map[disabledCellID]disabledCellState)
	same := frame.SameOwner(c.frame)
	for _, item := range frame.MultiItemStates() {
		if !item.Disabled {
			continue
		}
		skin, err := item.Style.MultiListDisabledSkin(item.ImageWidth, item.ImageWidth+2)
		if err != nil {
			return nil, err
		}
		key := disabledCellID{item.Screen, item.Allocation, item.Birth}
		value := disabledCellState{}
		if same {
			value = c.cells[key]
		}
		value.present = skin.Present
		next[key] = value
	}
	return next, nil
}
func (c *disabledCellClock) commit(frame *gfc.Frame, cells map[disabledCellID]disabledCellState) {
	c.frame, c.cells = frame, cells
}
func (c *disabledCellClock) tick(now time.Time) float32 {
	dt := float32(0)
	if c.started {

		sample := uint32(now.Sub(c.origin).Milliseconds())
		ms := sample - c.lastMS
		c.lastMS = sample
		dt = min(float32(ms)*float32(.001), float32(.25))
	} else {
		c.origin, c.started = now, true
	}
	for key, state := range c.cells {
		state.tick(dt)
		c.cells[key] = state
	}
	for key, state := range c.pulses {
		state.border.tick(dt)
		state.fill.tick(dt)
		c.pulses[key] = state
	}
	return dt
}
