//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

type plotRegionCall struct {
	construction *worldPlotConstruction
	surface      *terrain.Surface
	begin        *unitFrameBegin
	epoch        uint32
	request      *terrain.PlotRegionRequest
	result       terrain.PlotRegionReply
}

func (b *worldLink) queryPlotRegion(p gamecore.Provider, epoch uint32, q *terrain.PlotRegionRequest) (terrain.PlotRegionReply, error) {
	var empty terrain.PlotRegionReply
	if scope, surface, err := b.borrowPlotConstruction(epoch); err != nil {
		return empty, err
	} else if scope != nil {
		return b.queryConstructedPlotRegion(p, scope, surface, epoch, q)
	}
	if b == nil || !b.unitFrameRunning || b.unitFrameBegin == nil || !b.unitFrameBegin.acknowledged {
		return empty, errors.New("Plot region requires an actually acknowledged Engine frame BEGIN")
	}
	begin := b.unitFrameBegin
	if epoch == 0 || begin.frame.Incarnation != epoch || begin.world == nil ||
		begin.world.surface == nil || begin.world.unitIncarnation != epoch || q == nil || q.Local {
		return empty, errors.New("Plot region lacks its exact borrowed frame and request")
	}
	call := &plotRegionCall{begin: begin, epoch: epoch, request: q}
	err := b.waitPlotRetirement(plotRetirementRequest{region: call, reply: make(chan error, 1)}, b.plotCallbackReceivers(p))
	if err != nil {
		return call.result, err
	}
	if !b.unitFrameRunning || b.unitFrameBegin != begin || !begin.acknowledged || call.result.Request != q {
		return call.result, errors.New("Plot region ACK lost its exact frame or request")
	}
	return call.result, nil
}

func (b *worldLink) answerPlotRegion(request plotRetirementRequest, pending *pendingSceneFrame, observed *worldObservation, land *window.Land) (err error) {
	if request.reply == nil {
		return errors.New("Plot region lacks its actual reply")
	}
	defer func() {
		if call := request.region; call != nil && call.construction != nil {
			err = call.construction.retain(err)
		}
		request.reply <- err
	}()
	if b == nil || b.rendererDrawingStopped {
		return errors.New("stopped WORLD cannot answer a Plot region")
	}
	call := request.region
	if call == nil || request.beginFrame != nil || request.mainCamera != nil || request.pose != nil || request.materialize != nil || request.carriesActorChanges() || request.stopWorldDrawing ||
		request.value != (terrain.PlotRetirement{}) {
		return errors.New("Plot region mixes publication operations")
	}
	if call.construction != nil {
		return b.answerConstructedPlotRegion(call, pending, observed, land)
	}
	if call.surface != nil {
		return errors.New("Plot region mixes cold and frame payloads")
	}
	begin := call.begin
	if begin == nil || pending == nil || pending.begin != begin || !pending.started ||
		pending.entered || pending.failure != nil || pending.frame != begin.frame ||
		call.epoch == 0 || begin.frame.Incarnation != call.epoch || begin.frame.Ordinal == 0 ||
		begin.world == nil || begin.world.surface == nil || begin.world.unitIncarnation != call.epoch ||
		observed != begin.world || call.request == nil || call.request.Local {
		return errors.New("Plot region differs from its suspended Engine frame")
	}
	call.result, err = land.PlotRegion(begin.world.surface, call.request)
	return err
}
