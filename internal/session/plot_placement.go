//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "plot_art.h"
#include "plot_builder.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"slices"
	"strings"
)

func (h *services) plotPlacementDetails(p gamecore.Provider) (*lsystem.PlotDetail, error) {
	if h.entities.plotDetails != nil {
		return h.entities.plotDetails, nil
	}
	d := new(lsystem.PlotDetail)
	e := readCityDetailValues(p, h, map[string]*float32{
		"PLOT_LAYOUT_SIZE": &d.Size, "PLOT_LAYOUT_REGIONQUERY_SWELL": &d.RegionSwell,
		"PLOT_LAYOUT_NODE_WATERINESS": &d.NodeWater, "PLOT_LAYOUT_PRODUCTION_WATERINESS": &d.ProductionWater,
		"F_PLOTBUILDER_PBLEND": &d.DistanceFactor})
	if e != nil {
		return nil, e
	}
	h.entities.plotDetails = d
	return d, nil
}

func ApplyPlotRegions(p gamecore.Provider, replies []terrain.PlotRegionReply) (bool, error) {
	if len(replies) == 0 {
		return false, nil
	}
	h, e := postMenuOwner(p)
	if e != nil {
		return false, e
	}
	if err := h.entities.requirePlotContinuations(); err != nil {
		return false, err
	}
	for _, reply := range replies {
		q := reply.Request
		if q == nil {
			continue
		}
		b := h.entities.byHolder[h.entities.plotHolders[q.Serial]]
		if b == nil || b.Removed || b.PlotBody == nil || b.PlotBody.RegionRequest != q || b.plotRebuild != plotPlacementPending || b.plotReply != nil {
			continue
		}
		reply.Circles = slices.Clone(reply.Circles)
		b.plotReply = &reply
	}
	changed, e := h.finishPlotQueue(p)
	if changed {
		h.entities.visualRevision++
	}
	return changed, e
}

func (b *entityBinding) requirePlotContinuation() error {
	if b.plotFailure != nil {
		return b.plotFailure
	}
	if b.plotPoseActive || b.plotMaterializationActive || b.plotFrameActive || b.plotRebuild == plotPlacementCompleting || b.plotRebuild == plotRegionQuerying || b.plotRebuild == plotCommonRebuilding {
		b.plotFailure = errors.New("Plot continuation is already entered")
		return b.plotFailure
	}
	return nil
}

func (r *entityRegistry) requirePlotContinuations() error {
	for _, b := range r.byHolder {
		if b.Kind != PlotParentEntity || b.Removed {
			continue
		}
		if err := b.requirePlotContinuation(); err != nil {
			return err
		}
	}
	return nil
}

func (h *services) finishPlotQueue(p gamecore.Provider) (bool, error) {
	changed, _, err := h.drainPlotQueue(p, nil)
	return changed, err
}

func (h *services) finishPlotRegion(p gamecore.Provider, target *terrain.PlotRegionRequest) error {
	if target == nil || !slices.Contains(h.entities.plotQueue, target) {
		return errors.New("Plot region completion lacks its exact queued request")
	}
	changed, completed, err := h.drainPlotQueue(p, target)
	if changed {
		h.entities.visualRevision++
	}
	if err != nil {
		return err
	}
	if !completed {
		return errors.New("Plot region data did not complete its exact placement")
	}
	return nil
}

func (h *services) drainPlotQueue(p gamecore.Provider, target *terrain.PlotRegionRequest) (changed, completed bool, err error) {
	r := &h.entities
	for len(r.plotQueue) != 0 {
		q := r.plotQueue[0]
		b := r.byHolder[r.plotHolders[q.Serial]]
		if b != nil && !b.Removed {
			if err := b.requirePlotContinuation(); err != nil {
				return changed, false, err
			}
		}
		current := b != nil && !b.Removed && b.PlotBody != nil && b.PlotBody.RegionRequest == q && b.plotRebuild == plotPlacementPending
		if !current && q == target {
			return changed, false, errors.New("Plot region target is no longer the current placement")
		}
		if current && !q.Local && b.plotReply == nil {
			if target == nil {
				break
			}
			reply, err := h.requestPlotRegion(p, b, q)
			if err != nil {
				return changed, false, err
			}
			reply.Circles = slices.Clone(reply.Circles)
			b.plotReply = &reply
		}
		if current {
			if err := h.finishPlotRequest(p, b, q); err != nil {
				return changed, false, err
			}
			changed = true
		}

		r.plotQueue[0] = nil
		r.plotQueue = r.plotQueue[1:]
		if len(r.plotQueue) == 0 {
			r.plotQueue = nil
		}
		if q == target {
			return changed, true, nil
		}
	}
	if len(r.plotQueue) == 0 {
		r.plotQueue = nil
	}
	return changed, false, nil
}

