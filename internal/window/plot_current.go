//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
)

type plotCurrentScene struct {
	source                           *terrain.PlotCurrent
	parent, ground                   *nap.CurrentTree
	parentExecution, groundExecution *nap.CurrentPlotExecution
	publicationKey                   plotActorPublicationKey
	actorChanges                     int
	effects                          spatialFigure
	ordinaryViews                    []nap.CurrentView
	effectReport                     PlotEffectDrawReport
	refusal                          string
	report                           []ParticleDrawReport
	drawPrepared, drawVisible        bool
	drawFrameOrdinal                 uint64
	released                         bool
}

func (l *Land) clonePlotCurrent(source *terrain.PlotCurrent) (result *plotCurrentScene, err error) {
	result = &plotCurrentScene{source: source}
	staged := result
	defer func() {
		if err != nil {
			staged.release(l.window)
		}
	}()
	result.parent, result.parentExecution, err = presentation.ClonePlotCurrentTree(source.Parent, &l.units.inlineTime, l.particleProcess)
	if err != nil {
		return nil, err
	}
	result.ground, result.groundExecution, err = presentation.ClonePlotCurrentTree(source.Ground, &l.units.inlineTime, l.particleProcess)
	if err != nil {
		return nil, err
	}
	for role, tree := range []*nap.CurrentTree{result.parent, result.ground} {
		if role == 0 {
			continue
		}
		for _, origin := range tree.Imports() {
			if origin.Runtime() == nil {
				continue
			}
			view, err := origin.View(-1, tree.Root())
			if err != nil {
				return nil, err
			}
			pose, err := tree.Instance(view)
			if err != nil {
				return nil, err
			}
			if len(pose.Shapes) != 0 {
				shape := pose.Shapes[0]
				return nil, fmt.Errorf("Plot CURRENT effect rigid geometry requires its own draw receiver: role=%s import_source=%q import_root=%d view=%+v runtime=%T shapes=%d first_object=%d first_name=%q shader=%q shader_implementation=%d bones=%d hidden=%t geometry_data_record=%d",
					[...]string{"Parent", "Ground"}[role], origin.SourceModelPath(), origin.Root(), view, origin.Runtime(),
					len(pose.Shapes), shape.Object, shape.Name, shape.Shader, shape.ShaderImplementation,
					shape.Bones, shape.Hidden, shape.Data.RecordIndex)
			}
		}
	}
	groundParticles, err := presentation.CurrentParticles(result.ground)
	if err != nil {
		return nil, err
	}
	if len(groundParticles) != 0 {
		return nil, errors.New("Plot Ground particles require their separate draw class")
	}
	return result, nil
}
func (c *plotCurrentScene) release(w *Window) {
	if c == nil || c.released {
		return
	}
	if c.parentExecution != nil {
		c.parentExecution.Close()
	}
	if c.groundExecution != nil {
		c.groundExecution.Close()
	}
	c.drawPrepared, c.drawVisible = false, false
	c.drawFrameOrdinal = 0
	c.effects.release(w, w != nil)
	c.effects = spatialFigure{}
	c.ordinaryViews = nil
	c.report = nil
	c.effectReport = PlotEffectDrawReport{}
	c.released = true
}

func (c *plotCurrentScene) exchangeRootSun(host *terrain.PlotHostState) error {
	if host == nil || host.Sun == nil {
		return nil
	}
	for _, tree := range []*nap.CurrentTree{c.parent, c.ground} {
		if err := tree.ExchangeRootSunLight(host.Sun); err != nil {
			return err
		}
	}
	return nil
}

