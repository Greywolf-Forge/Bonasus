//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"fmt"
	"os"
	"sync/atomic"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

type playProgress interface {
	begin(gamecore.Provider, session.TurnSlice) error
	advance(gamecore.Provider, session.TurnSlice) error
	finish(session.TurnSlice) error
	ended(session.TurnSlice) bool
}

var newPlayProgress func(int) playProgress

type campaignHUD struct {
	turn     int
	revision uint64
}

type graphicalCampaign struct {
	target    int
	presented atomic.Int64
	hud       atomic.Pointer[campaignHUD]
	progress  playProgress
	started   bool

	pending hudDrawSample
}

func (a *graphicalCampaign) allow(p gamecore.Provider, state session.TurnSlice) (bool, error) {
	if a.presented.Load() != int64(state.Turn)+1 {
		return false, nil
	}
	if !a.started {
		if err := a.progress.begin(p, state); err != nil {
			return false, err
		}
		a.started = true
	}
	if a.progress.ended(state) {
		return false, fmt.Errorf("game ended before requested turn at T%d", state.Turn)
	}
	return state.Turn < a.target, nil
}

func (a *graphicalCampaign) markHUD(turn int, frame *gfc.Frame) {
	if frame == nil {
		return
	}
	if last := a.hud.Load(); last == nil || last.turn != turn {
		a.hud.Store(&campaignHUD{turn: turn, revision: frame.Revision()})
	}
}

func (a *graphicalCampaign) beforeDraw(turn int, draw window.DrawProgress, frame *gfc.Frame) {
	if a.presented.Load() == int64(turn)+1 || a.pending.Begun != 0 || draw.Begun <= draw.Completed {
		return
	}
	hud := a.hud.Load()
	if hud == nil || hud.turn != turn || frame == nil || frame.Revision() < hud.revision {
		return
	}
	a.pending.Turn, a.pending.Begun, a.pending.HUDRevision = turn, draw.Begun, frame.Revision()
	a.pending.TimeText, a.pending.TimeShown = frame.MainRootText("TimeText")
}

func (a *graphicalCampaign) afterDraw(turn int, completed, frame uint64) (bool, error) {
	if a.pending.Begun == 0 || completed < a.pending.Begun {
		return false, nil
	}
	if turn != a.pending.Turn || turn > a.target {
		return false, fmt.Errorf("unexpected campaign DRAW T%d, pending T%d, target T%d", turn, a.pending.Turn, a.target)
	}
	if last := a.presented.Load(); last != 0 && last != int64(turn) {
		return false, errors.New("campaign skipped a graphical turn")
	}
	fmt.Fprintf(os.Stderr, "campaign DRAW turn=%d completed=%d frame=%d hud=%d timeShown=%t time=%q\n", turn, completed, frame, a.pending.HUDRevision, a.pending.TimeShown, a.pending.TimeText)
	a.pending = hudDrawSample{}
	a.presented.Store(int64(turn) + 1)
	return turn == a.target, nil
}