func (r *entityRegistry) withdrawPlotPlacement(body *terrain.PlotBody) error {
	r.plotCircles.Remove(body.Serial)
	r.plotCircles.Remove(body.Ground)
	if err := body.PublishLayout(nil); err != nil {
		return err
	}
	body.ParentBound.Radius, body.GroundBound.Radius = 0, 0
	return nil
}

func (h *services) finishPlotRequest(p gamecore.Provider, b *entityBinding, q *terrain.PlotRegionRequest) (err error) {
	b.plotRebuild = plotPlacementCompleting
	defer func() {
		if b.plotFailure == nil && err != nil {
			b.plotFailure = err
		}
		if b.plotFailure != nil {
			err = b.plotFailure
		}
	}()
	r := &h.entities
	body, admitted := b.PlotBody, b.plotReply

	body.ParentFlags |= 4
	if body.Preparing == nil {
		return errors.New("missing current plot layout")
	}
	if err := r.withdrawPlotPlacement(body); err != nil {
		return err
	}
	v := body.Preparing.Clone()
	body.Preparing = &v
	var reason string
	if q.Local {
		reason, err = h.completeLocalPlot(p, b, &v)
	} else {
		reply := *admitted
		if !q.City {
			reply.Circles = append(slices.Clone(reply.Circles), r.plotCircles.Query(q.Point, q.Radius)...)
		}
		reason, err = h.completePlotGoals(p, b, reply, &v)
	}
	if b.plotFailure != nil {
		return b.plotFailure
	}
	if err != nil {
		return fmt.Errorf("Plot (%d,%d) CURRENT placement: %w", b.X, b.Y, err)
	}
	if b.Removed || r.byHolder[r.plotHolders[q.Serial]] != b || b.PlotBody != body ||
		body.RegionRequest != q || body.Preparing != &v || b.plotReply != admitted ||
		b.plotRebuild != plotPlacementCompleting || len(r.plotQueue) == 0 || r.plotQueue[0] != q {
		return errors.New("Plot placement lost its exact continuation owner")
	}
	if reason != "" {
		body.Deferred = reason
	}
	if reason != "" {
		return fmt.Errorf("Plot (%d,%d) CURRENT placement: %s", b.X, b.Y, reason)
	}
	if err := body.PublishLayout(&v); err != nil {
		return err
	}
	body.Deferred = ""
	body.Preparing = nil
	body.RegionRequest = nil
	b.plotReply = nil
	if h.render.plotPoseDomain == terrain.PlotPoseSource {
		if err := h.requirePlotExecutionPhase(b); err != nil {
			return err
		}
		if err := h.materializePlotPublication(p, b, q); err != nil {
			return err
		}
	}
	b.plotRebuild = plotIdle
	return nil
}

