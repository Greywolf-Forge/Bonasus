//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

type PlotPoseReceiver func(gamecore.Provider, terrain.PlotPoseRequest) error

func (h *services) posePlotParentWithRenderer(p gamecore.Provider, b *entityBinding) error {
	return h.posePlotParent(p, b,
		func(seconds float32) error { return h.requestPlotPoseSegment(p, b, terrain.PlotPoseActors, seconds) },
		func(seconds float32) error { return h.requestPlotPoseSegment(p, b, terrain.PlotPoseBase, seconds) })
}

func (h *services) requestPlotPoseSegment(p gamecore.Provider, b *entityBinding, phase terrain.PlotPosePhase, seconds float32) error {
	if b != nil && b.plotFailure != nil {
		return b.plotFailure
	}
	if h == nil || b == nil || !b.plotPoseActive || b.PlotBody == nil ||
		phase != terrain.PlotPoseActors && phase != terrain.PlotPoseBase {
		return errors.New("Plot POSE segment has no active Parent continuation")
	}
	body, serial, epoch := b.PlotBody, b.Serial, h.render.epoch
	binding := h.render.plotBinding
	if body.Published == nil {
		if err := h.requestEmptyPlotPoseSegment(p, b, phase, seconds); err != nil {
			return fmt.Errorf("Plot %d generation%d empty POSE phase%d: %w", serial, body.Generation, phase, err)
		}
		return nil
	}
	if body.Published.Current == nil || body.Published.Current.Parent == nil {
		return errors.New("Plot POSE segment lacks its completed publication")
	}
	generation, publication := body.Generation, body.Published.Current
	check := func() error {
		if b.plotFailure != nil {
			return b.plotFailure
		}
		if err := Check(p); err != nil {
			return err
		}
		client := activeClient.Load()
		if client == nil || client.host != h || !h.render.live || h.render.epoch != epoch || h.render.plotPoseDomain != terrain.PlotPoseSource ||
			epoch == 0 || h.render.plotPose == nil || !b.plotPoseActive || b.Removed ||
			binding == nil || binding.epoch != epoch || h.render.plotBinding != binding ||
			b.Kind != PlotParentEntity || b.Serial != serial || serial == 0 || b.PlotBody != body ||
			body.Serial != serial || body.Generation != generation || body.Published == nil ||
			body.Published.Current != publication || h.entities.byHolder[h.entities.plotHolders[serial]] != b {
			return errors.New("Plot POSE segment lost its exact SDK/presentation continuation")
		}
		return nil
	}
	if err := check(); err != nil {
		return err
	}
	sun, err := h.currentSunCapture(p)
	if err != nil {
		return err
	}
	unitLight, mechLight, err := h.currentNamedLightCaptures(p)
	if err != nil {
		return err
	}
	host := h.plotHostState(sun, unitLight, mechLight)
	if err := check(); err != nil {
		return err
	}
	request := terrain.PlotPoseRequest{Incarnation: epoch, Serial: serial, Generation: generation,
		Publication: publication, Phase: phase, PoseTime: seconds, Host: *host}
	err = h.render.plotPose(p, request)
	if b.plotFailure != nil {
		return b.plotFailure
	}
	if err != nil {
		return err
	}
	return check()
}
