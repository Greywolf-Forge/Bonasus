//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
)

func (r *entityRegistry) registerEntityTime(model presentation.EntitySpatialModel) (uint64, error) {
	if model == nil {
		return 0, errors.New("TIME registration lacks its physical model")
	}
	if r.unitTimeOrdinal == math.MaxUint64 {
		return 0, errors.New("Unit TIME registration ordinal overflow")
	}
	r.unitTimeOrdinal++
	r.time.append(model)
	return r.unitTimeOrdinal, nil
}

func UnitFrameIncarnation(p gamecore.Provider) (uint32, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	if !h.render.live || h.render.epoch == 0 {
		return 0, errors.New("Unit frame lacks a live graphics incarnation")
	}
	return h.render.epoch, nil
}

func (h *services) observeUnitCamera(p gamecore.Provider, frame presentation.WorldFrame) error {
	if err := h.updateCurrentDetail(p, frame); err != nil {
		return err
	}
	return h.observeCameraRequests(frame)
}

func (call unitSubCall) globalUnitScale() (float32, error) {
	if err := call.queries.check(); err != nil {
		return 0, err
	}
	h := call.queries.host
	if !h.unitFrame.faderObserved {
		return 0, &nap.UnsupportedCurrent{Operation: "Unit scale reached before the actual current camera fader"}
	}
	return h.unitFrame.fader, nil
}
func (binding *entityBinding) setUnitVisible(value bool) {
	fields := &binding.unitFields
	if (fields.Flags&0x20 != 0) == value {
		return
	}
	fields.Visible(value)
	binding.Visible = value
	if binding.UnitBody != nil && binding.UnitBody.runtime != nil {
		for _, sub := range binding.UnitBody.runtime.subs {
			sub.fields.Visible(value && sub.fields.Flags&0x200 == 0)
		}
	}
}
func (binding *entityBinding) setUnitHidden(value bool) error {
	fields := &binding.unitFields
	if (fields.Flags&0x40 != 0) == value {
		return nil
	}
	fields.Hidden(value)
	if binding.UnitBody != nil && binding.UnitBody.runtime != nil {
		for _, sub := range binding.UnitBody.runtime.subs {
			if err := sub.enqueue(unitSubCommand{kind: unitTemporaryHide, hidden: value}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *services) advanceUnitParent(binding *entityBinding, q unitSubQueries, delta float32) error {
	if err := q.check(); err != nil {
		return err
	}
	fields := &binding.unitFields
	visible := fields.Flags&0x20 != 0
	if err := fields.AdvanceTime(delta); err != nil {
		return err
	}
	if visible != (fields.Flags&0x20 != 0) {
		binding.Visible = fields.Flags&0x20 != 0
		if binding.UnitBody != nil && binding.UnitBody.runtime != nil {
			for _, sub := range binding.UnitBody.runtime.subs {
				sub.fields.Visible(fields.Flags&0x20 != 0 && sub.fields.Flags&0x200 == 0)
			}
		}
	}
	return h.unitParentTimeTail(binding, q)
}
func (h *services) unitMissionContains(q unitSubQueries) (bool, error) {
	if err := q.check(); err != nil {
		return false, err
	}
	return h.visualMissions.contains(missionUnit{sdk: q.binding.sdk, serial: q.binding.Serial})
}
func (h *services) unitParentTimeTail(binding *entityBinding, q unitSubQueries) (result error) {
	trace := newUnitVisibilityTrace(h, binding)
	if trace != nil {
		defer func() { trace.finish(binding, result) }()
	}
	if !h.unitFrame.initialized {
		return errors.New("Unit Parent TIME has no actual process latch")
	}
	if h.unitFrame.previous {
		return nil
	}
	visible, err := q.plotVisible()
	trace.boolean("plot_visible", visible)
	if err != nil {
		return err
	}
	if visible {
		binding.setUnitVisible(true)
		invisible, err := q.invisible()
		trace.boolean("invisible", invisible)
		if err != nil {
			return err
		}
		if !invisible {
			center, err := q.center()
			trace.boolean("debug_center", center)
			if err != nil {
				return err
			}
			if center {
				fighting, err := q.plotFighting()
				trace.boolean("center_plot_fighting", fighting)
				if err != nil {
					return err
				}
				if !fighting {
					return binding.setUnitHidden(false)
				}
			}
		}
		limit, err := q.selectionLimit()
		trace.integer("selection_limit", limit)
		if err != nil {
			return err
		}
		index, err := q.selectionIndex(limit)
		trace.integer("selection_index", index)
		if err != nil {
			return err
		}
		fighting, err := q.fighting()
		trace.boolean("unit_fighting", fighting)
		if err != nil {
			return err
		}
		if fighting {
			return binding.setUnitHidden(false)
		}
		mission, err := h.unitMissionContains(q)
		trace.boolean("visual_mission", mission)
		if err != nil {
			return err
		}
		if mission {
			return binding.setUnitHidden(false)
		}
		hide := true
		if index >= 0 && index < limit {
			fighting, err := q.plotFighting()
			trace.boolean("selection_plot_fighting", fighting)
			if err != nil {
				return err
			}
			hide = fighting
		}
		if hide {
			always, err := q.renderAlways()
			trace.boolean("render_always", always)
			if err != nil {
				return err
			}
			hide = !always
		}
		return binding.setUnitHidden(hide)
	}
	if binding.unitFields.Flags&0x800 != 0 {
		mission, err := h.unitMissionContains(q)
		trace.boolean("visual_mission", mission)
		if err != nil {
			return err
		}
		if mission {
			binding.setUnitVisible(true)
			return binding.setUnitHidden(false)
		}
	}
	binding.setUnitVisible(false)
	return binding.setUnitHidden(true)
}

func (h *services) unitFrameQueries(p gamecore.Provider, binding *entityBinding, sub *unitSubRuntime) unitSubQueries {
	q := unitSubQueries{provider: p, host: h, binding: binding, body: binding.UnitBody, parent: sub == nil || sub.owner != nil && sub.owner.pending == sub}
	if sub != nil {
		q.ordinal, q.art, q.sub = sub.ordinal, sub.art.identity, sub
	}
	return q
}

func AdvanceUnitFrame(p gamecore.Provider, frame presentation.UnitFrame) (*presentation.UnitFramePublication, error) {
	return advanceUnitFrame(p, frame, nil)
}

func AdvanceUnitFrameWithMainCamera(p gamecore.Provider, frame presentation.UnitFrame, afterMain func(presentation.UnitFrame) error) (*presentation.UnitFramePublication, error) {
	if afterMain == nil {
		return nil, errors.New("Unit frame Main camera handoff requires its current receiver")
	}
	return advanceUnitFrame(p, frame, afterMain)
}

func advanceUnitFrame(p gamecore.Provider, frame presentation.UnitFrame, afterMain func(presentation.UnitFrame) error) (*presentation.UnitFramePublication, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	state := &h.unitFrame
	if !state.initialized || !h.render.live || frame.Incarnation != h.render.epoch || frame.Ordinal == 0 || !unitSubFinite(frame.Delta) || frame.Delta < 0 || !unitSubFinite(frame.PlotSize) || frame.PlotSize <= 0 {
		return nil, errors.New("invalid Unit presentation frame/lifetime")
	}
	originalDelta := frame.Delta
	admitted, err := state.beginPresentationFrame(frame.Incarnation, frame.Ordinal, frame.Delta, func() (float32, error) {
		return h.unitPresentationTimeScale(p)
	})
	if err != nil {
		return nil, err
	}
	if !admitted {

		return nil, errors.New("WORLD Unit frame posted while application main menu is active")
	}
	frame.Delta = state.frameDelta
	if state.incarnation != frame.Incarnation {
		state.incarnation, state.ordinal = frame.Incarnation, 0
		state.faderObserved = false
	}
	state.ordinal = frame.Ordinal
	previousFrame := state.activeFrame
	currentFrame := frame
	state.activeFrame = &currentFrame
	defer func() { state.activeFrame = previousFrame }()
	publication := &presentation.UnitFramePublication{Frame: frame, EngineTime: state.frameTotal}

	for _, binding := range h.entities.byHolder {
		if binding.UnitBody == nil || binding.UnitBody.runtime == nil {
			continue
		}
		for _, sub := range binding.UnitBody.runtime.subs {
			sub.drawVisible, sub.drawShadow = false, false
			sub.drawViews = nil
		}
	}
	err = func() error {
		physicalMain, physicalDetail := h.mainCamera, h.unitFrame.detailManager
		if err := h.advanceMainCameraFrame(p, originalDelta); err != nil {
			return &unitFrameTimeFailure{cause: err}
		}
		if h.mainCamera != nil {
			actual, err := h.observePhysicalMainCamera(p)
			if err != nil {
				return &unitFrameTimeFailure{cause: err}
			}
			frame.Camera = actual
			currentFrame, publication.Frame = frame, frame
		}
		if err := h.observeUnitCamera(p, frame.Camera); err != nil {
			if frame.Camera.PhysicalMain {
				return &unitFrameTimeFailure{cause: err}
			}
			return err
		}
		if frame.Camera.PhysicalMain {
			if h.mainCamera != physicalMain || h.unitFrame.detailManager != physicalDetail {
				return &unitFrameTimeFailure{cause: errors.New("Detail callback replaced the observed physical Main/manager")}
			}
			if err := h.observeMainCameraScript(p, &frame.Camera, physicalMain); err != nil {
				return &unitFrameTimeFailure{cause: err}
			}

			currentFrame, publication.Frame = frame, frame
		}
		if afterMain != nil && frame.Camera.PhysicalMain {
			if !frame.Camera.Script.Known {
				return &unitFrameTimeFailure{cause: errors.New("Main camera handoff requires the completed Script observation")}
			}
			binding := h.render.plotBinding
			check := func() error {
				owner, err := postMenuOwner(p)
				if err != nil {
					return err
				}
				if owner != h || !state.initialized || !h.render.live ||
					h.render.epoch != frame.Incarnation || h.render.plotBinding != binding ||
					state.incarnation != frame.Incarnation || state.ordinal != frame.Ordinal ||
					state.activeFrame != &currentFrame || currentFrame != frame ||
					h.mainCamera != physicalMain || state.detailManager != physicalDetail {
					return errors.New("Main camera handoff lost its actual SDK/WORLD/frame owner")
				}
				return nil
			}
			if err := check(); err != nil {
				return &unitFrameTimeFailure{cause: err}
			}
			if err := afterMain(frame); err != nil {

				return &unitFrameTimeFailure{cause: err}
			}
			if err := check(); err != nil {
				return &unitFrameTimeFailure{cause: err}
			}
		}

		state.sampleHighlightProcess()

		if err := h.publishWaterFrame(p, publication); err != nil {
			return err
		}
		launch, e := h.advanceWorldLaunch(p, frame)
		if e != nil {
			return &unitFrameTimeFailure{cause: e}
		}
		publication.Launch = launch
		if err := h.advanceEntityTime(p, frame.Delta); err != nil {
			return err
		}
		state.publishFrameInverse()
		if err := h.advanceTriggeredEffects(p, frame.Delta); err != nil {
			return err
		}

		if err := h.visualMissions.update(frame.Delta); err != nil {
			return err
		}
		positive := state.freezeScreen
		if !positive {
			positive = frame.RenderInterfaceOnly
		}
		if positive && !frame.CaptureWorld {
			return nil
		}
		var nextLatch *bool
		if !positive {
			value := h.cityScreen
			if !value {
				value = h.bareMapMode()
			}
			nextLatch = &value
		}

		if err := h.advanceFrameFog(publication); err != nil {
			return err
		}
		if err := h.selectWaterViews(p, publication); err != nil {
			return &unitFrameWaterFailure{err}
		}
		publication.TerrainPlanesVisible = h.plots.planes != nil && h.render.mask.Shows(presentation.RenderTerrainPlane)
		if err := h.dispatchUnitSpatial(p, publication); err != nil {
			return err
		}
		if nextLatch != nil {
			state.previous = *nextLatch
		}
		return nil
	}()
	publication, err = unitFramePublicationResult(publication, err)
	if err != nil {

		return publication, err
	}
	if err := h.captureUnitFrameBodies(frame, publication); err != nil {
		return nil, err
	}
	return publication, Check(p)
}

func unitFramePublicationResult(publication *presentation.UnitFramePublication, err error) (*presentation.UnitFramePublication, error) {
	if err == nil {
		return publication, nil
	}
	var stopped *unitFrameTimeFailure
	if errors.As(err, &stopped) {
		publication.Partial = append(publication.Partial, err.Error())
		return publication, err
	}
	if !unitFrameDrawRefusalOnly(err) {
		return nil, err
	}

	publication.Partial = append(publication.Partial, err.Error())
	return publication, nil
}

func unitFrameDrawRefusalOnly(err error) bool {
	for err != nil {
		switch err.(type) {
		case *unitFrameWaterFailure:
			return false
		case *nap.UnsupportedCurrent:
			return true
		}
		if _, joined := err.(interface{ Unwrap() []error }); joined {
			return false
		}
		wrapped, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = wrapped.Unwrap()
	}
	return false
}

func (sub *unitSubRuntime) prepareDrawRole(root int, shadow bool, call unitSubCall) error {
	if err := call.queries.check(); err != nil {
		return err
	}
	var camera nap.CurrentCullCamera
	if call.drawCamera != nil {
		camera = nap.OrdinaryCurrentCullCamera(unitCurrentShaderDrawCamera(call.drawCamera))
	}
	return sub.owner.tree.WithOrdinaryCull(root, camera, sub.modelOnly, func(pass *nap.CurrentCullPass) error {
		projection, err := pass.Projection()
		if err != nil {
			return err
		}
		return sub.captureCullDrawRole(root, shadow, call, projection)
	})
}

func (sub *unitSubRuntime) captureCullDrawRole(root int, shadow bool, call unitSubCall, projection nap.CurrentCullProjection) error {
	imports := sub.cullImports(shadow)
	spans, err := projection.Segments()
	if err != nil {
		return err
	}
	if len(spans) == 0 {
		return nil
	}
	bindingFor := func(span nap.CurrentCullProjection) (unitCullBinding, error) {
		item, err := span.Row(0)
		if err != nil {
			return unitCullBinding{}, err
		}
		if item.View.Import < 0 {
			return unitCullBinding{}, nil
		}
		identity, err := span.ImportIdentity()
		if err != nil {
			return unitCullBinding{}, err
		}
		return sub.bindCullImport(root, shadow, item, identity, imports)
	}

	var snapshot *nap.CurrentTree
	var parameters *nap.CurrentShaderParameterObservation
	if silvestris.X2() && call.drawCamera != nil && projection.ImportedParticleRole() {
		snapshot, parameters, err = sub.captureParticleRole(root, shadow, call, projection, spans, bindingFor)
		if err != nil || snapshot == nil {
			return err
		}

	}
	var packetBinding unitCullBinding
	if snapshot == nil && len(spans) == 1 {
		packetBinding, err = bindingFor(spans[0])
		if err != nil {
			return err
		}
	}
	packetImport := packetBinding.imported.origin != nil
	roleCompleted := snapshot != nil
	if packetImport {
		imported := packetBinding.imported
		{
			if imported.origin.Tree() != sub.owner.tree || call.drawCamera == nil {
				return errors.New("Unit packet lost its physical owner or reached camera")
			}
			capturePacket := presentation.CaptureCulledUnitRenderPacket
			if silvestris.X2() {
				capturePacket = presentation.CaptureMixedUnitRenderPacket
			}
			packet, family, err := capturePacket(imported.origin, root, packetBinding.source, *call.drawCamera, projection,
				func(resume func() (*presentation.OrdinaryRenderPacket, []*nap.CurrentNamedSkinDrawObservation, nap.CurrentRigidDrawClass, error)) (*presentation.OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error) {
					var projected *presentation.OrdinaryRenderPacket
					var family nap.CurrentRigidDrawClass
					var err error

					snapshot, parameters, err = sub.snapshotShaderDrawRole(root, call, projection,
						func() (rows []*nap.CurrentNamedRigidDrawObservation) {
							if projected != nil {
								for i := 0; i < projected.Len(); i++ {
									if row := projected.NamedRigidRow(i); row != nil {
										rows = append(rows, row)
									}
								}
							}
							return rows
						},
						func() ([]*nap.CurrentNamedSkinDrawObservation, *nap.CurrentShaderGlobalObservation, nap.CurrentRigidDrawClass, error) {
							var rows []*nap.CurrentNamedSkinDrawObservation
							projected, rows, family, err = resume()
							if err != nil {
								return nil, nil, 0, err
							}
							if projected == nil {

								return nil, nil, family, nil
							}
							if family != 0 {
								return nil, nil, 0, errors.New("Unit projection returned both a packet and a legacy family")
							}
							globals, err := call.queries.host.graphicsAssets.CaptureCurrentShaderGlobals(sub.owner.tree)
							return rows, globals, 0, err
						})
					roleCompleted = err == nil
					return projected, family, err
				})
			if err != nil {
				return err
			}
			if packet != nil {

				sub.drawViews = append(sub.drawViews, presentation.UnitCurrentView{
					Packet: packet, Cull: projection, View: packet.RootView(), Source: packetBinding.source,
					AssetRef: imported.reference, Shadow: shadow,
				})
				return nil
			}
			switch family {
			case nap.CurrentRigidDrawDefaultSkin, nap.CurrentRigidDrawSkin, nap.CurrentRigidDrawNamed, nap.CurrentRigidDrawParticles, nap.CurrentRigidDrawLegacyParticles, nap.CurrentRigidDrawGenerated:

			default:
				return errors.New("Unit projection returned neither a packet nor a known legacy family")
			}
		}
	}
	if !roleCompleted {
		var err error
		snapshot, parameters, err = sub.snapshotShaderDrawRole(root, call, projection, nil)
		if err != nil {
			return err
		}
	}

	globals, err := call.queries.host.graphicsAssets.CaptureCurrentShaderGlobals(snapshot)
	if err != nil {
		return err
	}
	for _, span := range spans {
		item, err := span.Row(0)
		if err != nil {
			return err
		}
		imported, err := bindingFor(span)
		if err != nil {
			return err
		}
		view := presentation.UnitCurrentView{Tree: snapshot, Cull: span, ShaderGlobals: globals, ShaderParameters: parameters, View: item.View, Source: item.Source, AssetRef: imported.imported.reference, Shadow: shadow}
		if item.View.Import < 0 {
			view.Generated = &presentation.UnitCurrentGeneratedView{Root: root, Object: item.Object}
		}
		sub.drawViews = append(sub.drawViews, view)
	}
	return nil
}