func (c *plotCurrentScene) selectFrozen(assets []terrain.PlotAsset, frozen bool) error {
	for _, asset := range assets {
		if asset.Current != nil && asset.Current.Wrapper >= 0 {
			if err := c.parent.SelectFrozen(asset.Current.Wrapper, frozen); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *plotModelFigure) selectedReport(frozen, admitted bool) PlotModelReport {
	if frozen && m.alternate != nil {
		return m.alternate.selectedReport(false, admitted)
	}
	report := m.details
	report.Limitations = slices.Clone(report.Limitations)
	if m.sharedCurrent != nil {
		report.Shapes, report.Triangles = 0, 0
		report.Textures = nil
		report.Partial = slices.Clone(report.Partial)

		var scope nap.CurrentView
		var scopeErr error
		origin, exists := m.sharedCurrent.parent.ImportAt(m.sharedView.Import)
		if !exists || origin == nil {
			scopeErr = errors.New("Plot shared report lost its model import")
		} else {
			scope, scopeErr = origin.View(m.sharedView.Root, m.sharedView.Space)
		}
		if scopeErr != nil {
			report.Partial = append(report.Partial, scopeErr.Error())
		}
		for _, draw := range m.sharedCurrent.effectReport.Draws {
			if scopeErr != nil || draw.Particle || draw.Import != scope.Import || !m.sharedCurrent.parent.VisibleFrom(scope.Root, int(draw.Object)) {
				continue
			}
			report.Shapes++
			report.Triangles += draw.Triangles
			report.Textures = append(report.Textures, draw.Textures...)
		}
		report.Partial = append(report.Partial, m.sharedCurrent.effectReport.Partial...)
		report.Submission = &PlotModelSubmission{Admitted: admitted}
		if admitted {
			report.Submission.Shapes, report.Submission.Triangles = report.Shapes, report.Triangles
		}
		return report
	}
	if m.ref.Current != nil || m.sourceImageFrame != 0 {
		report.Partial = slices.Clone(report.Partial)
		report.Shapes, report.Triangles = 0, 0
		report.Textures = nil
		reportParts := func(parts []spatialPart, textures []SceneTexture) {
			report.Textures = append(report.Textures, textures...)
			for i, part := range parts {
				if part.mesh != nil && part.visible {
					report.Shapes++
					report.Triangles += len(m.mesh.Shapes[i].Data.TriangleIndices) / 3
				}
				if part.mesh != nil && !part.visible && !m.mesh.Shapes[i].Hidden {
					issue := ""
					if part.currentDecals != nil {
						issue = part.currentDecals.issue
					}
					if issue == "" {
						issue = part.currentEnvironmentIssue
					}
					if issue == "" && part.currentLight != nil {
						issue = part.currentLight.issue
					}
					if issue != "" {
						report.Partial = append(report.Partial, fmt.Sprintf("%s #%d: %s", m.mesh.Shapes[i].Name, m.mesh.Shapes[i].Object, issue))
					}
				}
			}
		}
		if m.sourceImageFrame == 0 || m.sourceImagesUsed > 0 {
			reportParts(m.parts, m.details.Textures)
		}
		for i := 0; i+1 < m.sourceImagesUsed && i < len(m.images); i++ {
			reportParts(m.images[i].parts, m.images[i].report.Textures)
			report.Partial = append(report.Partial, m.images[i].report.Partial...)
		}
		report.Submission = &PlotModelSubmission{Admitted: admitted}
		if admitted {
			report.Submission.Shapes, report.Submission.Triangles = report.Shapes, report.Triangles
		}
	}
	return report
}

func (l *Land) publishCurrentPlotModel(n *plotNodes, m *plotModelFigure) error {
	if m.materialFailure != nil {
		return m.materialFailure
	}
	if m.sharedCurrent != nil {
		if m.sharedCurrent != n.current || m.sharedCurrent.released {
			return errors.New("Plot runtime descriptor lost its shared layout owner")
		}
		if m.alternate != nil {
			return l.publishCurrentPlotModel(n, m.alternate)
		}
		return nil
	}
	if err := l.publishCurrentPlotModelUnder(n, m, m.root, m.parts, m.materialAttempted, nil, vec3{}, &m.details); err != nil {
		return err
	}
	if m.alternate != nil {
		return l.publishCurrentPlotModel(n, m.alternate)
	}
	return nil
}

func (l *Land) publishCurrentPlotModelUnder(n *plotNodes, m *plotModelFigure, root nodeRef, parts []spatialPart, attempted []bool, view *presentation.WorldFrame, shift vec3, report *PlotModelReport) error {
	if _, err := m.bindCamera(l, n, view); err != nil {
		return err
	}
	if err := m.mesh.Apply(nil); err != nil {
		return fmt.Errorf("Plot CURRENT %s: %w", m.details.Path, err)
	}
	s := scene{w: l.window}
	for i := range parts {
		part := &parts[i]
		shape := &m.mesh.Shapes[i]
		if part.mesh == nil && i < len(attempted) && !attempted[i] && (m.ref.Current == nil || !shape.Hidden) {

			attempted[i] = true
			m.diagnostics = l.plotMaterialDiagnostics(n, placedModelOwner{serial: m.details.Owner})
			err := l.materializePlotPartUnder(n, m, i, root, part, report)
			if err == nil && part.mesh != nil {
				if m.materialFog == nil || !m.materialFog.reached {
					err = errors.New("legacy CURRENT first materialization has no reached Plot fog publication")
				} else {
					err = l.bindModelMapFog(part, *m.materialFog, [3]float32{shift.X, shift.Y, shift.Z})
				}
			}
			if err != nil {

				m.materialFailure = err
				receiver := spatialFigure{parts: parts}
				receiver.release(l.window, true)
				return err
			}
		}
		if part.mesh == nil {
			continue
		}
		if view != nil {
			if m.materialFog == nil || !m.materialFog.reached {
				return errors.New("Plot image lost its actual materialization Surface")
			}
			if err := l.bindModelMapFog(part, *m.materialFog, [3]float32{shift.X, shift.Y, shift.Z}); err != nil {
				return err
			}
		}
		visible := !shape.Hidden
		if visible {
			var err error
			visible, err = l.publishCurrentDecals(shape, part)
			if err != nil {
				return err
			}
		}
		if visible {
			var err error
			visible, err = l.publishCurrentEnvironment(n, m, shape, part)
			if err != nil {
				return err
			}
		}
		if visible && part.currentLight != nil {
			var err error
			visible, err = l.publishCurrentRigidLight(n, m, shape, part)
			if err != nil {
				return err
			}
		}
		if part.visible != visible {
			part.visible = visible
			s.set(part.node, "set_visible", part.visible)
		}
		if !part.visible {
			continue
		}
		if shape.Material != nil && shape.Material.Alpha != part.alpha {
			part.alpha = shape.Material.Alpha
			part.currentParameter(&s, "opacity", float64(part.alpha))
		}
		if err := m.setMapping(&s, shape, part); err != nil {
			return err
		}
		pointsChanged := false
		for i, p := range shape.Positions {
			if part.points[i] != [3]float32{p.X, p.Z, -p.Y} {
				pointsChanged = true
				break
			}
		}
		m.posePart(n, l, shape, part)
		if part.resident != nil {
			transform, err := m.mesh.CurrentDrawTransform(shape.Object)
			if err != nil {
				return err
			}
			if transform != part.resident.transform {
				if err := l.window.publishResidentTransform(part, transform); err != nil {
					return err
				}
			}
			continue
		}
		if shape.Bones != 0 && part.currentLight != nil {
			if !plotSkinEnvironmentCandidate(shape) || len(shape.Normals) != len(part.normalSource) {
				return errors.New("Plot Skin changed its lit surface")
			}
			if setPlotSkinNormals(part, shape) || pointsChanged {
				if err := uploadSpatialDeformed(part, shape, 0); err != nil {
					return err
				}
			}
			continue
		}
		var failure C.x5_win_error
		if pointsChanged && C.x5_unit_mesh_update(part.mesh, (*C.float)(unsafe.Pointer(unsafe.SliceData(part.points))), C.size_t(len(part.points)), &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		if part.auxLighting {
			uv := shape.Data.UVSets[shape.Texturing.Textures[0].UVSet]
			if C.x5_unit_mesh_uv(part.mesh, (*C.float)(unsafe.Pointer(unsafe.SliceData(uv))), (*C.float)(unsafe.Pointer(unsafe.SliceData(part.auxUV))), C.size_t(len(part.points)), &failure) == 0 {
				return errors.New(C.GoString(&failure.text[0]))
			}
		}
	}
	if s.err != nil {
		return s.err
	}
	l.report.PlotPoseSamples++
	return nil
}

func (l *Land) failCurrentPlotEffects(c *plotCurrentScene, err error) error {
	failure := errors.Join(err, l.hideCurrentFigure(&c.effects))
	c.report = c.report[:0]
	c.effectReport = PlotEffectDrawReport{Role: "Parent", Partial: []string{failure.Error()}}
	c.effects.report = UnitFigureReport{Partial: slices.Clone(c.effectReport.Partial)}
	return failure
}

func (l *Land) animateCurrentPlots(delta float64) (err error) {
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	if math.IsNaN(delta) || math.IsInf(delta, 0) || delta < 0 {
		return errors.New("invalid Plot frame duration")
	}

	defer func() { err = l.failPlotContinuation(err) }()

	sourceOwnedPose := l.plotPublications != nil && l.plotPublications.poseDomain == PlotPoseSource
	if err = l.flushPlotProjection(); err != nil {
		return err
	}
	for _, id := range l.units.plotOrder {
		n := l.units.plotOwners[id]
		if n == nil {
			continue
		}
		if sourceOwnedPose && l.plotFrameOrdinal != 0 {
			if err := l.publishSourcePlotAdmission(n); err != nil {
				return err
			}
			continue
		}
		if n.current != nil {
			n.current.drawPrepared = false
		}

		candidate := l.currentPlotDrawCandidate(n)
		pose := !sourceOwnedPose && candidate && n.parentFlags&6 != 0
		if pose {
			n.elapsed = float32(pc24.Add(float64(n.elapsed), pc24.Mul(float64(float32(delta)), float64(n.rate))))
		}
		if n.current == nil {
			if pose {
				n.parentFlags &^= 2
			}
			continue
		}
		c := n.current

		if err := c.exchangeRootSun(n.host); err != nil {
			return l.failCurrentPlotEffects(c, fmt.Errorf("Plot %d shared Sun bank: %w", id.serial, err))
		}
		presentation.BindCurrentParticleProcess(c.parent, l.particleProcess)
		presentation.BindCurrentParticleProcess(c.ground, l.particleProcess)
		if pose {
			if n.activeVisible {
				relief, _ := l.source.LightingSource()
				if relief == nil {
					return l.failCurrentPlotEffects(c, errors.New("Plot CURRENT frame has no active relief"))
				}
				if err := relief.AdvancePlotExecutionWithReceivers(c.source.Parent, c.parent, c.parentExecution, n.elapsed, n.host, terrain.PlotAnimationReceivers{Sound: l.currentPlotSoundReceiver(id, n), Effect: l.currentPlotEffectReceiver(id, n)}); err != nil {
					return l.failCurrentPlotEffects(c, fmt.Errorf("Plot %d: %w", id.serial, err))
				}
			}
			n.parentFlags &^= 2
		}
		if err := l.prepareCurrentPlotDraw(n, candidate); err != nil {
			return err
		}
	}
	return nil
}

func (l *Land) currentPlotDrawCandidate(n *plotNodes) bool {
	return l.worldMask.Shows(presentation.RenderPlotBuilder) && n.parentFlags&0x20 != 0 && n.parentFlags&0x40 == 0 && l.worldSphereInFrustum(n.descriptor.Center, n.descriptor.Radius, n.plotSize)
}

func (l *Land) PrepareCurrentPlotDraw() (err error) {
	if l == nil {
		return errors.New("Plot draw preparation requires a live Land")
	}
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	if l.root == nil {
		return errors.New("Plot draw preparation requires a live Land")
	}
	if err := l.window.check(); err != nil {
		return err
	}
	if l.window.drawRunning {
		return errors.New("Plot source preparation cannot run inside renderer pre-draw")
	}
	defer func() { err = l.failPlotContinuation(err) }()
	if l.units == nil {
		return nil
	}
	if err = l.flushPlotProjection(); err != nil {
		return err
	}
	for _, id := range l.units.plotOrder {
		n := l.units.plotOwners[id]
		if n == nil || n.current == nil {
			continue
		}
		c := n.current
		if c.released {
			return fmt.Errorf("Plot %d preparation lost its live execution", id.serial)
		}
		if l.plotPublications != nil && l.plotPublications.poseDomain == PlotPoseSource && l.plotFrameOrdinal != 0 {
			if c.drawPrepared && c.drawFrameOrdinal == l.plotFrameOrdinal {
				continue
			}
			if err := l.publishSourcePlotAdmission(n); err != nil {
				return err
			}
			continue
		}
		if c.drawPrepared {
			continue
		}
		if err := c.exchangeRootSun(n.host); err != nil {
			return l.failCurrentPlotEffects(c, fmt.Errorf("Plot %d shared Sun bank: %w", id.serial, err))
		}
		presentation.BindCurrentParticleProcess(c.parent, l.particleProcess)
		presentation.BindCurrentParticleProcess(c.ground, l.particleProcess)
		if err := l.prepareCurrentPlotDraw(n, l.currentPlotDrawCandidate(n)); err != nil {
			return err
		}
	}
	return nil
}

func (l *Land) prepareCurrentPlotDraw(n *plotNodes, candidate bool) error {
	c := n.current
	bound, err := c.parent.Bound(c.parent.Root())
	if err != nil {
		return l.failCurrentPlotEffects(c, err)
	}
	drawable := candidate && n.revealed && l.worldSphereInFrustum(bound.Center, bound.Radius, n.plotSize)
	groundVisible := l.worldMask.Shows(presentation.RenderPlotBuilder) && n.groundFlags&0x20 != 0 && n.groundFlags&0x40 == 0
	return l.publishCurrentPlotAdmission(n, drawable, groundVisible, true)
}

type plotRootVisibility struct {
	root  nodeRef
	shown bool
}

func (v *plotRootVisibility) publish(s *scene, root nodeRef, shown bool) {
	if s.err != nil || silvestris.X2() && root != nil && v.root == root && v.shown == shown {
		return
	}
	v.root = nil
	s.set(root, "set_visible", shown)
	if s.err == nil {
		*v = plotRootVisibility{root: root, shown: shown}
	}
}

func (m *plotModelFigure) beginSourceImages(w *Window, frame uint64) error {
	m.sourceImageFrame, m.sourceImagesUsed = frame, 0

	if err := m.hideUnusedSourceImages(w); err != nil {
		return err
	}
	if m.alternate != nil {
		return m.alternate.beginSourceImages(w, frame)
	}
	return nil
}

func (m *plotModelFigure) hideUnusedSourceImages(w *Window) error {
	s := scene{w: w}
	if m.root != nil && m.sourceImagesUsed == 0 {
		m.visibility.publish(&s, m.root, false)
	}
	for i := range m.images {
		if i+1 >= m.sourceImagesUsed && m.images[i].root != nil {
			m.images[i].visibility.publish(&s, m.images[i].root, false)
		}
	}
	if m.alternate != nil {
		return errors.Join(s.err, m.alternate.hideUnusedSourceImages(w))
	}
	return s.err
}

func (l *Land) publishSourcePlotModel(n *plotNodes, m *plotModelFigure, view *presentation.WorldFrame, shift vec3) error {
	if m.materialFailure != nil {
		return m.materialFailure
	}
	if m.sharedCurrent != nil {
		if m.sharedCurrent != n.current || m.sharedCurrent.released {
			return errors.New("Plot image lost its shared layout owner")
		}
	} else {
		index := m.sourceImagesUsed
		m.sourceImagesUsed++
		root, parts, attempted := m.root, m.parts, m.materialAttempted
		visibility := &m.visibility
		report := &m.details
		if index == 0 {
			m.mapShift = shift
		} else {
			for len(m.images) < index {
				m.images = append(m.images, plotModelNativeOccurrence{})
			}
			image := &m.images[index-1]
			visibility = &image.visibility
			image.mapShift = shift
			if image.root == nil {
				parent := n.buildings
				if m.ref.Piece != nil && m.ref.Piece.Attachment == nap.PlotShadow {
					parent = n.shadow
				}
				s := scene{w: l.window}
				image.root = s.add(parent, "Node3D")
				visibility.publish(&s, image.root, false)
				image.parts = make([]spatialPart, len(m.parts))
				image.materialAttempted = make([]bool, len(m.parts))
				scale := m.scale()
				s.set(image.root, "set_scale", vec3{scale, scale, scale})
				s.set(image.root, "set_rotation", vec3{0, m.ref.FacingDegrees * (math.Pi / 180), 0})
				if s.err != nil {
					return s.err
				}
			}
			root, parts, attempted = image.root, image.parts, image.materialAttempted
			report = &image.report
		}
		if root == nil {
			return errors.New("Plot image has no actual native model root")
		}
		s := scene{w: l.window}

		s.set(root, "set_position", vec3{m.ref.LocalOffset[0] + shift.X*n.plotSize, m.ref.LocalHeight + shift.Y*n.plotSize, -m.ref.LocalOffset[1] + shift.Z*n.plotSize})
		s.set(root, "force_update_transform")
		if s.err != nil {
			return s.err
		}
		if err := l.publishCurrentPlotModelUnder(n, m, root, parts, attempted, view, shift, report); err != nil {
			return err
		}
		visibility.publish(&s, root, true)
		if s.err != nil {
			return s.err
		}
	}
	if m.alternate != nil {
		return l.publishSourcePlotModel(n, m.alternate, view, shift)
	}
	return nil
}

func (l *Land) publishSourcePlotNative(n *plotNodes) (err error) {
	if err := l.hideUnusedPlotBatchImages(n, 0, 0); err != nil {
		return err
	}
	for _, model := range n.models {
		if err := model.beginSourceImages(l.window, l.plotFrameOrdinal); err != nil {
			return err
		}
	}
	parentImages, groundImages := 0, 0
	defer func() {
		for _, model := range n.models {
			err = errors.Join(err, model.hideUnusedSourceImages(l.window))
		}
		err = errors.Join(err, l.hideUnusedPlotBatchImages(n, parentImages, groundImages))
	}()
	if n.sourceDrawOrdinal != l.plotFrameOrdinal {
		return nil
	}
	for i := range n.sourceDraws {
		draw := &n.sourceDraws[i]
		if !draw.visible {
			continue
		}
		shift := cameraImageShift(l.plotFrameCamera, draw.view, float64(n.plotSize))
		index := groundImages
		if draw.part == terrain.PlotParentEntityBody {
			index = parentImages
			parentImages++
			for _, model := range n.models {
				if err = l.publishSourcePlotModel(n, model, &draw.view, shift); err != nil {
					return err
				}
			}
		} else {
			groundImages++
		}
		if err = l.publishPlotBatchImage(n, draw.part, index, shift); err != nil {
			return err
		}
	}
	return nil
}

func (l *Land) publishSourcePlotAdmission(n *plotNodes) error {
	if c := n.current; c != nil {
		if c.released {
			return errors.New("Plot source admission lost its live execution")
		}
		if err := c.exchangeRootSun(n.host); err != nil {
			return l.failCurrentPlotEffects(c, err)
		}
		presentation.BindCurrentParticleProcess(c.parent, l.particleProcess)
		presentation.BindCurrentParticleProcess(c.ground, l.particleProcess)
	}
	drawable := n.sourceDrawVisible(l.plotFrameOrdinal, terrain.PlotParentEntityBody)
	ground := n.sourceDrawVisible(l.plotFrameOrdinal, terrain.PlotGroundEntityBody)
	return l.publishCurrentPlotAdmission(n, drawable, ground, false)
}

func (l *Land) publishCurrentPlotAdmission(n *plotNodes, drawable, groundVisible, prepare bool) error {
	c := n.current
	n.visible = drawable
	s := scene{w: l.window}
	n.parentVisibility.publish(&s, n.parent, drawable)
	n.groundVisibility.publish(&s, n.ground, groundVisible)
	if s.err != nil {
		if c != nil {
			return l.failCurrentPlotEffects(c, s.err)
		}
		return s.err
	}
	if c == nil {
		if drawable || len(n.models) != 0 {
			return errors.New("Plot source admission lost its execution")
		}
		return nil
	}
	source := !prepare && l.plotPublications != nil && l.plotPublications.poseDomain == PlotPoseSource && l.plotFrameOrdinal != 0
	if source {
		if err := l.publishSourcePlotNative(n); err != nil {
			return l.failCurrentPlotEffects(c, err)
		}
	} else if drawable {
		if prepare {
			if err := c.parent.PrepareDraw(c.parent.Root()); err != nil {
				return l.failCurrentPlotEffects(c, err)
			}
		}
		for _, model := range n.models {
			if err := l.publishCurrentPlotModel(n, model); err != nil {
				return l.failCurrentPlotEffects(c, err)
			}
		}
	}
	c.drawVisible, c.drawPrepared = drawable, true
	if source {
		c.drawFrameOrdinal = l.plotFrameOrdinal
	} else {
		c.drawFrameOrdinal = 0
	}
	return nil
}

func (l *Land) ApplyCurrentPlotDraw() (err error) {
	if l == nil {
		return errors.New("Plot draw requires a live Land")
	}
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	if l.root == nil {
		return errors.New("Plot draw requires a live Land")
	}
	if err := l.window.check(); err != nil {
		return err
	}
	if !l.window.drawRunning {
		return errors.New("Plot draw requires the reached renderer pre-draw consumer")
	}
	defer func() { err = l.failPlotContinuation(err) }()
	if err := l.window.beginWorldOutput(); err != nil {
		return err
	}
	defer l.window.endWorldOutput()
	if err = l.flushPlotProjection(); err != nil {
		return err
	}
	report := l.report.PlotBuilders
	if report != nil {
		report.Particles = report.Particles[:0]
		report.Effects = report.Effects[:0]
		report.Models = report.Models[:0]
	}
	if l.units == nil {
		return nil
	}

	for _, id := range l.units.plotOrder {
		n := l.units.plotOwners[id]
		if n == nil {
			continue
		}
		var drawErr error
		if c := n.current; c != nil {
			if c.released || !c.drawPrepared ||
				l.plotPublications != nil && l.plotPublications.poseDomain == PlotPoseSource && l.plotFrameOrdinal != 0 && c.drawFrameOrdinal != l.plotFrameOrdinal {
				return fmt.Errorf("Plot %d draw has no completed source admission for this frame", id.serial)
			}
			drawErr = l.isolatePlotRefusal(n, id.serial, l.publishCurrentPlotEffects(n, c.drawVisible))

			if report != nil {
				if c.drawVisible || len(c.effectReport.Partial) != 0 {
					row := c.effectReport
					row.Owner = id.serial
					report.Effects = append(report.Effects, row)
				}
				for _, row := range c.report {
					row.Owner = id.serial
					report.Particles = append(report.Particles, row)
				}
			}
		}
		if report != nil && n.revealed {
			for _, model := range n.models {
				report.Models = append(report.Models, model.selectedReport(n.frozen, n.visible))
			}
		}
		if drawErr != nil {
			return drawErr
		}
	}
	return nil
}
