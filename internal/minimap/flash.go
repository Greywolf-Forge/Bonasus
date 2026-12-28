package minimap

import (
	"errors"
	"image"
	"math"
	"slices"
)

type flash struct {
	x, y       int
	remaining  float32
	indefinite bool
}
type flashClock struct {
	elapsed, factor float32
	entries         []flash
	selection       image.Point
	selected        bool
}

func finite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }

func (s *Surface) writableFlashes() {
	if s.sharedFlashes {
		s.flash.entries = slices.Clone(s.flash.entries)
		s.sharedFlashes = false
	}
}

func (s *Surface) Flashing() bool { return len(s.flash.entries) != 0 || s.flash.selected }

func (s *Surface) FlashPlot(x, y int, rgba [4]float32, duration float32) error {
	if !finite(duration) {
		return errors.New("non-finite minimap flash duration")
	}
	p, err := colorPixel(rgba)
	if err != nil {
		return err
	}
	y = s.grid.Y - 1 - y
	if err = s.write(3, x, y, p); err != nil {
		return err
	}
	s.writableFlashes()
	s.flash.entries = append(s.flash.entries, flash{x, y, duration, duration < 0})
	return nil
}

func (s *Surface) ClearFlashes() error {
	for _, e := range s.flash.entries {
		if err := s.write(3, e.x, e.y, Pixel{}); err != nil {
			return err
		}
	}
	s.flash.entries = nil
	s.sharedFlashes = false
	return nil
}

func (s *Surface) UpdateFlashes(delta float32) error {
	next := float32(s.flash.elapsed + delta)
	if !finite(delta) || !finite(next) || math.Abs(float64(s.flash.elapsed)) >= 0x1p61 {
		return errors.New("minimap time exceeds the finite FSIN domain")
	}
	s.writableFlashes()
	kept := s.flash.entries[:0]
	for _, e := range s.flash.entries {
		if !e.indefinite && e.remaining <= 0 {
			if err := s.write(3, e.x, e.y, Pixel{}); err != nil {
				return err
			}
			continue
		}
		e.remaining = float32(e.remaining - delta)
		if !finite(e.remaining) {
			return errors.New("minimap flash timer overflow")
		}
		kept = append(kept, e)
	}
	factor := flashFactor(s.flash.elapsed)
	if (len(kept) > 0 || s.flash.selected) && s.flash.factor != factor {
		s.dirty = true
	}
	s.flash.elapsed, s.flash.factor, s.flash.entries = next, factor, kept
	return nil
}

func (s *Surface) SelectPlot(plot image.Point, present bool) error {
	f := &s.flash
	if f.selected == present && (!present || f.selection == plot) {
		return nil
	}
	if f.selected {
		if err := s.write(3, f.selection.X, s.grid.Y-1-f.selection.Y, Pixel{}); err != nil {
			return err
		}
	}
	if present {
		if err := s.write(3, plot.X, s.grid.Y-1-plot.Y, Pixel{255, 255, 255, 255}); err != nil {
			return err
		}
	}
	f.selection, f.selected = plot, present
	return nil
}
