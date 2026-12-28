package presentation

import (
	"errors"
	"fmt"
)

type Mode struct{ Width, Height int }

func (debug Mode) OverridesProfile() bool {
	return uint32(debug.Width) >= 1024 && uint32(debug.Height) >= 768
}

func SimulationMode(profile, debug Mode) Mode {
	if debug.OverridesProfile() {
		return debug
	}
	if profile.Width <= 0 || profile.Height <= 0 {
		return Mode{Width: 1024, Height: 768}
	}
	return profile
}

type Bounds struct{ X, Y, Width, Height int }
type SampleCounts struct {
	Max          int
	Color, Depth []int
}
type Display struct {
	WindowMode   int
	ModeObserved bool
	Samples      *SampleCounts `json:",omitempty"`
	SampleError  string        `json:",omitempty"`
	Client       Bounds
	Viewport     Mode `json:",omitempty"`
	Output       string
	Modes        []Mode
}

func (d Display) ViewportMode() Mode {
	if d.Viewport.Width > 0 && d.Viewport.Height > 0 {
		return d.Viewport
	}
	return Mode{Width: d.Client.Width, Height: d.Client.Height}
}

func (d Display) ProfileSelection(width, height int32) (int, []string, error) {
	if len(d.Modes) == 0 {
		return 0, nil, errors.New("no captured display modes")
	}
	current := 0
	names := make([]string, len(d.Modes))
	for i, m := range d.Modes {
		if int(width) == m.Width && int(height) == m.Height {
			current = i
		}
		names[i] = fmt.Sprintf("%d x %d", m.Width, m.Height)
	}
	return current, names, nil
}

func (s SampleCounts) MaximumAAOrdinal() int {
	rounded := func(rows []int, request int) int {
		result := 0
		for _, n := range rows {
			if n >= request {
				result = n
			}
		}
		return result
	}
	for i, n := range []int{2, 4, 8} {
		c, d := rounded(s.Color, n), rounded(s.Depth, n)
		if n > s.Max || c == 0 || c != d || c > s.Max {
			return i
		}
	}
	return 4
}