func (h *services) completePlotGoals(p gamecore.Provider, b *entityBinding, reply terrain.PlotRegionReply, v *terrain.PlotLayout) (reason string, err error) {

	var acquiredRows [][]terrain.PlotAsset
	defer func() {
		if reason != "" || err != nil {
			err = terrain.ReleasePlotAssetRoots(err, acquiredRows...)
			b.plotCurrent.KeepCleanup(err)

			v.Current = nil
		}
	}()
	d, e := h.plotPlacementDetails(p)
	if e != nil {
		return "", e
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok {
		return "", errors.New("missing plot relief")
	}
	def := h.entities.plotDefinition
	precision := def.Geometry.Precision
	if math.Float32bits(d.RegionSwell) != 0x7f7fffff {
		b.plotRegionMargin = d.RegionSwell
	}
	region, e := lsystem.NewRegionAt(reply.Circles, b.plotRegionMargin, precision)
	if e != nil {
		return "", e
	}
	twist, cut, e := def.PlotRootAttributes(v.Goals.Required)
	if e != nil {
		return "", e
	}
	q, body := reply.Request, b.PlotBody
	groundHeight, e := relief.HeightAt([3]float32{q.Point[0], q.Point[1], 0}, false)
	if e != nil {
		return "", e
	}
	water := relief.WaterElevation()
	frame, e := lsystem.ComposeCityRootPose(lsystem.CityRootPoseInput{PlotPoint: q.Point, PlotSize: body.PlotSize, LayoutSize: d.Size, RootWidth: def.Geometry.Nodes[def.Geometry.Root].Dimensions.Width, TwistRadians: twist, TerrainHeight: groundHeight, WaterHeight: water, BodyWorld: lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Translation: body.Point, Scale: 1}}, precision)
	if e != nil {
		return "", e
	}
	pool, e := h.entities.lsystemInstancePool()
	if e != nil {
		return "", e
	}
	plot := C.uintptr_t(b.sdk)
	placed, e := def.PlacePlotGoals(v.Goals, lsystem.PlotGoalContext{Facts: plotFacts(p, plot, *v), Seed: q.Seed, DistanceFactor: d.DistanceFactor, CropArea: v.CropArea, ProductionWater: d.ProductionWater, Ground: lsystem.CityNodePlacementContext{OwnerTransform: frame.World, NodeWateriness: d.NodeWater, WaterLevel: water, Precision: precision, TerrainHeight: func(p [3]float32) (float32, error) { return relief.HeightAt(p, false) }, RegionAllows: func(p [2]float32) (bool, error) { return region.Allows(p), nil }}}, pool)
	if e != nil {
		return "", e
	}
	v.Placement = &placed
	v.Cuts = nil
	v.Joined = nil
	if h.graphicsAssets == nil {
		return "Plot acquisition requires the initialized graphical SOURCE owner", nil
	}
	rebuild, current, batches, e := h.beginPlotCurrent(p, b)
	if e != nil {
		return "", e
	}
	site := nap.PlotContourSite{Point: q.Point, Height: func(at [3]float32) (float32, error) { return relief.HeightAt(at, true) }}

	nodeSite := func() (nap.PlotContourSite, error) {
		var pos C.x5_plot_position
		var fail C.x5_failure
		if C.x5_plot_position_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), &pos, &fail) == 0 {
			return nap.PlotContourSite{}, errors.New(C.GoString(&fail.text[0]))
		}
		return nap.PlotContourSite{Point: [2]float32{float32(pos.point_x), float32(pos.point_y)}, Height: func(at [3]float32) (float32, error) {
			current, ok := h.landscape.(*terrain.Relief)
			if !ok {
				return 0, errors.New("forced node contour lacks its current Landscape")
			}
			water := current.WaterElevation()
			height, err := current.HeightAt(at, false)
			if err != nil {
				return 0, err
			}
			if water > height {
				height = water
			}
			return height, nil
		}}, nil
	}
	var direct, shadows, buildings []terrain.PlotAsset
	for i := 0; i <= len(placed.Models); i++ {
		done := i == len(placed.Models)

		if cut >= math.Float32frombits(0x3c23d70a) && (done || placed.Models[i].Generic) {
			v.Cuts = append(v.Cuts, lsystem.Circle{Center: q.Point, Radius: cut, Kind: 5})
			cut = 0
		}
		if done {
			break
		}
		goal := &placed.Models[i]
		art := def.Nodes[goal.Reference.Node].Art[goal.Reference.Ordinal]
		cutResource := func() error {
			input := lsystem.InstanceFootprintInput{Dimensions: def.Geometry.Nodes[goal.Reference.Node].Dimensions, Transform: goal.Instance}
			record, err := lsystem.PlotFootprintCut(input, frame.World)
			if err == nil {
				v.Cuts = append(v.Cuts, record)
			}
			return err
		}
		models, reason, e := h.placedPlotAsset(p, art, goal, frame.RelativeToBody, v.ImprovementWorked, precision, cutResource, batches, site, nodeSite)
		acquiredRows = append(acquiredRows, models)
		if e != nil {
			return "", e
		}
		if reason != "" {
			return reason, nil
		}
		for _, model := range models {
			switch {
			case model.Piece == nil || !model.Piece.Batch:
				if why, e := current.Append(&model, false); why != "" || e != nil {
					return why, e
				}
				direct = append(direct, model)
			case model.Piece.Attachment == nap.PlotShadow:
				shadows = append(shadows, model)
			default:
				buildings = append(buildings, model)
			}
		}
	}
	v.Joined, e = batches.Join()
	if e != nil {
		return "", e
	}
	for _, batch := range v.Joined {
		if batch.Attachment == nap.PlotBuildings {
			continue
		}
		if h.entities.plotGroundOffsets == nil {
			offsets := new(terrain.PlotGroundOffsets)
			if e := readCityDetailValues(p, h, map[string]*float32{"CITY_GROUND_ZOFFSET_PLAINS": &offsets.Plains, "CITY_GROUND_ZOFFSET_HILLS": &offsets.Hills}); e != nil {
				return "", e
			}
			h.entities.plotGroundOffsets = offsets
		}
		groundWorld := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1, Translation: body.Point}
		if e := relief.ContourPlotBatch(batch, groundWorld, [3]float32{0, 0, 1}, *h.entities.plotGroundOffsets); e != nil {
			return "", e
		}
	}
	v.Placed = append(append(direct, shadows...), buildings...)
	missing := *v
	if placed.PartImprovement {
		missing.Improvement = -1
	}
	if placed.PartBonus {
		missing.Bonus = -1
	}
	if reason, e := h.appendPlotFallback(p, b, rebuild, current, v, missing); reason != "" || e != nil {
		return reason, e
	}
	for i := len(direct); i < len(v.Placed); i++ {
		if why, e := current.Append(&v.Placed[i], false); why != "" || e != nil {
			return why, e
		}
	}

	acquiredRows = nil
	return h.finishPlotCurrent(p, b, rebuild, current, batches, relief, v)
}

