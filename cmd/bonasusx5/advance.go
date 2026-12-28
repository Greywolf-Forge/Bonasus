//go:build bts319 && linux && amd64 && cgo

package main

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/app"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/session"
)

type gameAdvance struct {
	LastEffect     *session.TriggeredEffect `json:",omitempty"`
	Sound          session.SoundActivity
	Random         session.RandomState
	HUD            []session.HUDMessage `json:",omitempty"`
	Updates, Turns int
	Last           session.TurnSlice
}

func advanceGame(p gamecore.Provider, w *app.World, slices, aiTurns int) (*gameAdvance, error) {
	if w.Entry == nil || w.Players == nil {
		return nil, errors.New("update requires initialized players and turn entry")
	}
	human := false
	for _, player := range w.Players.Players {
		human = human || player.Alive && player.Human
	}
	return advanceFrom(p, w.Entry.Turn, human, slices, aiTurns)
}

func advanceFrom(p gamecore.Provider, start int, human bool, slices, aiTurns int) (*gameAdvance, error) {
	if slices < 0 || aiTurns < 0 || slices == 0 && aiTurns == 0 {
		return nil, errors.New("update requires positive slices or a target turn count")
	}
	if aiTurns > 0 && start > math.MaxInt32-aiTurns {
		return nil, errors.New("target turn exceeds the SDK range")
	}
	current, err := session.ReadTurnSlice(p)
	if err != nil {
		return nil, err
	}
	if aiTurns > 0 && human {

		if _, err = session.AutoPlay(p, current.LocalPlayer, aiTurns); err != nil {
			return nil, err
		}
		if current, err = session.ReadTurnSlice(p); err != nil {
			return nil, err
		}
		if !current.LocalAlive {
			return nil, errors.New("the active rules retire the player when autoplay starts; use --slices for this game")
		}
	}
	r := &gameAdvance{Last: current}
	stop := func(v session.TurnSlice) bool { return v.GameOver || aiTurns > 0 && v.HasVictory() }
	for !stop(r.Last) && (slices == 0 || r.Updates < slices) {
		if _, err := session.DrainMessages(p); err != nil {
			return nil, err
		}
		next, err := session.UpdateGame(p)
		if err != nil {
			return nil, err
		}
		messages, err := session.TakeHUDMessages(p)
		if err != nil {
			return nil, err
		}
		r.HUD = append(r.HUD, messages...)
		r.Updates++
		r.Turns = next.Turn - start
		r.Last = next
		if aiTurns > 0 && r.Turns >= aiTurns {
			break
		}
	}
	if aiTurns > 0 && r.Turns < aiTurns && !stop(r.Last) {
		return nil, fmt.Errorf("simulation advanced %d of %d turns within %d requested updates", r.Turns, aiTurns, slices)
	}
	if r.Random, err = session.ReadRandomState(p); err != nil {
		return nil, err
	}
	if r.LastEffect, err = session.ReadLastEffect(p); err != nil {
		return nil, err
	}
	r.Sound, err = session.ReadSoundActivity(p)
	return r, err
}
