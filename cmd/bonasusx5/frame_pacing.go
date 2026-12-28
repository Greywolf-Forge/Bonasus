//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"sync/atomic"
	"time"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/userprofile"
)

const menuFramePeriod = time.Second / 60

type framePacing struct {
	profile atomic.Pointer[userprofile.Pacing]

	uncapped, noVSync bool
}

func (p *framePacing) publish(selected userprofile.Pacing) { p.profile.Store(&selected) }

func (p *framePacing) selected(settings *presentation.EngineSettings) (userprofile.Pacing, bool, error) {
	pacing := userprofile.DefaultPacing()
	selected := p.profile.Load()
	if selected != nil {
		pacing = *selected
	}
	var err error
	pacing.Limit, err = settings.MapFrameLimit(pacing.Limit, p.uncapped)
	if p.noVSync {
		pacing.VSync = false
	}
	return pacing, selected != nil, err
}

func (p *framePacing) apply(w interface{ SetVSync(bool) error }, settings *presentation.EngineSettings) (int, error) {
	pacing, bound, err := p.selected(settings)
	if err != nil {
		return 0, err
	}
	if bound {
		err = w.SetVSync(pacing.VSync)
	}
	return pacing.Limit, err
}

func framePeriod(limit int, liveMap bool) time.Duration {
	if !liveMap || limit <= 0 {
		return menuFramePeriod
	}
	return time.Second / time.Duration(limit)
}
