//go:build bts319 && linux && amd64 && cgo

package app

import (
	"errors"
	"path/filepath"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
)

func (r NewGame) StartScenario(p gamecore.Provider, rt *script.Runtime, c *assets.Catalog, path string, seat int, use func(*World) error) (w World, err error) {
	m, e := rt.ReadScenario(path)
	if e != nil {
		return w, e
	}
	return r.StartSelectedScenario(p, rt, c, m, seat, use)
}

func (r NewGame) StartSelectedScenario(p gamecore.Provider, rt *script.Runtime, c *assets.Catalog, m script.ScenarioMetadata, seat int, use func(*World) error) (w World, err error) {
	if r.Through != GameStart && r.Through != Final {
		return w, errors.New("scenario startup needs a complete new world")
	}
	err = session.WithScenario(p, c, filepath.Base(m.Path), func() error {
		applied, e := session.ConfigureScenario(p, m, seat, r.Setup)
		if e != nil {
			return e
		}
		w.Setup = &applied
		if r.AfterSetup != nil {
			if e = r.AfterSetup(); e != nil {
				return e
			}
		}
		if e = record(p, session.InitializeGame, &w.Game); e != nil {
			return e
		}
		if e = record(p, session.InitializePlayers, &w.Players); e != nil {
			return e
		}
		grid, e := session.ApplyScenarioMap(p, func() error { return rt.ApplyScenario(m, "map") })
		if e != nil {
			return e
		}
		w.Layout = &grid
		if m.Descriptor && (grid.Width != m.Width || grid.Height != m.Height) {
			return errors.New("scenario rebuild disagrees with selected source dimensions")
		}
		w.Relations, e = session.InitializeDiplomacy(p)
		if e != nil {
			return e
		}
		authored := m.HasAuthoredPlayers()
		phase := "starts"
		if authored {
			phase = "items"
		}
		items, e := session.ApplyScenarioItems(p, authored, func() error { return rt.ApplyScenario(m, phase) })
		if e != nil {
			return e
		}
		w.Starts = &items
		if e = record(p, session.FinalizeWorld, &w.Final); e != nil {
			return e
		}
		if r.Through == GameStart {
			if e = record(p, session.PrepareTurn, &w.Entry); e != nil {
				return e
			}
			if e = record(p, session.ReportGameStart, &w.StartEvent); e != nil {
				return e
			}
		}
		if use != nil {
			return use(&w)
		}
		return nil
	})
	return w, err
}
