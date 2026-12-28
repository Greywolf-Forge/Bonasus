// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"math"
)

type ScenarioMetadata struct {
	Path, Mod                   string
	Game, Players               []int32
	Owners                      []int
	Names                       []string
	Slots, Width, Height, Plots int
	Descriptor                  bool
	ReadPlots                   int
}

func (m ScenarioMetadata) HasAuthoredPlayers() bool {
	for i := 0; i+8 < len(m.Players); i += 9 {
		if m.Players[i] != -1 && m.Players[i+2] != -1 {
			return true
		}
	}
	return false
}

func (m ScenarioMetadata) validateOwners() error {
	for _, i := range m.Owners {
		if i < 0 || i >= m.Slots || i >= len(m.Players)/9 {
			return fmt.Errorf("scenario owner %d outside the selected SDK player tuples", i)
		}
		row := m.Players[i*9:]
		if row[0] < 0 || row[2] < 0 {
			return fmt.Errorf("scenario city or unit references inactive player %d (civilization %d, leader %d in selected SDK)", i, row[0], row[2])
		}
	}
	return nil
}

func scenarioFlags(values *[]int32, count int) ([]byte, error) {
	v := *values
	if count < 0 || len(v) == 0 || v[0] < 0 || int64(v[0]) > int64(len(v)-1) {
		return nil, errors.New("invalid WorldBuilder option group")
	}
	n := int(v[0])
	enabled := make([]byte, count)
	for _, id := range v[1 : n+1] {
		if id < 0 || int(id) >= count {
			return nil, fmt.Errorf("scenario option %d outside active family of %d", id, count)
		}
		enabled[id] = 1
	}
	*values = v[n+1:]
	return enabled, nil
}

type scenarioLimits struct {
	era, speed, calendars          int32
	options, multiplayer, controls int
	permanent                      []bool
}

type scenarioGame struct {
	world, climate, sea, era, speed, calendar    int32
	options, multiplayer, controls, victories    []byte
	turn, maxTurns, elimination, advanced, score int32
}

func decodeScenarioGame(values []int32, limits scenarioLimits) (scenarioGame, error) {
	if len(values) < 6 {
		return scenarioGame{}, errors.New("missing initial scenario game settings")
	}
	g := scenarioGame{
		world: values[0], climate: values[1], sea: values[2],
		era: values[3], speed: values[4], calendar: values[5],
	}
	if g.era == -1 {
		g.era = limits.era
	}
	if g.speed == -1 {
		g.speed = limits.speed
	}
	if g.calendar < 0 || g.calendar >= limits.calendars {
		return scenarioGame{}, errors.New("scenario calendar outside active SDK")
	}
	values = values[6:]
	for _, list := range []struct {
		count int
		flags *[]byte
	}{
		{limits.options, &g.options},
		{limits.multiplayer, &g.multiplayer},
		{limits.controls, &g.controls},
		{len(limits.permanent), &g.victories},
	} {
		var err error
		*list.flags, err = scenarioFlags(&values, list.count)
		if err != nil {
			return scenarioGame{}, err
		}
	}
	if len(values) != 5 {
		return scenarioGame{}, errors.New("missing final scenario game settings")
	}
	for _, n := range values {
		if n < 0 {
			return scenarioGame{}, errors.New("negative scenario game setting")
		}
	}
	g.turn, g.maxTurns, g.elimination, g.advanced, g.score = values[0], values[1], values[2], values[3], values[4]
	if int64(g.turn)+int64(g.maxTurns) > math.MaxInt32 {
		return scenarioGame{}, errors.New("scenario end turn outside signed SDK range")
	}

	explicit := false
	for i, permanent := range limits.permanent {
		if permanent {
			g.victories[i] = 1
		} else if g.victories[i] != 0 {
			explicit = true
		}
	}
	if !explicit {
		for i := range g.victories {
			g.victories[i] = 1
		}
	}
	return g, nil
}
