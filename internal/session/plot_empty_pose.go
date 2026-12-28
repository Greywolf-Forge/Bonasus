//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

func (h *services) requestEmptyPlotPoseSegment(p gamecore.Provider, b *entityBinding, phase terrain.PlotPosePhase, seconds float32) error {
	body, current, generation := b.PlotBody, b.plotCurrent, b.PlotBody.Generation
	epoch, binding := h.render.epoch, h.render.plotBinding
	check := func() error {
		parent, err := h.sourcePlotEntity(p, b)
		if err != nil {
			return err
		}
		if parent != b || b.PlotBody != body || b.plotCurrent != current ||
			body.Generation != generation || body.Published != nil ||
			epoch == 0 || h.render.epoch != epoch || binding == nil ||
			binding.epoch != epoch || h.render.plotBinding != binding ||
			h.render.plotPose == nil || b.unitFields.PoseTime != seconds {
			return errors.New("Plot empty POSE lost its exact SOURCE/Engine continuation")
		}
		return h.requirePlotExecutionPhase(b)
	}
	if err := check(); err != nil {
		return err
	}
	if err := b.advanceEmptyPlotPose(phase); err != nil {
		return err
	}
	return check()
}

func (b *entityBinding) advanceEmptyPlotPose(phase terrain.PlotPosePhase) error {
	if b != nil && b.plotFailure != nil {
		return b.plotFailure
	}
	if b == nil || b.Kind != PlotParentEntity || b.Removed || !b.plotPoseActive ||
		b.PlotBody == nil || b.plotCurrent == nil || b.plotRebuild != plotIdle ||
		b.plotMaterializationActive || b.plotFrameActive ||
		b.plotBatches != nil || b.plotReply != nil ||
		phase != terrain.PlotPoseActors && phase != terrain.PlotPoseBase {
		return errors.New("Plot empty POSE has no acknowledged idle Parent")
	}
	body, current, generation := b.PlotBody, b.plotCurrent, b.PlotBody.Generation
	ref, err := current.EmptyResetRoot(body)
	if err != nil {
		return err
	}
	if phase == terrain.PlotPoseActors {
		return nil
	}
	tree, root, err := ref.Resolve()
	if err != nil {
		return err
	}
	check := func() error {
		if b.plotFailure != nil {
			return b.plotFailure
		}
		if !b.plotPoseActive || b.Removed || b.Kind != PlotParentEntity ||
			b.PlotBody != body || b.plotCurrent != current || body.Generation != generation ||
			b.plotRebuild != plotIdle || b.plotMaterializationActive || b.plotFrameActive {
			return errors.New("Plot empty Base lost its borrowed physical owner")
		}
		now, err := current.EmptyResetRoot(body)
		if err != nil {
			return err
		}
		if now != ref {
			return errors.New("Plot empty Base replaced its physical Parent root")
		}
		return nil
	}

	defer func() {
		body.ParentFlags = b.unitFields.Flags
		if descriptor := b.unitFields.Descriptor; descriptor != nil {
			body.ParentDescriptor.Center = descriptor.Center
			body.ParentDescriptor.Radius = descriptor.Radius
		}
	}()
	if err := updateUnitParentCommonModel(tree, root, &b.unitFields, func(actual int, op nap.CurrentUpdate) error {
		if err := check(); err != nil {
			return err
		}
		if actual != root {
			return errors.New("Plot empty Base reached another World root")
		}
		return tree.Update(actual, op)
	}); err != nil {
		return err
	}
	return check()
}
