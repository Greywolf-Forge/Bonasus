//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

type plotMaterializationCall struct {
	construction         *worldPlotConstruction
	surface, constructed *terrain.Surface
	begin                *unitFrameBegin
	frame                presentation.UnitFrame
	before               *worldObservation
	request              terrain.PlotMaterializationRequest
	result               *worldObservation
}

func (b *worldLink) materializePlotPublication(p gamecore.Provider, request terrain.PlotMaterializationRequest) error {
	if scope, surface, err := b.borrowPlotConstruction(request.Incarnation); err != nil {
		return err
	} else if scope != nil {
		return b.materializeConstructedPlot(p, scope, surface, request)
	}
	if b == nil || !b.unitFrameRunning || b.unitFrameBegin == nil || !b.unitFrameBegin.acknowledged {
		return errors.New("Plot materialization requires an actually acknowledged Engine frame BEGIN")
	}
	begin := b.unitFrameBegin
	before, frame := begin.world, begin.frame
	if request.Incarnation == 0 || frame.Incarnation != request.Incarnation || frame.Ordinal == 0 ||
		before == nil || before.surface == nil || before.unitIncarnation != request.Incarnation ||
		b.latest.Load() != before || before.revision == ^uint64(0) {
		return errors.New("Plot materialization lacks its exact BODY and borrowed frame")
	}
	if err := checkPlotMaterializationBody(request); err != nil {
		return err
	}
	call := &plotMaterializationCall{begin: begin, frame: frame, before: before, request: request}
	if err := b.waitPlotRetirement(plotRetirementRequest{
		materialize: call, reply: make(chan error, 1),
	}, b.plotCallbackReceivers(p)); err != nil {
		return err
	}

	if !b.unitFrameRunning || b.unitFrameBegin != begin || !begin.acknowledged ||
		begin.frame != frame || call.result == nil || call.result == before ||
		call.result.surface == nil || call.result.surface == before.surface ||
		call.result.unitIncarnation != request.Incarnation || call.result.revision != before.revision+1 ||
		begin.world != call.result || b.latest.Load() != call.result {
		return errors.New("Plot materialization ACK lost its exact committed Engine frame")
	}
	return nil
}

func checkPlotMaterializationBody(request terrain.PlotMaterializationRequest) error {
	body := request.Body
	if request.Incarnation == 0 || body.Serial == 0 || body.Ground == 0 || body.Serial == body.Ground ||
		body.Host == nil || body.Preparing != nil || body.RegionRequest != nil {
		return errors.New("Plot materialization lacks its exact BODY and borrowed frame")
	}
	switch request.Kind {
	case terrain.PlotMaterializationCompleted:
		if body.Generation == 0 || body.Published == nil || body.Published.Current == nil ||
			body.Published.Current.Parent == nil || body.Published.Current.Ground == nil {
			return errors.New("Plot materialization lacks its completed CURRENT")
		}
	case terrain.PlotMaterializationEmptyReset:
		if body.Published != nil || body.Departure != nil {
			return errors.New("Plot empty reset still carries a publication or departure")
		}
	default:
		return errors.New("Plot materialization has an unknown operation")
	}
	return nil
}

func (b *worldLink) answerPlotMaterialization(
	request plotRetirementRequest,
	pending *pendingSceneFrame,
	observed **worldObservation,
	reportRevision *uint64,
	land *window.Land,
	materialize func(*terrain.Surface, terrain.PlotMaterializationRequest, func(*terrain.Surface) error) error,
) (err error) {
	if request.reply == nil {
		return errors.New("Plot materialization lacks its actual reply")
	}
	defer func() {
		if pending != nil {
			if pending.failure != nil {
				err = pending.failure
			} else if err != nil {
				pending.failure = err
			}
		}
		if call := request.materialize; call != nil && call.construction != nil {
			err = call.construction.retain(err)
		}
		request.reply <- err
	}()
	if pending != nil && pending.failure != nil {
		return pending.failure
	}
	call := request.materialize
	if call == nil || request.beginFrame != nil || request.mainCamera != nil || request.region != nil || request.pose != nil ||
		request.carriesActorChanges() || request.stopWorldDrawing || request.value != (terrain.PlotRetirement{}) {
		return errors.New("Plot materialization mixes publication operations")
	}
	if call.construction != nil {
		return b.answerConstructedPlotMaterialization(call, pending, observed, land, materialize)
	}
	if call.surface != nil || call.constructed != nil {
		return errors.New("Plot materialization mixes cold and frame payloads")
	}
	begin, before, frame := call.begin, call.before, call.frame
	check := func() error {
		if b == nil || b.rendererDrawingStopped {
			return errors.New("stopped WORLD cannot materialize a Plot publication")
		}
		if pending == nil || pending.begin != begin || !pending.started || pending.entered ||
			pending.failure != nil || begin == nil || !begin.acknowledged ||
			pending.frame != frame || begin.frame != frame || frame.Incarnation == 0 || frame.Ordinal == 0 ||
			call.request.Incarnation != frame.Incarnation || before == nil || before.surface == nil ||
			before.unitIncarnation != frame.Incarnation || before.revision == ^uint64(0) ||
			begin.world != before || observed == nil || *observed != before || b.latest.Load() != before ||
			reportRevision == nil || call.result != nil {
			return errors.New("Plot materialization differs from its suspended Engine frame")
		}
		return nil
	}
	if err = check(); err != nil {
		return err
	}
	if materialize == nil {
		return errors.New("Plot materialization lacks its active Land operation")
	}
	err = materialize(before.surface, call.request, func(surface *terrain.Surface) error {
		if err := check(); err != nil {
			return err
		}
		if surface == nil || surface == before.surface {
			return errors.New("Plot materialization did not produce its new completed Surface")
		}
		next := *before
		next.surface = surface
		next.revision++

		if !b.latest.CompareAndSwap(before, &next) {
			return errors.New("Plot materialization lost its exact WORLD commit")
		}
		begin.world = &next
		*observed = &next
		call.result = &next
		*reportRevision = next.revision
		b.publishCityTimeTail()
		return nil
	})
	if err != nil {
		return err
	}
	if call.result == nil || begin.world != call.result || observed == nil ||
		*observed != call.result || b.latest.Load() != call.result ||
		pending.begin != begin || pending.frame != frame || pending.entered {
		return errors.New("Plot materialization returned without its exact committed WORLD")
	}
	return nil
}
