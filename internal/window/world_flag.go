//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"math"
	"slices"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type WorldFlagReport struct {
	Glow             GlowReport
	CoinActor        CoinReport
	Serial           uint64
	Frame            uint64
	PlotX, PlotY     int
	Point            [3]float32
	Main             FlagReport
	Selected, Leader bool
	UnitCount        int
	Badge            presentation.FlagBadge
	Coins            []int
	Pending          []string `json:",omitempty"`
}

type worldFlagFigure struct {
	body                 spatialFigure
	mainActor, coinActor nap.CurrentActorView
	report               WorldFlagReport
}

type worldFlagPartRole uint8

const (
	worldFlagMain worldFlagPartRole = iota + 1
	worldFlagCoin
	worldFlagGlow
)

func (l *Land) KeepCurrentWorldFlag(src presentation.WorldFlag, width, height int) (WorldFlagReport, error) {
	if src.Serial == 0 || !(src.PlotSize > 0) || math.IsInf(float64(src.PlotSize), 0) {
		return WorldFlagReport{}, errors.New("invalid published world flag lifetime")
	}
	if err := l.unitViewport(width, height); err != nil {
		return WorldFlagReport{}, err
	}
	if l.units.flags == nil {
		l.units.flags = make(map[uint64]*worldFlagFigure)
	}
	f := l.units.flags[src.Serial]
	if f == nil {
		f = &worldFlagFigure{}
		l.units.flags[src.Serial] = f
	}
	f.observeState(src)
	return f.report, nil
}

func (f *worldFlagFigure) observeState(src presentation.WorldFlag) {
	f.report.Serial, f.report.PlotX, f.report.PlotY = src.Serial, src.PlotX, src.PlotY
	f.report.Point = src.Point
	f.report.Selected, f.report.Leader = src.Selected, src.Leader
	f.report.Coins = slices.Clone(src.Coins)
	f.report.UnitCount, f.report.Badge = src.UnitCount, src.Badge
	f.report.Main.Player, f.report.Main.Era = src.Appearance.Player, src.Appearance.Era
	f.report.Main.KFM, f.report.Main.Decal = src.Appearance.KFM, src.Appearance.Decal
	f.report.CoinActor.KFM = src.CoinKFM
	f.report.Glow.NIF = src.GlowNIF
}

func (l *Land) currentWorldFlagFigure(serial uint64, incarnation uint32) (*worldFlagFigure, error) {
	if serial == 0 || incarnation != l.unitFrameIncarnation || l.units == nil {
		return nil, errors.New("Flag figure lacks its physical plot-holder/WORLD lifetime")
	}
	if l.units.flags == nil {
		l.units.flags = make(map[uint64]*worldFlagFigure)
	}
	f := l.units.flags[serial]
	if f != nil && f.body.current != nil && f.body.current.incarnation != incarnation {
		f.release(l.window, true)

		f = nil
	}
	if f == nil {
		f = &worldFlagFigure{}
		f.report.Serial = serial
		l.units.flags[serial] = f
	}
	if f.body.current == nil {
		f.body.current = &currentUnitFigure{incarnation: incarnation}
	}
	return f, nil
}

func currentWorldFlagLifetimes(census presentation.WorldFlagLifetimes) (map[uint64]bool, error) {
	live := make(map[uint64]bool, len(census.Serials))
	for _, serial := range census.Serials {
		if serial == 0 || live[serial] {
			return nil, errors.New("Flag lifetime census contains a missing or repeated plot holder")
		}
		live[serial] = true
	}
	return live, nil
}

func (l *Land) retireCurrentWorldFlags(live map[uint64]bool, complete bool, incarnation uint32) {
	if !complete {
		return
	}
	for serial, f := range l.units.flags {
		if !live[serial] || f.body.current != nil && f.body.current.incarnation != incarnation {
			f.release(l.window, true)
			delete(l.units.flags, serial)
		}
	}
}

func (f *worldFlagFigure) release(w *Window, detach bool) { f.body.release(w, detach) }

func (l *Land) ObserveWorldFlags(rows []WorldFlagReport) error {
	if len(rows) == 0 {
		return nil
	}
	if l.units == nil {
		return errors.New("flag report without active viewport")
	}
	s := scene{w: l.window}
	shown := s.integer(l.units.container, "is_visible_in_tree") != 0
	for i := range rows {
		row := &rows[i]
		f := l.units.flags[row.Serial]
		if f == nil {
			row.Main.Visible, row.Glow.Visible = false, false
			continue
		}
		*row = f.report
		row.Main.Visible, row.Glow.Visible = false, false
		if !shown || f.body.current == nil {
			continue
		}
		for index, part := range f.body.parts {
			if part.node == nil || index >= len(f.body.current.geometry) || s.integer(part.node, "is_visible_in_tree") == 0 {
				continue
			}
			switch f.body.current.geometry[index].flagRole {
			case worldFlagMain:
				row.Main.Visible = true
			case worldFlagGlow:
				row.Glow.Visible = true
			}
		}
	}
	return s.err
}
