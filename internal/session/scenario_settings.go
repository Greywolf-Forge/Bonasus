// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

type ScenarioEdits struct {
	Speed, Handicap     string
	AdvancedStartPoints *int32
	PlayerNames         *[4]string
	Options, Victories  map[string]bool
}

type ScenarioLocks struct {
	Speed, Handicap, Options, Victories, AdvancedStart bool
}

func scenarioLocks(names []string, controls []byte) (ScenarioLocks, error) {
	var locks ScenarioLocks
	if len(names) < len(controls) {
		return locks, errors.New("incomplete SDK scenario control family")
	}
	for i, set := range controls {
		if set == 0 {
			continue
		}
		switch names[i] {
		case "FORCECONTROL_SPEED":
			locks.Speed = true
		case "FORCECONTROL_HANDICAP":
			locks.Handicap = true
		case "FORCECONTROL_OPTIONS":
			locks.Options = true
		case "FORCECONTROL_VICTORIES":
			locks.Victories = true
		case "FORCECONTROL_ADVANCED_START":
			locks.AdvancedStart = true
		case "":
			return ScenarioLocks{}, fmt.Errorf("unnamed scenario control %d", i)
		}
	}
	return locks, nil
}

type ScenarioSetup struct {
	Menu        MenuSetup
	Source      GameSetupResult
	Locks       ScenarioLocks
	Names       map[int][4]string
	SpeedPoints map[string]int32
}

func scenarioToggles(base map[string]bool, changes map[string]bool, visible []SetupToggle, locked bool) (map[string]bool, error) {
	if len(changes) == 0 {
		return base, nil
	}
	if locked {
		return nil, errors.New("scenario controls lock this group")
	}
	next := maps.Clone(base)
	for key, on := range changes {
		if _, ok := base[key]; !ok || key == "" || !slices.ContainsFunc(visible, func(v SetupToggle) bool { return key == v.Type }) {
			return nil, fmt.Errorf("scenario choice %q is unavailable", key)
		}
		next[key] = on
	}
	return next, nil
}

func (d ScenarioEdits) accepted(base GameSetupResult, locks ScenarioLocks, options, victories []SetupToggle) (GameSetupResult, error) {
	if d.Speed != "" && locks.Speed {
		return GameSetupResult{}, errors.New("scenario locks game speed")
	}
	if d.Handicap != "" && locks.Handicap {
		return GameSetupResult{}, errors.New("scenario locks handicap")
	}
	if d.AdvancedStartPoints != nil {
		if locks.AdvancedStart || *d.AdvancedStartPoints < 0 {
			return GameSetupResult{}, errors.New("invalid or locked scenario advanced start points")
		}
		base.AdvancedStartPoints = *d.AdvancedStartPoints
	}
	if d.PlayerNames != nil {
		for _, s := range d.PlayerNames {
			if !utf8.ValidString(s) || strings.IndexByte(s, 0) >= 0 {
				return GameSetupResult{}, errors.New("invalid scenario player text")
			}
		}
	}
	var err error
	if base.Options, err = scenarioToggles(base.Options, d.Options, options, locks.Options); err != nil {
		return GameSetupResult{}, fmt.Errorf("game options: %w", err)
	}
	if base.Victories, err = scenarioToggles(base.Victories, d.Victories, victories, locks.Victories); err != nil {
		return GameSetupResult{}, fmt.Errorf("victories: %w", err)
	}
	if d.Speed != "" {
		base.Speed = d.Speed
	}
	return base, nil
}

func (s *ScenarioSetup) bindDefaults() error {
	m, g := &s.Menu, s.Source
	for _, axis := range []struct {
		field *SetupField
		name  string
	}{
		{&m.World, g.World}, {&m.Climate, g.Climate}, {&m.SeaLevel, g.SeaLevel},
		{&m.Era, g.Era}, {&m.Speed, g.Speed},
	} {
		i := slices.IndexFunc(axis.field.Values, func(item SetupItem) bool { return item.Type == axis.name })
		if i < 0 {
			return fmt.Errorf("scenario selection %q is unavailable", axis.name)
		}
		axis.field.Default = i
	}
	for _, group := range []struct {
		items  []SetupToggle
		values map[string]bool
	}{{m.Options.Choices, g.Options}, {m.Victories.Choices, g.Victories}} {
		for i := range group.items {
			item := &group.items[i]
			v, ok := group.values[item.Type]
			if !ok {
				return fmt.Errorf("missing scenario choice %q", item.Type)
			}
			item.Enabled = v
		}
	}
	m.AnyLeaderDefault = g.Options[m.AnyLeaderOption]
	m.AdvancedAxes = AdvancedSettings{World: g.World, Era: g.Era, Speed: g.Speed}
	m.AdvancedDefault = g.AdvancedStartPoints
	if m.AdvancedOption == "" {
		s.Locks.AdvancedStart = true
	}
	return nil
}
