//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/platform"
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

type PlotRetirementReceiver func(gamecore.Provider, terrain.PlotRetirement) error

type plotPublicationBinding struct {
	epoch uint32
}

func BindPlotPublications(p gamecore.Provider, domain terrain.PlotPoseDomain, retire PlotRetirementReceiver, apply PlotActorChangesReceiver, region PlotRegionReceiver, pose PlotPoseReceiver, materialize PlotMaterializationReceiver) (func(), error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return nil, err
	}
	return h.render.bindPlotPublications(domain, retire, apply, region, pose, materialize)
}

func (r *worldRenderState) bindPlotPublications(domain terrain.PlotPoseDomain, retire PlotRetirementReceiver, apply PlotActorChangesReceiver, region PlotRegionReceiver, pose PlotPoseReceiver, materialize PlotMaterializationReceiver) (func(), error) {
	if (domain != terrain.PlotPoseLegacy && domain != terrain.PlotPoseSource) ||
		(r.plotPoseDomain != terrain.PlotPoseUnbound && r.plotPoseDomain != domain) ||
		retire == nil || apply == nil || region == nil || pose == nil || materialize == nil || !r.live ||
		r.plotBinding != nil || r.plotRetirement != nil || r.plotActorChanges != nil || r.plotRegion != nil || r.plotPose != nil || r.plotMaterialize != nil {
		return nil, errors.New("Plot publications require one complete live renderer receiver set")
	}
	epoch := r.epoch
	binding := &plotPublicationBinding{epoch: epoch}

	r.plotRetirement, r.plotActorChanges, r.plotRegion, r.plotPose, r.plotMaterialize = retire, apply, region, pose, materialize
	r.plotPoseDomain = domain
	r.plotBinding = binding
	return func() {
		if r.epoch == epoch && r.plotBinding == binding {
			r.plotRetirement, r.plotActorChanges, r.plotRegion, r.plotPose, r.plotMaterialize = nil, nil, nil, nil, nil
			r.plotBinding = nil
		}
	}, nil
}

func (h *services) installPlotRetirementBoundary(epoch uint32) {
	h.entities.beforePlotRetire = func(b *entityBinding) error {
		client := activeClient.Load()
		if client == nil || client.host != h || h.tid != platform.ThreadID() ||
			!h.render.live || h.render.epoch != epoch || h.render.plotRetirement == nil {
			return errors.New("Plot retirement lost its actual SDK/presentation binding")
		}

		return h.render.plotRetirement(client.provider, terrain.PlotRetirement{
			Incarnation: epoch, Serial: b.Serial, Generation: b.PlotBody.Generation,
		})
	}
}

func (r *entityRegistry) retirePlotPublication(b *entityBinding) error {
	if b != nil && (b.plotPoseActive || b.plotMaterializationActive || b.plotFrameActive) {
		return b.requirePlotContinuation()
	}
	if b == nil || b.PlotBody == nil || b.PlotBody.Published == nil {
		return nil
	}
	body := b.PlotBody
	if body.Generation == ^uint64(0) {
		return errors.New("Plot publication generation exhausted before retirement")
	}
	if r.beforePlotRetire != nil {
		if err := r.beforePlotRetire(b); err != nil {
			return err
		}
	}

	return body.PublishLayout(nil)
}
