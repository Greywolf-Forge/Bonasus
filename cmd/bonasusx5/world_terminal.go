//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"encoding/json"
	"errors"
	"os"
	"time"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/session"
)

type worldTerminalEntry struct {
	LocalPlayer, Turn, Slice int
}

type worldTerminalLoaded struct {
	RequestedPath, FileSHA256, Mod string
	FileBytes                      int
	Entry                          *worldTerminalEntry
}

type worldTerminalState struct {
	Turn, Slice, Elapsed, ActiveTurns                       int
	GameState, WinnerTeam, VictoryType, HumansAlive         int
	LocalPlayer, LocalTeam, Units, Cities                   int
	LocalKnown, LocalHuman, LocalAlive, LocalTurn, GameOver bool
}

type worldTerminalObservation struct {
	Type, ObservedAt, Journal, Boundary string
	Request, TransitionCause            string
	SelectedMenuID                      *int
	Loaded                              *worldTerminalLoaded
	LoadedSeatMatchesLocal              *bool
	State                               *worldTerminalState
	Outcome, ObservationError           string
}

func makeWorldTerminalObservation(loaded *worldTerminalLoaded, state *session.TurnSlice, cause error) worldTerminalObservation {
	result := worldTerminalObservation{
		Type:            "WorldTerminalObservation",
		Boundary:        "SDK main-menu request before returnMenu and teardown",
		Request:         "MainMenuRequest(empty LoadFile)",
		TransitionCause: "unknown",
		Loaded:          loaded,
		Outcome:         "unknown",
	}
	if cause != nil {
		result.ObservationError = cause.Error()
		return result
	}
	if state == nil {
		return result
	}
	result.State = &worldTerminalState{
		Turn: state.Turn, Slice: state.Slice, Elapsed: state.Elapsed, ActiveTurns: state.ActiveTurns,
		GameState: state.GameState, WinnerTeam: state.Winner, VictoryType: state.Victory, HumansAlive: state.HumansAlive,
		LocalPlayer: state.LocalPlayer, LocalTeam: state.LocalTeam, Units: state.Units, Cities: state.Cities,
		LocalKnown: state.LocalKnown, LocalHuman: state.LocalHuman, LocalAlive: state.LocalAlive,
		LocalTurn: state.LocalTurn, GameOver: state.GameOver,
	}
	if loaded != nil && loaded.Entry != nil && state.LocalKnown {
		same := loaded.Entry.LocalPlayer == state.LocalPlayer
		result.LoadedSeatMatchesLocal = &same
	}
	switch {
	case state.LocalKnown && state.LocalHuman && !state.LocalAlive:
		result.Outcome = "local-human-eliminated"
	case state.Winner >= 0:
		result.Outcome = "winner-declared-local-result-unknown"
		if state.LocalKnown && state.LocalTeam >= 0 {
			result.Outcome = "other-team-victory"
			if state.LocalTeam == state.Winner {
				result.Outcome = "local-team-victory"
			}
		}
	case state.Victory >= 0:
		result.Outcome = "victory-declared-winner-unknown"
	case state.GameOver:
		result.Outcome = "game-over-without-declared-winner"
	default:
		result.Outcome = "game-in-progress"
	}
	return result
}

func (b *worldLink) observeMainMenuTerminal(p gamecore.Provider) error {
	if b.diagnostics == nil {
		return nil
	}
	state, readErr := session.ReadTurnSlice(p)
	var observed *session.TurnSlice
	if readErr == nil {
		observed = &state
	}
	report := makeWorldTerminalObservation(b.terminalLoaded, observed, readErr)
	report.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
	report.Journal = b.diagnostics.locator()
	return errors.Join(readErr, b.diagnostics.writeWorldTerminal(report))
}

func (d *playDiagnostics) writeWorldTerminal(report worldTerminalObservation) (result error) {
	file, err := os.CreateTemp(d.directory, "world-terminal-*.json")
	if err != nil {
		return err
	}
	d.worldTerminals = append(d.worldTerminals, file.Name())
	defer func() { result = errors.Join(result, file.Close()) }()
	if err := json.NewEncoder(file).Encode(report); err != nil {
		return err
	}
	return file.Sync()
}