func (h *services) completeLocalPlot(p gamecore.Provider, b *entityBinding, v *terrain.PlotLayout) (reason string, err error) {
	defer func() {
		if reason != "" || err != nil {
			b.plotCurrent.KeepCleanup(err)
			v.Current = nil
		}
	}()
	if h.graphicsAssets == nil {
		return "Plot acquisition requires the initialized graphical SOURCE owner", nil
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok {
		return "", errors.New("missing plot relief")
	}
	rebuild, current, batches, e := h.beginPlotCurrent(p, b)
	if e != nil {
		return "", e
	}
	if reason, e := h.appendPlotFallback(p, b, rebuild, current, v, *v); reason != "" || e != nil {
		return reason, e
	}
	return h.finishPlotCurrent(p, b, rebuild, current, batches, relief, v)
}

func (h *services) beginPlotCurrent(p gamecore.Provider, b *entityBinding) (*terrain.PlotBody, *terrain.PlotCurrentBuilder, *terrain.PlotBatchRows, error) {
	sun, e := h.currentSunCapture(p)
	if e != nil {
		return nil, nil, nil, e
	}
	unitLight, mechLight, e := h.currentNamedLightCaptures(p)
	if e != nil {
		return nil, nil, nil, e
	}
	rebuild := *b.PlotBody
	rebuild.Host = h.plotHostState(sun, unitLight, mechLight)
	current := b.plotCurrent
	attach := h.currentAttachServices(p)
	if current == nil {
		current, e = b.PlotBody.BeginPlotCurrentWithMetadata(&rebuild, &h.inlineTime, attach, h.graphicsAssets)
		b.plotCurrent = current
		ground := h.entities.byHolder[b.ground]
		if ground == nil || ground.Kind != PlotGroundEntity {
			return nil, nil, nil, errors.Join(e, errors.New("Plot CURRENT lost its Ground entity owner"))
		}
		ground.plotCurrent = current
	} else {
		e = current.BeginRebuild(&rebuild, attach)
	}
	if e != nil {
		return nil, nil, nil, e
	}
	h.bindPlotAttachmentIsolation(attach, b)
	if e := current.BindAnimationServices(h.plotAnimationServices(&rebuild)); e != nil {
		return nil, nil, nil, e
	}
	if e := current.BindFogSourceTexture(h.currentFogSourceTexture); e != nil {
		return nil, nil, nil, e
	}
	if b.plotBatches != nil {
		return nil, nil, nil, errors.New("Plot construction still owns an earlier batch context")
	}
	b.plotBatches = new(terrain.PlotBatchRows)
	batches := b.plotBatches
	return &rebuild, current, batches, nil
}

func (h *services) appendPlotFallback(p gamecore.Provider, b *entityBinding, rebuild *terrain.PlotBody, current *terrain.PlotCurrentBuilder, v *terrain.PlotLayout, selection terrain.PlotLayout) (string, error) {
	if b == nil || b.PlotBody == nil {
		return "", errors.New("Plot fallback has no Parent")
	}
	o := plotFallbackBorrow{registry: &h.entities, binding: b, body: b.PlotBody, layout: v, current: current, request: b.PlotBody.RegionRequest, reply: b.plotReply}
	if err := o.check(); err != nil {
		return "", err
	}
	v.Fallback = nil
	if selection.Improvement < 0 && selection.Bonus < 0 {
		return "", nil
	}

	if err := h.plotFallbackCall(p, o, func() error {
		var err error
		rebuild.Frozen, err = ClientOption(p, true, 5)
		return err
	}); err != nil {
		return "", err
	}
	for _, improvement := range []bool{true, false} {
		id := selection.Bonus
		if improvement {
			id = selection.Improvement
		}
		if id < 0 {
			continue
		}
		v.Fallback = append(v.Fallback, terrain.PlotAsset{Improvement: improvement})
		a := &v.Fallback[len(v.Fallback)-1]
		if why, err := current.AppendFallbackSource(a, h.plotFallbackSource(p, o, selection, improvement)); why != "" || err != nil {
			if why == "" {
				if ownerErr := o.check(); ownerErr != nil {
					return "", errors.Join(err, ownerErr)
				}
				isolated, diagnosticErr := h.isolatePlotFallback(b, v, a, err)
				if diagnosticErr != nil {
					return "", errors.Join(err, diagnosticErr)
				}
				if isolated {
					continue
				}
			}
			return why, err
		}
	}
	return "", nil
}

func (h *services) plotContourOffset(p gamecore.Provider, plot uintptr) (float32, error) {
	var hills C.int
	var fail C.x5_failure
	if C.x5_plot_fact_v1(p.Handle, p.Base, C.uintptr_t(plot), C.X5_PB_HILLS, 0, &hills, &fail) == 0 {
		return 0, errors.New(C.GoString(&fail.text[0]))
	}
	name := "CITY_GROUND_ZOFFSET_PLAINS"
	if hills != 0 {
		name = "CITY_GROUND_ZOFFSET_HILLS"
	}
	var offset float32
	e := readCityDetailValues(p, h, map[string]*float32{name: &offset})
	return offset, e
}

func (h *services) finishPlotCurrent(p gamecore.Provider, b *entityBinding, rebuild *terrain.PlotBody, current *terrain.PlotCurrentBuilder, batches *terrain.PlotBatchRows, relief *terrain.Relief, v *terrain.PlotLayout) (string, error) {
	body := b.PlotBody
	if reason, e := current.Finish(v, batches); reason != "" || e != nil {
		return reason, e
	}
	reason, e := relief.PrepareCurrentPlotContours(v, func() (float32, error) {
		return h.plotContourOffset(p, b.sdk)
	})
	if reason != "" || e != nil {
		return reason, e
	}
	if h.render.plotPoseDomain == terrain.PlotPoseSource {
		if err := h.requirePhysicalPlotLayout(p, b, current, v); err != nil {
			return "", err
		}
	} else {

		for _, a := range v.ModelsInAttachmentOrder() {
			if a.KFM == "" {
				continue
			}
			action, e := h.plotDepartureAction(a.KFM)
			if e != nil {
				return "", e
			}
			if action.Sequence == nil {
				continue
			}
			if a.PlacedModel == nil || a.PlacedModel.Clip == nil {

				return "", fmt.Errorf("Plot %s departure action4 requires its retained physical animation wrapper", a.KFM)
			}
			clip, e := a.PlacedModel.BindAction(action)
			if e != nil {
				return "", e
			}
			ok, e := clip.SamePlotLocals(a.PlacedModel.Clip)
			if e != nil {
				return "", e
			}
			if !ok {
				return "Plot departure requires sampled actor bounds", nil
			}
		}
	}
	parent, e := v.Current.Parent.ContourBounds()
	if e != nil {
		return "", e
	}
	ground, e := v.Current.Ground.ContourBounds()
	if e != nil {
		return "", e
	}
	width, height := relief.PlotDimensions()
	if v.ParentContour {
		body.ParentDescriptor = parent.AfterGeometry
	}
	if v.Current.Ground.HasGeometry() {
		body.GroundDescriptor = ground.AfterGeometry
	}
	v.Cuts = v.WithMarkerCuts(v.Cuts)

	h.entities.plotCircles.SetAt(body.Serial, body.ParentDescriptor, parent.BeforeActor, parent.BeforeActor, v.Cuts, width, height, body.PlotSize)
	groundCuts := v.Current.Ground.CutTrees().AppendCircles(nil)
	h.entities.plotCircles.SetAt(body.Ground, body.GroundDescriptor, ground.BeforeActor, ground.BeforeActor, groundCuts, width, height, body.PlotSize)
	if reason, e := v.Current.FinishActorsWithReceivers(rebuild.Host, terrain.PlotAnimationReceivers{Sound: h.plotConstructionSound(p, b, current), Effect: h.plotConstructionEffect(p, b, current)}); reason != "" || e != nil {
		return reason, e
	}
	parent, ground, reason, e = rebuild.FinalizePlotGeometry(v)
	if e != nil || reason != "" {
		return reason, e
	}
	body.ParentBound, body.GroundBound = parent.Full, ground.Full
	h.entities.plotCircles.UpdateBody(body.Serial, parent.Full)
	h.entities.plotCircles.UpdateBody(body.Ground, ground.Full)

	clone := func(source *nap.CurrentTree) (*nap.CurrentTree, error) {
		return presentation.CloneCurrentTree(source, &h.inlineTime, h.particleProcess)
	}
	publication, e := current.SnapshotCurrent(v.Current, clone)
	if e != nil {
		return "", e
	}
	v.Current = publication

	body.Host = rebuild.Host

	body.Frozen = rebuild.Frozen
	return "", nil
}

func (h *services) placedPlotAsset(p gamecore.Provider, art lsystem.ArtRefDefinition, goal *lsystem.PlotGoalPlacement, frame lsystem.DefinitionTransform, worked bool, precision lsystem.DefinitionPrecision, cutResource func() error, batches *terrain.PlotBatchRows, site nap.PlotContourSite, nodeSite func() (nap.PlotContourSite, error)) (out []terrain.PlotAsset, reason string, err error) {
	goalArt := strings.EqualFold(art.Group, "goal")
	if !goalArt && !strings.EqualFold(art.Group, "art") {
		return nil, "resource finalizer pending for " + art.Name, nil
	}
	nif, hasNIF := lsystem.CityScalarText(art.Attributes, "NIF")
	kfm, hasKFM := lsystem.CityScalarText(art.Attributes, "KFM")
	id, found := h.entities.plotImprovements[art.Target]
	if goalArt && (!hasNIF || !hasKFM) {
		if !found {
			return nil, "unknown improvement requires debug sphere: " + art.Target, nil
		}
		var info C.x5_plot_asset
		var fail C.x5_failure
		if C.x5_plot_asset_v1(p.Handle, p.Base, 1, C.int(id), &info, &fail) == 0 {
			return nil, "", errors.New(C.GoString(&fail.text[0]))
		}
		var e error
		if !hasNIF {
			nif, e = h.codePage.Decode([]byte(C.GoString(info.nif)))
			if e != nil {
				return nil, "", e
			}
		}
		if !hasKFM {
			kfm, e = h.codePage.Decode([]byte(C.GoString(info.kfm)))
			if e != nil {
				return nil, "", e
			}
		}
	}
	batch := !goalArt && !hasKFM
	if !goalArt && !hasNIF {
		nif = "Error.nif"
	}
	if !goalArt && hasKFM && kfm == "" {
		return nil, "empty explicit actor manager for " + art.Name, nil
	}
	if nif == "" {
		return nil, "", nil
	}
	named := strings.Contains(nif, "::")
	if named && goalArt && kfm != "" {
		return nil, "", nil
	}
	rotate, e := lsystem.CityScalarBool(art.Attributes, "bApplyRotation")
	if e != nil {
		return nil, "", e
	}
	tr := lsystem.PlotModelFrame(goal.Instance, art.Transform, frame, rotate, precision)
	rot := tr.Rotation
	group, grouped := lsystem.CityScalarText(art.Attributes, "szBatchGroup")
	grouped = grouped && batch
	if !grouped && (rot[2] != 0 || rot[5] != 0 || rot[6] != 0 || rot[7] != 0 || rot[8] != 1 || tr.Scale < 0) {
		return nil, "three-dimensional model transform required for " + art.Name, nil
	}
	var sequence uint16
	if kfm != "" {
		id, e := lsystem.CityScalarInt(art.Attributes, "iPlayAnimationID", -1)
		if e != nil {
			return nil, "", e
		}
		if id == -1 {
			id = 2
			if worked {
				id = 3
			}
		}
		sequence = uint16(id)
	}
	var pre *string
	if named {
		text, hasPre := lsystem.CityScalarText(art.Attributes, "szPretranslate")
		if hasPre {
			pre = &text
		}
	}
	acquired, e := h.graphicsAssets.AcquireDetachedPlot(nif, pre)
	if terrain.PlotCleanupPending(e) {
		return nil, "", e
	}
	if errors.Is(e, fs.ErrNotExist) {
		return nil, "", nil
	}
	if e != nil {
		var pathErr *fs.PathError
		if errors.As(e, &pathErr) || errors.Is(e, io.ErrUnexpectedEOF) || errors.Is(e, io.EOF) {
			return nil, "", e
		}
		return nil, fmt.Sprintf("model %s: %v", nif, e), nil
	}
	defer func() {
		if len(out) == 0 || reason != "" || err != nil {
			err = terrain.ReleasePlotAcquisition(err, acquired)
			out = nil
		}
	}()
	contour, forced := lsystem.CityScalarText(art.Attributes, "szForceContourNode")
	if forced && batch && !grouped {
		if e := acquired.PlaceStaticContour(tr, contour, nodeSite); e != nil {
			return nil, "", e
		}
	}
	model, e := h.graphicsAssets.DescribePlacedPlot(acquired, "", 0)
	if e != nil {
		return nil, "", e
	}
	forcedName, hasForce := lsystem.CityScalarText(art.Attributes, "szForceContourGeometry")
	if grouped && hasForce && forcedName == "" {
		return nil, "unnamed joined geometry requires forced contour", nil
	}
	groundDepth, e := lsystem.CityScalarBool(art.Attributes, "bZMode_Ground")
	if e != nil {
		return nil, "", e
	}
	pieces, pending, e := model.CurrentPlotPieces(batch, groundDepth, grouped)
	if e != nil || pending != "" {
		return nil, pending, e
	}
	if grouped {
		var heights nap.PlotNodeHeights
		if forced {
			heights, e = model.ContourBatchNodes(tr, contour, site, precision)
			if e != nil {
				return nil, "", e
			}
		}
		for _, piece := range pieces {
			if e := batches.AddCurrent(acquired, model, piece, group, nif, tr, precision, heights); e != nil {
				return nil, "", e
			}
		}
	}
	var cutDefault int32
	if !goalArt {
		force, e := lsystem.CityScalarBool(art.Attributes, "bForceGround")
		if e != nil {
			return nil, "", e
		}
		if force {
			cutDefault = 1
		}
	}
	cut, e := lsystem.CityScalarInt(art.Attributes, "bCutTrees", cutDefault)
	if e != nil {
		return nil, "", e
	}
	if cut != 0 {
		if e := cutResource(); e != nil {
			return nil, "", e
		}
	}
	if grouped {
		return nil, "", nil
	}
	base := terrain.PlotAsset{Placement: tr, PlacedModel: model, Goal: goal, Improvement: goalArt, NIF: nif, KFM: kfm, Sequence: int(sequence), ArtScale: tr.Scale, GlobalScale: 1, LocalOffset: [2]float32{tr.Translation[0], tr.Translation[1]}, LocalHeight: tr.Translation[2], FacingDegrees: float32(math.Atan2(float64(rot[3]), float64(rot[0])) * 180 / math.Pi)}
	base.SetAcquiredPlot(acquired)
	if forced && !batch {
		base.SetNodeContour(contour, nodeSite)
	}
	if hasForce {
		base.ForceContour = &forcedName
	}
	if len(pieces) == 0 && !batch {
		return []terrain.PlotAsset{base}, "", nil
	}
	for _, piece := range pieces {
		a := base
		a.Piece = piece
		if piece.Static {
			a.KFM = ""
		}
		out = append(out, a)
	}
	return out, "", nil
}
