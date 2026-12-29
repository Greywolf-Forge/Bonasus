//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

type unitFrameTimeFailure struct{ cause error }

func (e *unitFrameTimeFailure) Error() string { return "Unit frame TIME stopped: " + e.cause.Error() }
func (e *unitFrameTimeFailure) Unwrap() error { return e.cause }

func (h *services) advanceEntityTime(p gamecore.Provider, delta float32) error {
	calls := unitSpatialPoseCalls{host: h, provider: p}
	err := h.entities.time.walk(func(model presentation.EntitySpatialModel) error {
		if b, ok := model.(*entityBinding); ok && b.isPlotEntity() {
			return plotEntityTimeError(b, h.advanceSourcePlotTime(p, b, delta))
		}
		_, runtime, sub, call, err := calls.physical(model)
		if err != nil {
			return err
		}
		if runtime.failed != nil {
			return runtime.failed
		}
		if sub == nil {
			err = h.advanceUnitParent(runtime.binding, call.queries, delta)
			if err != nil {
				runtime.failed = err
			}
		} else {
			err = sub.tick(delta, call)
		}
		if err != nil {
			return fmt.Errorf("Entity serial%d TIME: %w", runtime.serial, err)
		}
		return nil
	})
	if err != nil {
		return &unitFrameTimeFailure{cause: err}
	}
	return nil
}

