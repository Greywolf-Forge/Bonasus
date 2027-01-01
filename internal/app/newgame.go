//go:build bts319 && linux && amd64 && cgo

package app

import (
	"errors"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
)

type Phase uint8

const (
	Game Phase = iota
	Map
	Terrain
	Elements
	Diplomacy
	InitialItems
	Final
	TurnEntry
	GameStart
)

type NewGame struct {
	OnInitProgress func(presentation.LoadingPhase)                     `json:"-"`
	OnAutoSave     func(map[string]bool, session.AutoSaveMoment) error `json:"-"`

	AfterSetup                 func() error `json:"-"`
	Setup                      session.GameSetup
	MapScript                  string
	WithPlayers, InspectLayout bool
	Through                    Phase
}

type World struct {
	Setup        *session.GameSetupResult  `json:",omitempty"`
	Map          *session.MapSettings      `json:",omitempty"`
	Game         *session.GameState        `json:",omitempty"`
	Players      *session.RosterState      `json:",omitempty"`
	Layout       *session.Layout           `json:",omitempty"`
	Terrain      *session.Terrain          `json:",omitempty"`
	WithElements *session.Terrain          `json:",omitempty"`
	Relations    []session.TeamRelations   `json:",omitempty"`
	Starts       *session.InitialItems     `json:",omitempty"`
	Final        *session.FinalWorld       `json:",omitempty"`
	Entry        *session.TurnEntry        `json:",omitempty"`
	StartEvent   *session.GameStartReceipt `json:",omitempty"`
}

func (r NewGame) Start(p gamecore.Provider, rt *script.Runtime, c *assets.Catalog, use func(*World) error) (World, error) {
	var result World
	if r.Through > GameStart || r.InspectLayout && r.Through >= Map {
		return result, errors.New("invalid map startup phase or competing layout request")
	}
	if r.MapScript == "" && (r.Through != Game || r.WithPlayers || r.InspectLayout) {
		return result, errors.New("players and map initialization require a selected map")
	}
	setup, err := session.ConfigureNewGame(p, r.Setup)
	if err != nil {
		return result, err
	}
	result.Setup = &setup
	if r.AfterSetup != nil {
		if err = r.AfterSetup(); err != nil {
			return result, err
		}
	}
	if r.MapScript == "" {
		return result, nil
	}
	err = rt.WithMap(c, r.MapScript, func(mapSettings session.MapSettings) error {
		if err := rt.PrepareMapOptions(&mapSettings, r.Setup.MapOptions); err != nil {
			return err
		}
		result.Map = &mapSettings
		if err := r.initialize(p, &result); err != nil {
			return err
		}
		if use != nil {
			return use(&result)
		}
		return nil
	})
	return result, err
}

func record[T any](p gamecore.Provider, run func(gamecore.Provider) (T, error), out **T) error {
	v, err := run(p)
	if err == nil {
		*out = &v
	}
	return err
}

func (r NewGame) initialize(p gamecore.Provider, w *World) error {
	if r.OnInitProgress != nil {
		r.OnInitProgress(presentation.LoadGraphics)
	}
	if err := record(p, session.InitializeGame, &w.Game); err != nil {
		return err
	}
	if r.WithPlayers || r.Through >= Elements {
		if r.OnInitProgress != nil {
			r.OnInitProgress(presentation.LoadPlayers)
		}
		if err := record(p, session.InitializePlayers, &w.Players); err != nil {
			return err
		}
	}
	if r.InspectLayout {
		return record(p, session.InspectMapLayout, &w.Layout)
	}
	if r.Through < Map {
		return nil
	}
	if r.OnInitProgress != nil {
		r.OnInitProgress(presentation.LoadMap)
	}
	if err := record(p, session.InitializeMap, &w.Layout); err != nil {
		return err
	}
	if r.Through < Terrain {
		return nil
	}
	if err := record(p, session.GenerateTerrain, &w.Terrain); err != nil {
		return err
	}
	if w.Terrain.Rebuilt != nil {
		w.Layout = w.Terrain.Rebuilt
	}
	if r.Through < Elements {
		return nil
	}
	if err := record(p, session.AddMapElements, &w.WithElements); err != nil {
		return err
	}
	if w.WithElements.Rebuilt != nil {
		w.Layout = w.WithElements.Rebuilt
	}
	if r.Through < Diplomacy {
		return nil
	}
	var err error
	w.Relations, err = session.InitializeDiplomacy(p)
	if err != nil || r.Through < InitialItems {
		return err
	}
	if err = record(p, session.InitializeItems, &w.Starts); err != nil || r.Through < Final {
		return err
	}
	return r.finish(p, w)
}

func (r NewGame) finish(p gamecore.Provider, w *World) error {
	start := func() error {
		if err := record(p, session.FinalizeWorld, &w.Final); err != nil || r.Through < TurnEntry {
			return err
		}
		if err := record(p, session.PrepareTurn, &w.Entry); err != nil || r.Through < GameStart {
			return err
		}
		if err := record(p, session.ReportGameStart, &w.StartEvent); err != nil {
			return err
		}
		w.Final.FinalInitialized = w.StartEvent.FinalInitialized
		return nil
	}
	if r.OnAutoSave == nil {
		return start()
	}
	return session.WithAutoSave(p, func(moment session.AutoSaveMoment) error {
		return r.OnAutoSave(w.Setup.Options, moment)
	}, start)
}
