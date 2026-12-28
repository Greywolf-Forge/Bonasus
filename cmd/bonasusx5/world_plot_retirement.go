//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"time"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

type plotRetirementRequest struct {
	beginFrame       *unitFrameBegin
	mainCamera       *unitFrameMainCamera
	region           *plotRegionCall
	pose             *plotPoseCall
	materialize      *plotMaterializationCall
	value            terrain.PlotRetirement
	reply            chan error
	stopWorldDrawing bool
	changes          *terrain.PlotActorChanges
	world            *worldObservation
}

func (r plotRetirementRequest) answer(owner *window.PlotPublications) {
	r.reply <- owner.Retire(r.value)
}

func (b *worldLink) answerPlotRetirement(request plotRetirementRequest) {
	if request.beginFrame != nil {
		request.reply <- errors.New("Engine frame BEGIN requires its active queued Window receiver")
		return
	}
	if request.mainCamera != nil {
		request.reply <- errors.New("Plot camera requires its active suspended Window frame")
		return
	}
	if request.region != nil {
		request.reply <- errors.New("Plot region requires its active suspended Window frame")
		return
	}
	if request.pose != nil {
		request.reply <- errors.New("Plot POSE requires its active suspended Window frame")
		return
	}
	if request.materialize != nil {
		request.reply <- errors.New("Plot materialization requires its active suspended Window frame")
		return
	}
	if request.carriesActorChanges() {
		request.reply <- errors.New("Plot graph Apply requires the active between-frame WORLD receiver")
		return
	}
	if !request.stopWorldDrawing {
		request.answer(&b.plotPublications)
		return
	}
	if request.value != (terrain.PlotRetirement{}) {
		request.reply <- errors.New("WORLD drawing terminal carries a Plot retirement")
		return
	}
	b.rendererDrawingStopped = true
	request.reply <- nil
}

func (b *worldLink) stopWorldDrawing(p gamecore.Provider) error {
	return b.waitPlotRetirement(plotRetirementRequest{stopWorldDrawing: true, reply: make(chan error, 1)}, b.plotCallbackReceivers(p))
}

func (b *worldLink) residentDrawingBlocked() bool {
	if scope := b.plotConstruction.Load(); scope != nil && scope.blocksDraw() {
		return true
	}
	return b.rendererDrawingStopped
}

func (b *worldLink) rendererDrawingBlocked() bool {
	return b.rendererRetirementActive || b.residentDrawingBlocked()
}

func (b *worldLink) retirePlotPublication(p gamecore.Provider, value terrain.PlotRetirement) error {
	return b.waitPlotRetirement(plotRetirementRequest{value: value, reply: make(chan error, 1)}, b.plotCallbackReceivers(p))
}

func (b *worldLink) waitPlotRetirement(request plotRetirementRequest, receive plotCallbackReceivers) error {
	if b == nil || b.plotRetirements == nil || request.reply == nil || receive.sound == nil {
		return errors.New("Plot retirement lacks its actual WORLD rendezvous")
	}
	if timing := b.unitTiming; timing != nil {
		start := time.Now()
		timing.PlotCalls++

		b.unitTiming = nil
		defer func() { timing.PlotNS += time.Since(start).Nanoseconds(); b.unitTiming = timing }()
	}
	submit := b.plotRetirements
	var result <-chan error
	for {
		select {
		case submit <- request:
			submit = nil
			result = request.reply
		case err := <-result:
			return err
		case request := <-b.plotCallbacks:
			request.answer(receive)
		}
	}
}
