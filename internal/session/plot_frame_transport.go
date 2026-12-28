//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func (h *services) applyPlotFreeze(p gamecore.Provider, b *entityBinding, frozen bool) error {
	_, err := h.requestPlotFrameOperation(p, b, terrain.PlotSelectFrozen, frozen, nil, nil)
	return err
}

func (h *services) plotRootWorld(p gamecore.Provider, b *entityBinding) ([3]float32, error) {
	parent, err := h.sourcePlotEntity(p, b)
	if err != nil {
		return [3]float32{}, err
	}
	if parent.PlotBody.Published == nil {

		ref, err := b.plotEntityRoot()
		if err != nil {
			return [3]float32{}, err
		}
		tree, root, err := ref.Resolve()
		if err != nil {
			return [3]float32{}, err
		}
		world, err := tree.World(root)
		return world.Translation, err
	}
	out, err := h.requestPlotFrameOperation(p, b, terrain.PlotReadRootWorld, false, nil, nil)
	return out.RootWorld, err
}

func (h *services) drawPlotEntityWithRenderer(p gamecore.Provider, b *entityBinding, view *presentation.WorldFrame) error {
	_, err := h.sourcePlotEntity(p, b)
	if err != nil {
		return err
	}
	frame := h.unitFrame.activeFrame
	if frame == nil || view == nil {
		return errors.New("Plot DRAW lost its actual common spatial view")
	}

	_, err = h.requestPlotFrameOperation(p, b, terrain.PlotPrepareDraw, false, view, nil)
	return err
}

type plotWaterBorrow struct {
	pass          *presentation.WaterSelection
	image, caster int
	result        *presentation.WaterPlotDraw
}

func (b *plotWaterBorrow) check(frame *presentation.UnitFrame, view *presentation.WorldFrame, scope presentation.WaterPlotScope) error {
	current, err := b.pass.PlotScope(b.image, b.caster)
	if err != nil {
		return err
	}
	if current != scope || frame == nil || frame.Incarnation != scope.Incarnation || frame.Ordinal != scope.Ordinal ||
		&b.pass.Images[b.image].Camera != view {
		return errors.New("Plot water DRAW lost its selected image borrow")
	}
	return nil
}

func (h *services) requestPlotFrameOperation(p gamecore.Provider, b *entityBinding, phase terrain.PlotPosePhase, frozen bool, view *presentation.WorldFrame, water *plotWaterBorrow) (out terrain.PlotFrameResult, err error) {
	parent, err := h.sourcePlotEntity(p, b)
	if err != nil {
		return out, err
	}
	if parent.plotFrameActive || parent.plotPoseActive || parent.plotMaterializationActive {
		return out, parent.requirePlotContinuation()
	}
	if phase == terrain.PlotSelectFrozen {
		if b != parent || parent.plotRebuild != plotCommonRebuilding {
			return out, errors.New("Plot Freeze lost its entered TIME continuation")
		}
	} else if err := parent.requirePlotContinuation(); err != nil {
		return out, err
	}
	frame := h.unitFrame.activeFrame
	if frame == nil || frame.Incarnation != h.render.epoch || frame.Ordinal == 0 {
		return out, errors.New("Plot frame operation has no actual Engine frame")
	}
	var viewValue presentation.WorldFrame
	viewIndex := -1
	var scope presentation.WaterPlotScope
	var request terrain.PlotWaterRequest
	if water != nil {
		if phase != terrain.PlotCaptureWater || b != parent || water.result != nil {
			return out, errors.New("unexpected Plot water capture borrow")
		}
		scope, err = water.pass.PlotScope(water.image, water.caster)
		if err != nil {
			return out, err
		}
		if err = water.check(frame, view, scope); err != nil {
			return out, err
		}
		viewValue = scope.Camera
		request = terrain.PlotWaterRequest{Scope: scope, Result: &water.result}
	} else if view != nil {
		if phase != terrain.PlotPrepareDraw {
			return out, errors.New("Plot non-draw operation carries a camera")
		}
		for i := range h.render.spatialFrame.views {
			if &h.render.spatialFrame.views[i] == view {
				viewIndex = i
				break
			}
		}
		if viewIndex < 0 {
			return out, errors.New("Plot DRAW did not borrow its reached spatial view")
		}
		viewValue = *view
	}
	body, binding := parent.PlotBody, h.render.plotBinding
	epoch, serial, generation := h.render.epoch, parent.Serial, body.Generation
	layout := body.Published
	var publication *terrain.PlotCurrent
	if layout != nil {
		publication = layout.Current
	}
	part, err := b.plotEntityPart()
	if err != nil {
		return out, err
	}
	ground := h.entities.byHolder[parent.ground]
	if ground == nil || ground.Kind != PlotGroundEntity {
		return out, errors.New("Plot frame operation lost Ground")
	}
	q := terrain.PlotPoseRequest{Incarnation: epoch, Serial: serial, Generation: generation,
		Publication: publication, Phase: phase, FrameOrdinal: frame.Ordinal, Part: part, Frozen: frozen,
		ParentFlags: parent.unitFields.Flags, GroundFlags: ground.unitFields.Flags}
	if phase == terrain.PlotReadRootWorld {
		q.Result = &out
	}
	if view != nil {
		q.DrawView = &viewValue
	}
	if water != nil {
		q.Water = &request
	}
	if !q.ValidShape() {
		return out, errors.New("Plot frame operation has an invalid reached shape")
	}
	parent.plotFrameActive = true
	defer func() {
		parent.plotFrameActive = false
		if parent.plotFailure != nil {
			err = parent.plotFailure
		} else if err != nil {
			parent.plotFailure = err
		}
	}()
	check := func() error {
		if _, err := h.sourcePlotEntity(p, b); err != nil {
			return err
		}
		if water != nil {
			if err := water.check(frame, view, scope); err != nil {
				return err
			}
			if request.Scope != scope || request.Result != &water.result || viewValue != scope.Camera {
				return errors.New("Plot water DRAW changed its detached request")
			}
		} else if view != nil && (viewIndex >= len(h.render.spatialFrame.views) ||
			&h.render.spatialFrame.views[viewIndex] != view || *view != viewValue) {
			return errors.New("Plot DRAW lost its exact common spatial camera borrow")
		}
		if h.unitFrame.activeFrame != frame || h.render.epoch != epoch || h.render.plotBinding != binding ||
			binding == nil || binding.epoch != epoch || h.render.plotPose == nil ||
			!parent.plotFrameActive || parent.PlotBody != body || body.Generation != generation ||
			body.Published != layout || layout != nil && layout.Current != publication {
			return errors.New("Plot frame operation lost its borrowed execution capability")
		}
		return nil
	}
	if err = check(); err != nil {
		return out, err
	}
	if err = h.render.plotPose(p, q); err != nil {
		return out, err
	}
	if err = check(); err != nil {
		return out, err
	}
	if water != nil && (water.result == nil || water.result.Scope != scope) {
		return out, errors.New("Plot water DRAW returned without its matching content")
	}
	if phase == terrain.PlotReadRootWorld && !out.Completed {
		return out, errors.New("Plot root read returned without its actual scalar result")
	}
	return out, nil
}
