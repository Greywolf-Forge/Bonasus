package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"fmt"
)

type pulsePhase struct {
	phase                      uint8
	seconds                    float32
	forward, stopping, present bool
}

var pulseDurations = [3]float32{.2, .3, .1}
var pulseColors = [3][2][4]uint8{
	{{0, 0, 0, 0}, {0, 33, 128, 0}},
	{{0, 33, 128, 0}, {0, 15, 64, 0}},
	{{0, 15, 64, 0}, {0, 0, 0, 0}},
}

func (s *pulsePhase) enable() {
	s.stopping = false
	if s.phase != 1 {
		s.phase, s.seconds, s.forward = 0, 0, true
	}
}
func (s *pulsePhase) stop() {
	if s.phase != 3 {
		s.stopping = true
	}
}

func (s *pulsePhase) tick(dt float32) { s.advance(dt, pulseDurations) }
func (s *pulsePhase) advance(dt float32, durations [3]float32) {
	if s.phase == 3 {
		return
	}
	duration := durations[s.phase]
	if !s.present {
		if s.phase == 2 {
			s.phase = 3
			return
		}
		s.phase++
	}
	if !s.forward && !s.stopping || s.phase == 0 && s.stopping {
		s.seconds = float32(s.seconds - dt)
		if s.seconds < 0 {
			if s.phase == 0 {
				s.phase = 3
				return
			}
			s.seconds, s.forward = -s.seconds, true
		}
		return
	}
	s.seconds = float32(s.seconds + dt)
	if s.seconds > duration {
		residual := float32(s.seconds - duration)
		switch s.phase {
		case 0:
			s.phase, s.seconds = 1, residual
		case 1:
			if s.stopping {
				s.phase, s.seconds = 2, residual
			} else {
				s.seconds, s.forward = float32(duration-residual), false
			}
		case 2:
			s.phase = 3
		}
	}
}

func (s pulsePhase) factor() ([4]uint8, bool) { return s.sample(pulseDurations, pulseColors) }
func (s pulsePhase) sample(durations [3]float32, colors [3][2][4]uint8) ([4]uint8, bool) {
	if s.phase == 3 || !s.present {
		return [4]uint8{}, false
	}
	ratio := float32(s.seconds / durations[s.phase])
	weight := int(uint8(int32(float32(ratio * float32(255)))))
	var color [4]uint8
	for i := range color {
		from, to := int(colors[s.phase][0][i]), int(colors[s.phase][1][i])
		color[i] = uint8(((from + 1) * (255 - weight) >> 8) + ((to + 1) * weight >> 8))
	}
	return color, true
}

type pulseCellState struct {
	ack          uint64
	border, fill pulsePhase
	fillFirst    bool
	style        theme.Style
}

func (c *disabledCellClock) preparePulses(frame *gfc.Frame) (map[disabledCellID]pulseCellState, error) {
	next := make(map[disabledCellID]pulseCellState)
	same := frame.SameOwner(c.frame)
	for _, item := range frame.MultiItemStates() {
		if item.PulseSerial == 0 {
			continue
		}
		key := disabledCellID{item.Screen, item.Allocation, item.Birth}
		state := pulseCellState{border: pulsePhase{phase: 3}, fill: pulsePhase{phase: 3}, style: item.Style}
		if same {
			if old, ok := c.pulses[key]; ok {
				state = old
			}
		}
		if !item.Style.SameRegistry(state.style) {
			return nil, fmt.Errorf("MultiList pulse theme registry changed during cell lifetime")
		}
		if item.PulseSerial < state.ack {
			return nil, fmt.Errorf("regressed MultiList pulse operation for %v", key)
		}
		if item.PulseSerial > state.ack {
			if item.PulseTrueSerial > state.ack {

				if state.border.phase == 3 {
					state.fillFirst = state.fill.phase != 3
				}
				if state.fill.phase == 3 {
					state.fillFirst = false
				}
				state.border.enable()
				state.fill.enable()
			}
			if !item.Pulse {
				state.border.stop()
				state.fill.stop()
			}
			state.ack = item.PulseSerial
		}

		if state.border.phase != 3 || state.fill.phase != 3 {
			border, fill, err := item.Style.MultiListPulseSkins(item.ImageWidth, item.ImageWidth+2)
			if err != nil {
				return nil, err
			}
			state.border.present, state.fill.present = border.Present, fill.Present
		}
		next[key] = state
	}
	return next, nil
}
