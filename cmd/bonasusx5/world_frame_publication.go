//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

func (v *worldObservation) needsFrameCapture(state session.TurnSlice, camera *session.CameraTarget, incarnation uint32, mark uint64) bool {
	return v == nil || v.sceneRevision == 0 || v.unitIncarnation != incarnation ||
		v.sourceVisualRevision != state.VisualRevision || v.sourceMotionCount != state.MotionCount ||
		v.turn != state.Turn || v.localTurn != state.LocalTurn || v.camera != camera || v.unitMark != mark
}

type unitFrameBegin struct {
	cpu             *window.PlotFrameCPU
	globalsBorrowed bool
	acknowledged    bool
	frame           presentation.UnitFrame
	world           *worldObservation
}

func (b *worldLink) beginUnitFrame(p gamecore.Provider, frame presentation.UnitFrame) error {
	if b == nil || !b.unitFrameRunning || b.unitFrameBegin != nil {
		return errors.New("Engine frame BEGIN lacks its sole active SDK scope")
	}
	world := b.latest.Load()
	if world == nil || world.surface == nil || frame.Incarnation == 0 || frame.Ordinal == 0 ||
		world.unitIncarnation != frame.Incarnation {
		return errors.New("Engine frame BEGIN lacks its completed WORLD")
	}
	begin := &unitFrameBegin{frame: frame, world: world}
	if !frame.RenderInterfaceOnly || frame.CaptureWorld {
		next, err := b.frameWater(p, world)
		if err != nil {
			return err
		}
		begin.world = next
	}
	b.unitFrameBegin = begin
	if err := b.waitPlotRetirement(plotRetirementRequest{
		beginFrame: begin, reply: make(chan error, 1),
	}, b.plotCallbackReceivers(p)); err != nil {
		return err
	}
	begin.acknowledged = true
	if begin.world != world {
		if !b.latest.CompareAndSwap(world, begin.world) {
			return errors.New("WORLD changed during water material selection")
		}
		b.waterPreference.applied = b.waterPreference.requested
	}
	return nil
}

func (b *worldLink) answerUnitFrameBegin(request plotRetirementRequest, pending *pendingSceneFrame, materialize func(*worldObservation) error) (err error) {
	if request.reply == nil {
		return errors.New("Engine frame BEGIN lacks its actual reply")
	}
	defer func() { request.reply <- err }()
	if b == nil || b.rendererDrawingBlocked() {
		return errors.New("blocked WORLD cannot begin an Engine frame")
	}
	begin := request.beginFrame
	if begin == nil || request.mainCamera != nil || request.region != nil || request.pose != nil || request.materialize != nil || request.stopWorldDrawing || request.carriesActorChanges() ||
		request.value != (terrain.PlotRetirement{}) {
		return errors.New("Engine frame BEGIN mixes publication operations")
	}
	if pending == nil || pending.begin != nil || pending.started || pending.entered || pending.failure != nil ||
		begin.frame != pending.frame || begin.frame.Incarnation == 0 || begin.frame.Ordinal == 0 ||
		begin.world == nil || begin.world.surface == nil || begin.world.unitIncarnation != begin.frame.Incarnation {
		return errors.New("Engine frame BEGIN differs from its queued Window frame")
	}
	if materialize == nil {
		return errors.New("Engine frame BEGIN lacks its active WORLD materializer")
	}

	pending.begin = begin
	pending.started = true
	pending.failure = materialize(begin.world)
	return pending.failure
}

func (b *worldLink) publishUnitFrame(value *presentation.UnitFramePublication, publicationMark uint64) error {
	world := b.latest.Load()
	if value == nil || world == nil || world.surface == nil || world.sceneRevision == 0 ||
		value.Frame.Incarnation == 0 || value.Frame.Ordinal == 0 || world.unitIncarnation != value.Frame.Incarnation {
		return errors.New("Unit frame publication lost its completed WORLD")
	}
	mark := b.unitPresentation.Mark()
	if mark != world.unitMark || publicationMark > mark {
		return errors.New("Unit frame completion exceeds its complete WORLD watermark")
	}
	b.unitCurrentTail.Store(&unitCurrentCommit{world: world, mark: publicationMark, value: value})

	select {
	case b.unitPublished <- struct{}{}:
	default:
	}
	return nil
}
