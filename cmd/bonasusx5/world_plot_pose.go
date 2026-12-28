//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

const worldPlotPoseDomain = terrain.PlotPoseSource

type plotPoseCall struct {
	construction *worldPlotConstruction
	surface      *terrain.Surface
	begin        *unitFrameBegin
	request      terrain.PlotPoseRequest
}

func (b *worldLink) posePlotParent(p gamecore.Provider, request terrain.PlotPoseRequest) error {
	if scope, surface, err := b.borrowPlotConstruction(request.Incarnation); err != nil {
		return err
	} else if scope != nil {
		return b.poseConstructedPlotParent(p, scope, surface, request)
	}
	if b == nil || !b.unitFrameRunning || b.unitFrameBegin == nil || !b.unitFrameBegin.acknowledged {
		return errors.New("Plot POSE requires an actually acknowledged Engine frame BEGIN")
	}
	begin := b.unitFrameBegin
	world, frame := begin.world, begin.frame
	if request.Incarnation == 0 || frame.Incarnation != request.Incarnation || frame.Ordinal == 0 ||
		world == nil || world.surface == nil || world.unitIncarnation != request.Incarnation ||
		request.Serial == 0 || !request.ValidShape() ||
		request.FrameOperation() && request.FrameOrdinal != frame.Ordinal {
		return errors.New("Plot POSE lacks its exact borrowed frame and segment")
	}
	if begin.cpu != nil && (request.FrameOperation() || request.Phase == terrain.PlotPoseBase) {
		return begin.cpu.Apply(world.surface, request)
	}
	call := &plotPoseCall{begin: begin, request: request}
	if err := b.waitPlotRetirement(plotRetirementRequest{pose: call, reply: make(chan error, 1)}, b.plotCallbackReceivers(p)); err != nil {
		return err
	}
	if !b.unitFrameRunning || b.unitFrameBegin != begin || !begin.acknowledged ||
		begin.frame != frame || begin.world != world {
		return errors.New("Plot POSE ACK lost its exact suspended Engine frame")
	}
	return nil
}

func (b *worldLink) answerPlotPose(request plotRetirementRequest, pending *pendingSceneFrame, observed *worldObservation, land *window.Land) (err error) {
	if request.reply == nil {
		return errors.New("Plot POSE lacks its actual reply")
	}
	defer func() {
		if call := request.pose; call != nil && call.construction != nil {
			err = call.construction.retain(err)
		}
		request.reply <- err
	}()
	if b == nil || b.rendererDrawingStopped {
		return errors.New("stopped WORLD cannot answer Plot POSE")
	}
	call := request.pose
	if call == nil || request.beginFrame != nil || request.mainCamera != nil || request.region != nil || request.materialize != nil ||
		request.carriesActorChanges() || request.stopWorldDrawing || request.value != (terrain.PlotRetirement{}) {
		return errors.New("Plot POSE mixes publication operations")
	}
	if call.construction != nil {
		return b.answerConstructedPlotPose(call, pending, observed, land)
	}
	if call.surface != nil {
		return errors.New("Plot POSE mixes cold and frame payloads")
	}
	begin := call.begin
	q := call.request
	if begin == nil || pending == nil || pending.begin != begin || !pending.started ||
		pending.entered || pending.failure != nil || pending.frame != begin.frame ||
		q.Incarnation == 0 || begin.frame.Incarnation != q.Incarnation || begin.frame.Ordinal == 0 ||
		begin.world == nil || begin.world.surface == nil || begin.world.unitIncarnation != q.Incarnation ||
		observed != begin.world || q.Serial == 0 || !q.ValidShape() ||
		q.FrameOperation() && q.FrameOrdinal != begin.frame.Ordinal {
		return errors.New("Plot POSE differs from its suspended Engine frame")
	}
	return land.AdvancePlotParent(begin.world.surface, q)
}
