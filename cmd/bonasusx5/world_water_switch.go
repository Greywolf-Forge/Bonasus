//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/session"
)

type worldWaterPreference struct {
	option             session.WorldWaterOption
	requested, applied bool
}

func (c *worldWaterPreference) selectWater(enabled bool) { c.requested = enabled }

func (b *worldLink) canChangeWater() bool {
	world := b.latest.Load()
	return world != nil && b.waterPreference.option.CanSelect(world.surface)
}

func (b *worldLink) frameWater(p gamecore.Provider, world *worldObservation) (*worldObservation, error) {
	choice := b.waterPreference
	if choice.requested == choice.applied || !b.canChangeWater() {
		return world, nil
	}
	var opt session.WorldWaterOption
	if choice.requested {
		opt = choice.option
	}
	surface, err := session.SwitchWorldWater(p, world.surface, opt)
	if err != nil {
		return nil, err
	}
	next := *world
	next.surface = surface
	next.revision++
	next.sceneRevision = next.revision
	return &next, nil
}
