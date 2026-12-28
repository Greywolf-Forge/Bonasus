//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

type unitFrameMainCamera struct {
	begin *unitFrameBegin
	frame presentation.UnitFrame
}

func (b *worldLink) bindCurrentPlotCamera(p gamecore.Provider, frame presentation.UnitFrame) error {
	if b == nil || !b.unitFrameRunning || b.unitFrameBegin == nil || !b.unitFrameBegin.acknowledged {
		return errors.New("Plot camera requires an actually acknowledged Engine frame BEGIN")
	}
	begin := b.unitFrameBegin
	world, entry := begin.world, begin.frame
	if frame.Incarnation == 0 || frame.Incarnation != entry.Incarnation ||
		frame.Ordinal == 0 || frame.Ordinal != entry.Ordinal ||
		world == nil || world.surface == nil || world.unitIncarnation != frame.Incarnation {
		return errors.New("Plot camera lacks its exact borrowed Engine frame")
	}
	call := &unitFrameMainCamera{begin: begin, frame: frame}
	if err := b.waitPlotRetirement(plotRetirementRequest{
		mainCamera: call, reply: make(chan error, 1),
	}, b.plotCallbackReceivers(p)); err != nil {
		return err
	}
	if !b.unitFrameRunning || b.unitFrameBegin != begin || !begin.acknowledged ||
		begin.frame != entry || begin.world != world {
		return errors.New("Plot camera ACK lost its exact suspended Engine frame")
	}
	begin.globalsBorrowed = silvestris.X2() && begin.cpu != nil
	return nil
}

func (b *worldLink) answerCurrentPlotCamera(request plotRetirementRequest, pending *pendingSceneFrame, observed *worldObservation, land *window.Land) (err error) {
	if request.reply == nil {
		return errors.New("Plot camera lacks its actual reply")
	}
	defer func() {
		if pending != nil {
			if pending.failure != nil {
				err = pending.failure
			} else if err != nil {
				pending.failure = err
			}
		}
		request.reply <- err
	}()
	if pending != nil && pending.failure != nil {
		return pending.failure
	}
	if b == nil || b.rendererDrawingStopped {
		return errors.New("stopped WORLD cannot bind a Plot camera")
	}
	call := request.mainCamera
	if call == nil || request.beginFrame != nil || request.region != nil || request.pose != nil ||
		request.materialize != nil || request.carriesActorChanges() || request.stopWorldDrawing ||
		request.value != (terrain.PlotRetirement{}) {
		return errors.New("Plot camera mixes publication operations")
	}
	begin, frame := call.begin, call.frame
	if begin == nil || !begin.acknowledged || pending == nil || pending.begin != begin ||
		!pending.started || pending.entered || pending.frame != begin.frame ||
		frame.Incarnation == 0 || frame.Incarnation != begin.frame.Incarnation ||
		frame.Ordinal == 0 || frame.Ordinal != begin.frame.Ordinal ||
		begin.world == nil || begin.world.surface == nil || begin.world.unitIncarnation != frame.Incarnation ||
		observed != begin.world {
		return errors.New("Plot camera differs from its suspended Engine frame")
	}

	if worldPlotPoseDomain != terrain.PlotPoseSource {
		return nil
	}
	if err := land.BindCurrentPlotCamera(frame); err != nil {
		return err
	}
	begin.cpu, err = land.BorrowPlotFrameCPU(begin.world.surface, frame)
	return err
}
