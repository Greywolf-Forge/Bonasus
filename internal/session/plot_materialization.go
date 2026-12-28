//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

type PlotMaterializationReceiver func(gamecore.Provider, terrain.PlotMaterializationRequest) error

func (h *services) materializePlotPublication(p gamecore.Provider, b *entityBinding, q *terrain.PlotRegionRequest) error {
	return h.materializePlotBody(p, b, q, terrain.PlotMaterializationCompleted)
}

func (h *services) materializeEmptyPlotReset(p gamecore.Provider, b *entityBinding) error {
	return h.materializePlotBody(p, b, nil, terrain.PlotMaterializationEmptyReset)
}

func (h *services) materializePlotBody(p gamecore.Provider, b *entityBinding, q *terrain.PlotRegionRequest, kind terrain.PlotMaterializationKind) (err error) {
	if b != nil && b.plotFailure != nil {
		return b.plotFailure
	}
	if h == nil || b == nil || b.PlotBody == nil {
		return errors.New("Plot materialization lacks its actual SDK owner")
	}
	if b.plotPoseActive || b.plotMaterializationActive {
		return b.requirePlotContinuation()
	}
	body := b.PlotBody
	layout := body.Published
	if body.Host == nil {
		return errors.New("Plot materialization lacks its actual Host")
	}
	var publication *terrain.PlotCurrent
	switch kind {
	case terrain.PlotMaterializationCompleted:
		if q == nil || layout == nil || layout.Current == nil ||
			layout.Current.Parent == nil || layout.Current.Ground == nil {
			return errors.New("Plot materialization lacks its completed publication")
		}
		publication = layout.Current
	case terrain.PlotMaterializationEmptyReset:
		if q != nil || layout != nil {
			return errors.New("Plot empty reset carries a layout or FIFO request")
		}
	default:
		return errors.New("Plot materialization has an unknown operation")
	}
	r := &h.entities
	serial, generation, epoch := b.Serial, body.Generation, h.render.epoch
	binding := h.render.plotBinding
	construction := h.render.plotConstruction
	holder, sdk := r.plotHolders[serial], b.sdk
	sourceHost, capturedHost := body.Host, *body.Host
	b.plotMaterializationActive = true
	defer func() {
		b.plotMaterializationActive = false
		if b.plotFailure != nil {
			err = b.plotFailure
		} else if err != nil {
			b.plotFailure = err
		}
	}()
	check := func() error {
		if b.plotFailure != nil {
			return b.plotFailure
		}
		if err := Check(p); err != nil {
			return err
		}
		if h.render.plotConstruction != construction {
			return errors.New("Plot materialization replaced its construction scope")
		}
		if err := h.requirePlotExecutionPhase(b); err != nil {
			return err
		}
		client := activeClient.Load()
		if client == nil || client.host != h || !h.render.live || epoch == 0 || h.render.epoch != epoch ||
			h.render.plotPoseDomain != terrain.PlotPoseSource || h.render.plotMaterialize == nil ||
			binding == nil || binding.epoch != epoch || h.render.plotBinding != binding ||
			!b.plotMaterializationActive || b.plotPoseActive ||
			b.Removed || b.Kind != PlotParentEntity || serial == 0 || b.Serial != serial ||
			holder == nil || r.plotHolders[serial] != holder || r.byHolder[holder] != b ||
			sdk == 0 || b.sdk != sdk || r.bySDK[sdk] != holder ||
			b.PlotBody != body || body.Serial != serial || body.Generation != generation ||
			body.Published != layout || body.Host != sourceHost || *body.Host != capturedHost ||
			body.Preparing != nil || body.RegionRequest != nil || b.plotReply != nil {
			return errors.New("Plot materialization lost its exact SDK continuation")
		}
		switch kind {
		case terrain.PlotMaterializationCompleted:
			if b.plotRebuild != plotPlacementCompleting || generation == 0 ||
				layout.Current != publication || q.Serial != serial ||
				len(r.plotQueue) == 0 || r.plotQueue[0] != q {
				return errors.New("Plot materialization lost its exact completed FIFO continuation")
			}
		case terrain.PlotMaterializationEmptyReset:
			if b.plotRebuild != plotBuildingLayout || b.plotCurrent == nil ||
				b.plotBatches != nil || body.Departure != nil {
				return errors.New("Plot materialization lost its reached empty reset")
			}
		}
		return nil
	}
	if err = check(); err != nil {
		return err
	}
	host := capturedHost
	detached := body.Clone()
	detached.Host = &host
	request := terrain.PlotMaterializationRequest{Incarnation: epoch, Kind: kind, Body: detached}
	err = h.render.plotMaterialize(p, request)
	if b.plotFailure != nil {
		return b.plotFailure
	}
	if err != nil {
		return err
	}
	return check()
}