func (h *services) dispatchUnitSpatial(p gamecore.Provider, publication *presentation.UnitFramePublication) error {

	if err := h.publishCurrentNamedShaderInputs(); err != nil {
		return err
	}

	if h.render.mask&presentation.RenderMask(0x00200000) == 0 {
		return nil
	}
	mode, err := h.currentDetailMode()
	if err != nil {
		return err
	}
	frame := publication.Frame
	readViews := func() ([]presentation.WorldFrame, error) {
		images, err := h.currentEntitySpatialImages(p, frame.Camera)
		if err != nil {
			return nil, err
		}
		out := make([]presentation.WorldFrame, len(images))
		for i, image := range images {
			out[i] = image.Frame
		}
		return out, nil
	}
	publication.Detail = presentation.MapDetail(mode)
	if publication.Detail.DrawsGlobe() {
		if err := h.publishGlobeLayers(p, publication); err != nil {
			return fmt.Errorf("globe layers: %w", err)
		}
	}
	if !publication.Detail.DrawsSpatial() {
		if !publication.Detail.DrawsGlobe() {
			return fmt.Errorf("unsupported entity detail mode %d", mode)
		}

		views, e := readViews()
		if e != nil {
			return &unitFrameWaterFailure{e}
		}
		publication.Views = views

		for _, sign := range h.signs.records {
			calls := unitSpatialPoseCalls{host: h, provider: p}
			if err := calls.sign(sign); err != nil {
				return err
			}
			visible, err := sign.SpatialVisible()
			if err != nil {
				return err
			}
			if !visible {
				continue
			}
			if err = calls.pose(sign); err != nil {
				return err
			}
			for i := range views {
				if err = h.publishMapSign(p, sign, i, views, func(s presentation.UnitCurrentDrawSegment) {
					publication.Draws = append(publication.Draws, s)
				}); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if h.landscape == nil {
		return nil
	}
	owner, err := h.currentEntitySpatial()
	if err != nil {
		return err
	}
	state := &h.render.spatialFrame
	appendDraw := func(draw presentation.UnitCurrentDrawSegment) {

		if publication.Draws == nil {
			count := len(state.draws)
			for i := range state.draws {
				if b, ok := state.draws[i].model.(*entityBinding); ok && b.isPlotEntity() {
					count--
				}
			}
			publication.Draws = make([]presentation.UnitCurrentDrawSegment, 0, count)
		}
		publication.Draws = append(publication.Draws, draw)
	}
	pan := spatialPan{travel: frame.ResidentTravel.Forward, trail: frame.ResidentTravel.Trail(frame.Camera, frame.PlotSize), include: residentUnitModel}
	if frame.ResidentTravel.ObserveZoom && mode < 4 && !state.retainSelection {
		pan.excluded = new(presentation.SpatialExclusions)
	}
	drawModel := func(record entitySpatialDrawRecord[presentation.EntitySpatialModel]) error {
		if record.view < 0 || record.view >= len(state.views) {
			return errors.New("draw record lost its camera")
		}
		calls := unitSpatialPoseCalls{host: h, provider: p}
		if model, ok := record.model.(*yieldSymbolOwner); ok {
			if err := calls.yield(model); err != nil {
				return err
			}
			return h.drawYieldSymbol(p, model, state.views[record.view], func(draw *presentation.OrdinaryEffectDraw) error {
				appendDraw(presentation.UnitCurrentDrawSegment{
					Effect: draw, ViewIndex: record.view, SourceKey: draw.SourceKey,
				})
				return nil
			})
		}
		if model, ok := record.model.(*ordinaryEffectModel); ok {
			if err := calls.ordinary(model); err != nil {
				return err
			}
			return h.drawOrdinaryEffect(p, model, state.views[record.view], func(draw *presentation.OrdinaryEffectDraw) error {
				appendDraw(presentation.UnitCurrentDrawSegment{
					Effect: draw, ViewIndex: record.view, SourceKey: draw.SourceKey,
				})
				return nil
			})
		}
		if sign, ok := record.model.(*mapSignRecord); ok {
			if err := calls.sign(sign); err != nil {
				return err
			}
			return h.publishMapSign(p, sign, record.view, state.views, appendDraw)
		}
		if flag, ok := record.model.(*worldFlagRecord); ok {
			if err := calls.flag(flag); err != nil {
				return err
			}
			return h.drawWorldFlag(p, flag, state.views[record.view], func(draw *presentation.WorldFlagCurrentDraw) error {
				appendDraw(presentation.UnitCurrentDrawSegment{
					Flag: draw, Serial: draw.State.Serial, ViewIndex: record.view, SourceKey: draw.SourceKey,
				})
				flag.traceSourceLifecycle("publication.append", worldFlagTraceContext{
					packet: draw.Packet, sourceKey: draw.SourceKey, renderClass: draw.RenderClass,
					publication: &publication.Frame, segment: len(publication.Draws) - 1, view: record.view,
				}, nil)
				return nil
			})
		}
		if b, ok := record.model.(*entityBinding); ok && b.isPlotEntity() {
			return h.drawPlotEntityWithRenderer(p, b, &state.views[record.view])
		}
		_, runtime, sub, call, err := calls.physical(record.model)
		if err != nil {
			return err
		}
		call.drawCamera, call.drawCameras, call.drawView = &state.views[record.view], state.views, record.view
		if sub == nil {
			call.drawParent = func(parent presentation.UnitCurrentParentDraw, key int32) error {
				appendDraw(presentation.UnitCurrentDrawSegment{
					Serial: runtime.serial, Generation: runtime.generation, Parent: &parent,
					ViewIndex: record.view, SourceKey: key,
				})
				return nil
			}
			return runtime.drawParent(call)
		}
		return sub.drawCurrent(call, func(member presentation.UnitCurrentMember, key int32) error {
			appendDraw(presentation.UnitCurrentDrawSegment{
				Serial: runtime.serial, Generation: runtime.generation, Member: member,
				ViewIndex: record.view, SourceKey: key,
			})
			return nil
		})
	}
	frameCalls := unitSpatialPoseCalls{host: h, provider: p}
	err = state.dispatch(owner, pan, readViews, func() (float32, error) {
		if !h.unitFrame.initialized {
			return 0, errors.New("unit frame state is missing")
		}
		return h.unitFrame.frameDelta, nil
	}, frameCalls, func(record entitySpatialDrawRecord[presentation.EntitySpatialModel]) error {
		if err := drawModel(record); err != nil {
			return frameCalls.refused(record.model, "DRAW", err)
		}
		return nil
	})
	publication.Views = append(publication.Views[:0], state.views...)
	if err != nil {
		return err
	}
	if len(state.views) == 1 && !publication.Detail.DrawsGlobe() {
		publication.Exclusions = pan.excluded
	}
	return nil
}

func (r *entityRegistry) orderedUnitHolders() []*entityBinding {
	if r.unitOrder == nil {
		units := make([]*entityBinding, 0)
		for _, b := range r.byHolder {
			if b.Kind == UnitEntity {
				units = append(units, b)
			}
		}
		slices.SortFunc(units, func(a, b *entityBinding) int { return cmp.Compare(a.Serial, b.Serial) })
		r.unitOrder = units
	}
	return r.unitOrder
}

func (h *services) captureUnitFrameBodies(frame presentation.UnitFrame, publication *presentation.UnitFramePublication) error {
	holders := h.entities.orderedUnitHolders()
	live := func(b *entityBinding) bool {
		return b.UnitBody != nil && b.UnitBody.runtime != nil &&
			!b.UnitBody.runtime.retired && !b.UnitBody.runtime.retiring
	}
	count := 0
	for _, binding := range holders {
		if !live(binding) {
			continue
		}
		runtime := binding.UnitBody.runtime
		if runtime.incarnation != frame.Incarnation {
			return errors.New("Unit BODY census retained a foreign graphics incarnation")
		}
		count++
	}

	publication.Bodies = slices.Grow(publication.Bodies, count)

	camera := frame.Camera
	var first *presentation.UnitCurrentBody
	for _, binding := range holders {
		if !live(binding) {
			continue
		}
		runtime := binding.UnitBody.runtime
		runtime.frame, runtime.camera = frame.Ordinal, &camera
		if err := runtime.captureWithFrameLights(h, binding.UnitBody, first); err != nil {
			return err
		}
		if first == nil {
			first = runtime.publication
		}
		publication.Bodies = append(publication.Bodies, runtime.publication)
	}
	if err := h.captureOrdinaryEffectLifetimes(publication); err != nil {
		return err
	}
	if err := h.captureYieldSymbolLifetimes(publication); err != nil {
		return err
	}
	if err := h.captureSignLifetimes(publication); err != nil {
		return err
	}
	return h.captureWorldFlagLifetimes(frame, publication)
}
