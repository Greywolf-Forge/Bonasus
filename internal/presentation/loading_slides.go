package presentation

import "strings"

type LoadingSlide struct {
	Path, Transition string
	Start            float32
}

type OrderedSlides struct {
	Rows               []LoadingSlide
	Pop                bool
	Next               int
	elapsed, remaining float32
	phase              int
	transitioning      bool
}

type SlideFrame struct {
	Bind                                       bool
	OldBrightness, OldAlpha, Brightness, Alpha float32
}

func (s *OrderedSlides) Advance(delta float32) SlideFrame {
	s.elapsed += delta
	frame := SlideFrame{OldBrightness: 1, OldAlpha: 1, Brightness: 1, Alpha: 1}
	if !s.transitioning && s.Next < len(s.Rows) && s.Rows[s.Next].Start <= s.elapsed {
		row := s.Rows[s.Next]
		frame.Bind = true
		s.Next++
		kind := strings.ToUpper(row.Transition)
		switch {
		case s.Pop || strings.HasPrefix(kind, "POP"):
			s.phase = 0
		case strings.HasPrefix(kind, "FADEIN"):
			s.phase = 2
		case strings.HasPrefix(kind, "DISSOLVE"):
			s.phase = 3
		}
		delta = 0
		s.remaining = .3
		s.transitioning = true
	}
	s.remaining = max(0, s.remaining-delta)
	switch s.phase {
	case 0:
		s.transitioning = false
	case 1:
		frame.OldBrightness, frame.OldAlpha = 0, 0
		frame.Brightness = 1 - s.remaining
		if s.remaining == 0 {
			s.phase = 0
		}
	case 2:
		frame.OldBrightness = s.remaining * (1 / float32(.3))
		frame.Brightness, frame.Alpha = 0, 0
		if s.remaining == 0 {
			s.phase = 1
			s.remaining = .3
		}
	case 3:
		frame.Alpha = 1 - s.remaining
		if s.remaining == 0 {
			s.phase = 0
		}
	}
	return frame
}

type LoadingPhase uint32

const (
	LoadOpen LoadingPhase = iota
	LoadInitializing
	LoadGraphics
	LoadPlayers
	LoadMap
	LoadInterface
	LoadFinishing
)
