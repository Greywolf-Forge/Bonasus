//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

type PlotRegionReceiver func(gamecore.Provider, uint32, *terrain.PlotRegionRequest) (terrain.PlotRegionReply, error)

func (h *services) requestPlotRegion(p gamecore.Provider, b *entityBinding, q *terrain.PlotRegionRequest) (reply terrain.PlotRegionReply, err error) {
	if b == nil {
		return reply, errors.New("Plot region lacks its SDK Parent")
	}
	if err := b.requirePlotContinuation(); err != nil {
		return reply, err
	}
	defer func() {
		if b.plotFailure == nil && err != nil {
			b.plotFailure = err
		}
		if b.plotFailure != nil {
			err = b.plotFailure
		}
	}()
	body, epoch := b.PlotBody, h.render.epoch
	check := func(phase plotRebuildPhase) error {
		if err := Check(p); err != nil {
			return err
		}
		client := activeClient.Load()
		r := &h.entities
		if client == nil || client.host != h || !h.render.live || h.render.epoch != epoch ||
			h.render.plotRegion == nil || q == nil || q.Local || b.Kind != PlotParentEntity ||
			b.Removed || b.sdk == 0 || body == nil || b.PlotBody != body || body.Serial != b.Serial ||
			q.Serial != b.Serial || body.RegionRequest != q || b.plotRebuild != phase ||
			r.byHolder[r.plotHolders[q.Serial]] != b || r.byHolder[r.bySDK[b.sdk]] != b ||
			len(r.plotQueue) == 0 || r.plotQueue[0] != q {
			return errors.New("Plot region lost its exact SDK/presentation continuation")
		}
		return nil
	}
	if err = check(plotPlacementPending); err != nil {
		return reply, err
	}

	b.plotRebuild = plotRegionQuerying
	reply, err = h.render.plotRegion(p, epoch, q)
	if b.plotFailure != nil {
		return reply, b.plotFailure
	}
	if err != nil {
		return reply, err
	}
	if err = check(plotRegionQuerying); err != nil {
		return reply, err
	}
	if reply.Request != q {
		return reply, errors.New("Plot region reply differs from its borrowed request")
	}
	b.plotRebuild = plotPlacementPending
	return reply, nil
}
