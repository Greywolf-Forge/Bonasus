// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/session"
)

type rosterStatus uint8

const (
	rosterOpen rosterStatus = iota
	rosterAI
	rosterClosed
	rosterLocal
)

type rosterRow struct {
	status rosterStatus
	team   int
	seat   session.Seat
}

func (s rosterRow) occupied() bool { return s.status == rosterLocal || s.status == rosterAI }

type customRoster struct {
	rows         []rosterRow
	world        string
	unrestricted bool
	scenario     *session.ScenarioSetup
	localName    string
}

func newCustomRoster(m *session.MenuSetup) (*customRoster, error) {
	if m.MaxPlayers < 1 {
		return nil, errors.New("active SDK has no civilization slots")
	}
	if m.Handicap.Default < 0 || m.Handicap.Default >= len(m.Handicap.Values) {
		return nil, errors.New("active SDK has no selected human handicap")
	}
	r := &customRoster{rows: make([]rosterRow, m.MaxPlayers), unrestricted: m.AnyLeaderDefault}
	for i := range r.rows {
		r.rows[i] = rosterRow{team: i, status: rosterClosed}
	}
	r.rows[0].status = rosterLocal
	r.rows[0].seat.Handicap = m.Handicap.Values[m.Handicap.Default].Type
	return r, nil
}

func (r *customRoster) resize(world session.SetupItem) {
	if r.authored() || r.world == world.Type {
		return
	}
	r.world = world.Type
	used := 0
	for _, s := range r.rows {
		if s.occupied() {
			used++
		}
	}
	r.adjustComputers(world.Players-used, "")
}

func (r *customRoster) computers() (active, capacity int) {
	for _, row := range r.rows {
		switch row.status {
		case rosterAI:
			active++
			capacity++
		case rosterClosed:
			capacity++
		}
	}
	return active, capacity
}

func (r *customRoster) adjustComputers(delta int, handicap string) {
	if r.authored() {
		return
	}
	for i := range r.rows {
		if delta <= 0 {
			break
		}
		s := &r.rows[i]
		if s.status == rosterClosed {
			s.status = rosterAI
			if s.seat.Handicap == "" {
				s.seat.Handicap = handicap
			}
			delta--
		}
	}
	for i := len(r.rows) - 1; i >= 0 && delta < 0; i-- {
		s := &r.rows[i]
		if s.status == rosterAI {
			s.status = rosterClosed
			delta++
		}
	}
}

func (r *customRoster) visibleRows() int {
	for i := len(r.rows) - 1; i >= 0; i-- {
		if r.rows[i].status != rosterClosed {
			return min(i+2, len(r.rows))
		}
	}
	return min(1, len(r.rows))
}

func (r *customRoster) anyLeader(value bool) {
	if r.authored() || value == r.unrestricted {
		return
	}
	r.unrestricted = value
	for i := range r.rows {
		r.rows[i].seat.Leader = ""
	}
}

func (r *customRoster) seats() []session.Seat {

	if r.authored() {
		return nil
	}
	var result []session.Seat
	teams := map[int]int{}
	for _, s := range r.rows {
		if !s.occupied() {
			continue
		}
		team, seen := teams[s.team]
		if !seen {
			team = len(teams)
			teams[s.team] = team
		}
		seat := s.seat
		seat.Human = s.status == rosterLocal
		seat.Slot = len(result)
		seat.Team = &team
		result = append(result, seat)
	}
	return result
}

func (r *customRoster) authored() bool {
	return r.scenario != nil && len(r.scenario.Source.Seats) != 0
}

func (r *customRoster) locks() session.ScenarioLocks {
	if r.scenario != nil {
		return r.scenario.Locks
	}
	return session.ScenarioLocks{}
}

func newScenarioRoster(view *session.ScenarioSetup, local int) (*customRoster, error) {
	m := &view.Menu
	r, err := newCustomRoster(m)
	if err != nil {
		return nil, err
	}
	r.scenario = view
	if !r.authored() {
		if local != 0 || m.World.Default < 0 || m.World.Default >= len(m.World.Values) {
			return nil, errors.New("invalid playerless scenario setup")
		}
		if view.Locks.Handicap {
			r.rows[0].seat.Handicap = m.StandardHandicap
		}
		r.resize(m.World.Values[m.World.Default])
		return r, nil
	}
	r.rows[0] = rosterRow{status: rosterClosed}
	for _, state := range view.Source.Seats {
		i := state.Slot
		if i < 0 || i >= len(r.rows) || r.rows[i].occupied() {
			return nil, errors.New("invalid authored player slot")
		}
		names, ok := view.Names[i]
		if !ok {
			return nil, errors.New("missing authored player names")
		}
		row := rosterRow{status: rosterAI, team: state.Team, seat: session.Seat{Slot: i, Civilization: state.Civilization, Leader: state.Leader, Handicap: state.Handicap, Color: state.Color}}
		if i == local {
			row.status = rosterLocal
			r.localName = names[0]
		}
		r.rows[i] = row
	}
	if local < 0 || local >= len(r.rows) || r.rows[local].status != rosterLocal {
		return nil, errors.New("missing chosen scenario player")
	}
	return r, nil
}

func (r *customRoster) scenarioEdits(draft session.GameSetup) *session.ScenarioEdits {
	changes := &session.ScenarioEdits{PlayerNames: draft.PlayerNames, Options: draft.Options, Victories: draft.Victories}
	src := r.scenario.Source
	if draft.Speed != src.Speed {
		changes.Speed = draft.Speed
	}

	changes.AdvancedStartPoints = draft.AdvancedStartPoints
	for _, state := range src.Seats {
		row := r.rows[state.Slot]
		if row.status == rosterLocal && row.seat.Handicap != state.Handicap {
			changes.Handicap = row.seat.Handicap
		}
	}
	return changes
}

func (r *customRoster) scenarioPoints(axes session.AdvancedSettings) (int32, error) {
	v := r.scenario
	if axes.World != v.Source.World || axes.Era != v.Source.Era {
		return 0, errors.New("scenario axes changed")
	}
	if r.authored() || v.Locks.AdvancedStart || v.Source.AdvancedStartPoints != 0 {
		return v.Source.AdvancedStartPoints, nil
	}
	value, ok := v.SpeedPoints[axes.Speed]
	if !ok {
		return 0, errors.New("missing scenario game speed budget")
	}
	return value, nil
}
