//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

type PlotActorChangesReceiver func(gamecore.Provider, terrain.PlotActorChanges) error

func (h *services) applyPlotActorChanges(p gamecore.Provider, b *entityBinding, changes []*nap.CurrentActorGraphChange) error {
	if err := Check(p); err != nil {
		return err
	}
	client := activeClient.Load()
	if client == nil || client.host != h || !h.render.live || h.render.plotActorChanges == nil {
		return errors.New("Plot graph change lost its actual SDK/presentation binding")
	}
	if b == nil || b.PlotBody == nil || b.PlotBody.Serial != b.Serial ||
		b.PlotBody.Published == nil || b.PlotBody.Published.Current == nil || len(changes) == 0 {
		return errors.New("Plot graph change lacks its actual published parent")
	}
	return h.render.plotActorChanges(p, terrain.PlotActorChanges{
		Incarnation: h.render.epoch, Serial: b.Serial, Generation: b.PlotBody.Generation,
		Publication: b.PlotBody.Published.Current, Changes: changes,
	})
}
