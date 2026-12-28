//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

func (r plotRetirementRequest) carriesActorChanges() bool {
	return r.changes != nil || r.world != nil
}

func checkPlotActorChangesWorld(changes terrain.PlotActorChanges, world *worldObservation) error {
	if world == nil || world.surface == nil || changes.Incarnation == 0 ||
		world.unitIncarnation != changes.Incarnation || changes.Serial == 0 ||
		changes.Publication == nil || changes.Publication.Parent == nil || len(changes.Changes) == 0 {
		return errors.New("Plot graph change lacks its completed exact WORLD publication")
	}
	for _, change := range changes.Changes {
		if change == nil {
			return errors.New("Plot graph change contains a NULL captured revision")
		}
	}
	found := 0
	for body := range world.surface.PlotOwnerIdentities() {
		if body.Serial != changes.Serial {
			continue
		}
		found++
		if body.Generation != changes.Generation || body.Current != changes.Publication {
			return errors.New("Plot graph change differs from its published WORLD owner")
		}
	}
	if found != 1 {
		return errors.New("Plot graph change requires one exact published WORLD owner")
	}
	return nil
}

func (b *worldLink) applyPlotActorChanges(p gamecore.Provider, changes terrain.PlotActorChanges) error {
	if b == nil {
		return errors.New("Plot graph change has no WORLD transport")
	}
	world := b.latest.Load()
	if err := checkPlotActorChangesWorld(changes, world); err != nil {
		return err
	}

	return b.waitPlotRetirement(plotRetirementRequest{
		changes: &changes, world: world, reply: make(chan error, 1),
	}, b.plotCallbackReceivers(p))
}

func (b *worldLink) answerPlotActorChanges(request plotRetirementRequest, materialize func(*worldObservation) error) (err error) {
	if request.reply == nil {
		return errors.New("Plot graph request has no actual reply")
	}
	defer func() { request.reply <- err }()
	if b == nil || b.rendererDrawingStopped {
		return errors.New("stopped WORLD cannot apply a Plot graph change")
	}
	if request.beginFrame != nil || request.mainCamera != nil || request.region != nil || request.pose != nil || request.materialize != nil || request.changes == nil || request.world == nil || request.stopWorldDrawing ||
		request.value != (terrain.PlotRetirement{}) {
		return errors.New("Plot graph request mixes publication operations")
	}
	if err = checkPlotActorChangesWorld(*request.changes, request.world); err != nil {
		return err
	}
	if materialize == nil {
		return errors.New("Plot graph request has no active WORLD materializer")
	}
	if err = materialize(request.world); err != nil {
		return err
	}
	return b.plotPublications.ApplyActorChanges(*request.changes)
}
