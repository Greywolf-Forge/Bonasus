//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"
import (
	"errors"
	"fmt"
	"math"
	"slices"
	"unsafe"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/presentationdiag"
	"bonasusx5/internal/terrain"
)

type PlotSceneReport struct {
	Owners, Grounds, AttachmentNodes int
	Bodies                           []terrain.PlotBody
	Models                           []PlotModelReport
	Joined                           []PlotBatchReport      `json:",omitempty"`
	Particles                        []ParticleDrawReport   `json:",omitempty"`
	Effects                          []PlotEffectDrawReport `json:",omitempty"`
}
type PlotModelReport struct {
	Submission           *PlotModelSubmission       `json:",omitempty"`
	Piece                *nap.PlotPiece             `json:",omitempty"`
	Goal                 *lsystem.PlotGoalPlacement `json:",omitempty"`
	Owner                uint64
	Path                 string
	Source, KFM, KF      nap.AssetRef
	Frozen               bool
	UnavailableAnimation string `json:",omitempty"`
	Shapes, Triangles    int
	Textures             []SceneTexture
	Partial              []string                 `json:",omitempty"`
	Limitations          []presentationdiag.Event `json:",omitempty"`
}

type PlotModelSubmission struct {
	Admitted          bool
	Shapes, Triangles int
}
type plotModelKey struct {
	whole           bool
	base, body, kfm string
	seq             uint16
}

type plotModelNativeOccurrence struct {
	root              nodeRef
	visibility        plotRootVisibility
	parts             []spatialPart
	materialAttempted []bool
	mapShift          vec3
	report            PlotModelReport
}

type plotModelFigure struct {
	images           []plotModelNativeOccurrence
	visibility       plotRootVisibility
	mapShift         vec3
	sourceImageFrame uint64
	sourceImagesUsed int

	materialAttempted []bool
	materialFailure   error
	materialFog       *mapFogSource
	unitLight         string
	diagnostics       plotMaterialDiagnostics
	alternate         *plotModelFigure
	spatialFigure
	sharedCurrent *plotCurrentScene
	sharedView    nap.CurrentView
	ref           terrain.PlotAsset
	source        *nap.PlotModel
	rig           *nap.Rig
	departure     *terrain.PlotDeparture
	root          nodeRef
	light         nap.StaticLightRig
	camera        vec3
	cameraBearing float32
	details       PlotModelReport
}
type placedModelOwner struct {
	serial uint64
	bridge bool
}
type plotNodes struct {
	parentVisibility                  plotRootVisibility
	groundVisibility                  plotRootVisibility
	generation                        uint64
	current                           *plotCurrentScene
	host                              *terrain.PlotHostState
	activeVisible                     bool
	revealed                          bool
	parentFlags, groundFlags          uint32
	descriptor                        lsystem.SceneBound
	elapsed                           float32
	joined                            plotBatchMeshes
	departure                         *terrain.PlotDeparture
	parentClass                       int
	visible                           bool
	parent, ground, buildings, shadow nodeRef
	models                            []*plotModelFigure
	assets                            []terrain.PlotAsset
	frozen                            bool
	sourceDrawOrdinal                 uint64
	sourceDraws                       []plotDrawOccurrence
	rate, elevation, plotSize         float32
	point                             [3]float32
}

func (m *plotModelFigure) scale() float32 {
	return float32(math.Abs(float64(m.ref.ArtScale * m.ref.GlobalScale)))
}

func (n *plotNodes) close(w *Window) {
	if n.current != nil {
		n.current.release(w)
	}
	releasePlotModels(n.models, nil)
	n.models = nil
	n.joined.figure.release(nil, false)
	C.x5_scene_destroy(w.native, unsafe.Pointer(n.parent))
	if n.ground != nil {
		C.x5_scene_destroy(w.native, unsafe.Pointer(n.ground))
	}
}
func releasePlotModels(models []*plotModelFigure, w *Window) {
	for _, m := range models {
		if m.alternate != nil {
			releasePlotModels([]*plotModelFigure{m.alternate}, w)
		}
		for i := range m.images {
			image := &m.images[i]
			receiver := spatialFigure{parts: image.parts}
			receiver.release(nil, false)
			if w != nil && image.root != nil {
				C.x5_scene_destroy(w.native, unsafe.Pointer(image.root))
			}
		}
		m.images = nil
		m.release(nil, false)
		if w != nil && m.root != nil {
			C.x5_scene_destroy(w.native, unsafe.Pointer(m.root))
		}
	}
}
func (u *unitScene) preparePlotModels() {
	if u.plotOwners == nil {
		u.plotOwners = make(map[placedModelOwner]*plotNodes)
		u.plotModels = make(map[plotModelKey]*nap.PlotModel)
		u.plotLights = make(map[string]nap.StaticLightRig)
	}
}

func (l *Land) drawPlotBodies(world *terrain.Surface, bodies []terrain.PlotBody, fogChanged bool) error {
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	u := l.units
	if len(bodies) == 0 && len(u.plotOwners) == 0 {
		return nil
	}
	live := make(map[uint64]bool, len(bodies))
	for _, body := range bodies {
		applied, err := l.applyPlotBody(world, body, fogChanged)
		if err != nil {
			return err
		}
		if applied {
			live[body.Serial] = true
		}
	}
	for id, n := range u.plotOwners {
		if !id.bridge && !live[id.serial] {
			n.close(l.window)
			delete(u.plotOwners, id)
		}
	}
	return l.projectPlotBodies(bodies)
}

func (l *Land) applyPlotBody(world *terrain.Surface, b terrain.PlotBody, fogChanged bool) (bool, error) {
	if err := l.plotContinuationError(); err != nil {
		return false, err
	}
	u := l.units
	u.preparePlotModels()
	s := scene{w: l.window}
	size := world.Fog().Size()
	id := placedModelOwner{serial: b.Serial}
	n := u.plotOwners[id]
	var retired uint64
	var withdrawn bool
	if l.plotPublications != nil {
		retired, withdrawn = l.plotPublications.retiredThrough[b.Serial]
		admitted, seen := l.plotPublications.admittedThrough[b.Serial]
		if seen && b.Generation < admitted && (!withdrawn || b.Generation > retired) &&
			(n == nil || n.generation < admitted) {

			return false, fmt.Errorf("Plot %d publication %d precedes admitted generation %d", b.Serial, b.Generation, admitted)
		}
	}
	stale := withdrawn && b.Generation <= retired || n != nil && b.Generation < n.generation
	if stale {

		if n != nil && (!withdrawn || n.generation > retired) {
			return true, nil
		}
		if n != nil {
			n.close(l.window)
			delete(u.plotOwners, id)
		}
		return false, nil
	}
	if n == nil {
		n = &plotNodes{}
		u.plotOwners[id] = n
		n.parent = s.add(u.port, "Node3D")
		tail := fmt.Sprintf("%d_%d", b.At.X, b.At.Y)
		n.shadow = s.add(n.parent, "Node3D")
		s.set(n.shadow, "set_name", "PlotShadow_"+tail)
		n.buildings = s.add(n.parent, "Node3D")
		s.set(n.buildings, "set_name", "PlotBuildings_"+tail)
		n.ground = s.add(u.port, "Node3D")
		s.set(n.ground, "set_name", "PlotGround_"+tail)
	}
	if n.current != nil {
		n.current.drawPrepared = false
	}
	n.generation = b.Generation
	if l.plotPublications != nil {
		l.plotPublications.admittedThrough[b.Serial] = max(l.plotPublications.admittedThrough[b.Serial], b.Generation)
	}
	if b.PlotSize <= 0 {
		return false, fmt.Errorf("invalid PlotBuilder scale %g", b.PlotSize)
	}
	k := 1 / b.PlotSize
	at := vec3{float32(size.X)*.5 + b.Point[0]*k, b.Point[2] * k, float32(size.Y)*.5 - b.Point[1]*k}
	for _, root := range []nodeRef{n.parent, n.ground} {
		s.set(root, "set_position", at)
		s.set(root, "set_scale", vec3{k, k, k})
	}
	n.parentClass = b.ParentClass
	n.host, n.descriptor = b.Host, b.ParentDescriptor
	n.parentFlags, n.groundFlags = b.ParentFlags, b.GroundFlags
	fog, valid := world.Fog().AtPlot(b.At.X, b.At.Y)
	n.activeVisible = valid && fog == 2
	n.revealed = valid && fog != 0
	n.rate, n.elevation, n.plotSize, n.point = b.Rate, at.Y, b.PlotSize, b.Point
	if s.err != nil {
		return false, s.err
	}
	var models []terrain.PlotAsset
	var joined []*terrain.PlotBatch
	if b.Published != nil {
		joined = b.Published.Joined
		models = b.Published.ModelsInAttachmentOrder()
	}
	var currentSource *terrain.PlotCurrent
	if b.Published != nil {
		currentSource = b.Published.Current
	}
	currentChanged := n.current == nil && currentSource != nil || n.current != nil && n.current.source != currentSource
	replaced := !slices.Equal(n.assets, models) || currentChanged || n.current == nil && n.departure != nil && b.Departure == nil
	if err := l.syncPlotLayout(world, n, id, &b, models, joined, replaced, fogChanged); err != nil {
		return false, fmt.Errorf("Plot (%d,%d) serial=%d generation=%d classes=%d/%d layout: %w",
			b.At.X, b.At.Y, b.Serial, b.Generation, b.ParentClass, b.GroundClass, err)
	}
	freezeChanged := n.frozen != b.Frozen
	if n.current != nil && (l.plotPublications == nil || l.plotPublications.poseDomain != PlotPoseSource) {
		if err := n.current.selectFrozen(models, b.Frozen); err != nil {
			return false, err
		}
	} else if n.current == nil && !replaced && freezeChanged {
		for i, old := range n.models {
			if old.source.Freeze == nil {
				continue
			}
			next, err := l.plotModel(n, id, b.Frozen, b.UnitLight, n.assets[i])
			if err != nil {
				return false, err
			}
			s.set(n.buildings, "move_child", next.root, s.integer(old.root, "get_index"))
			if s.err != nil {
				next.release(nil, false)
				C.x5_scene_destroy(l.window.native, unsafe.Pointer(next.root))
				return false, s.err
			}
			releasePlotModels([]*plotModelFigure{old}, l.window)
			n.models[i] = next
		}
	}
	n.frozen = b.Frozen
	n.departure = b.Departure
	for _, m := range n.models {
		if transition := b.Departure; transition != nil && m.departure != transition && n.current == nil {
			if action := transition.Actions[m.ref.KFM]; action != nil && !m.details.Frozen {
				clip, err := m.rig.BindAt(action.Master, action.File, action.Sequence)
				if err != nil {
					return false, err
				}
				m.clip, err = clip.OnPose(m.mesh)
				if err != nil {
					return false, err
				}
				m.details.KF = action.File.AssetRef
				m.details.UnavailableAnimation = ""
			}
			m.departure = transition
		}
		if !replaced {
			if e := l.plotFog(m, world); e != nil {
				return false, e
			}
		}
	}
	return true, nil
}

func (l *Land) projectPlotBodies(bodies []terrain.PlotBody) error {
	l.plotProjection, l.report.PlotBuilders = nil, &PlotSceneReport{}
	return l.fillPlotProjection(bodies)
}

func (l *Land) deferPlotProjection(world *terrain.Surface, id placedModelOwner) {
	if l.plotProjection == nil || l.report.PlotBuilders == nil {
		l.report.PlotBuilders = &PlotSceneReport{}
	}
	l.plotProjection = world
	if n := l.units.plotOwners[id]; n != nil && n.revealed && len(n.joined.reports) > 0 {
		k := 1 / n.plotSize
		l.units.minY = min(l.units.minY, n.elevation+n.joined.lowZ*k)
		l.units.maxY = max(l.units.maxY, n.elevation+n.joined.highZ*k)
	}
}

func (l *Land) flushPlotProjection() error {
	if l.plotProjection == nil || l.units == nil {
		return nil
	}
	world := l.plotProjection
	l.plotProjection = nil
	return l.fillPlotProjection(world.PlotOwners())
}

func (r *PlotSceneReport) reserve(owners map[placedModelOwner]*plotNodes, bodies []terrain.PlotBody) {
	if r == nil {
		return
	}
	var visible, models, joined int
	for i := range bodies {
		b := &bodies[i]
		n := owners[placedModelOwner{serial: b.Serial}]
		if n != nil && n.revealed && n.generation == b.Generation {
			visible++
			models += len(n.models)
			joined += len(n.joined.reports)
		}
	}
	r.Bodies = slices.Grow(r.Bodies, visible)
	r.Models = slices.Grow(r.Models, models)
	r.Joined = slices.Grow(r.Joined, joined)
}

func (l *Land) fillPlotProjection(bodies []terrain.PlotBody) error {
	u := l.units
	s := scene{w: l.window}
	report := l.report.PlotBuilders
	report.reserve(u.plotOwners, bodies)
	u.plotOrder = u.plotOrder[:0]
	for _, b := range bodies {
		id := placedModelOwner{serial: b.Serial}
		n := u.plotOwners[id]
		if n == nil {
			continue
		}
		u.plotOrder = append(u.plotOrder, id)
		if report == nil || !n.revealed {
			continue
		}
		report.Owners++
		report.Grounds++
		report.AttachmentNodes += s.integer(n.parent, "get_child_count")
		if n.generation != b.Generation {

			continue
		}
		b = b.Clone()
		b.ParentFlags, b.GroundFlags, b.Frozen = n.parentFlags, n.groundFlags, n.frozen
		b.Departure = n.departure
		if n.host != nil {
			host := *n.host
			b.Host = &host
		}
		report.Bodies = append(report.Bodies, b)
		if len(n.joined.reports) > 0 {
			k := 1 / n.plotSize
			u.minY = min(u.minY, n.elevation+n.joined.lowZ*k)
			u.maxY = max(u.maxY, n.elevation+n.joined.highZ*k)
			report.Joined = append(report.Joined, n.joined.reports...)
		}
		for _, model := range n.models {
			report.Models = append(report.Models, model.selectedReport(n.frozen, n.visible))
		}
	}
	return s.err
}

func (l *Land) syncPlotLayout(world *terrain.Surface, n *plotNodes, id placedModelOwner, body *terrain.PlotBody, assets []terrain.PlotAsset, batches []*terrain.PlotBatch, replaced, fogChanged bool) (err error) {
	key := plotActorPublicationKey{id.serial, body.Generation}
	if n.current != nil && body.Published != nil && n.current.source == body.Published.Current && n.current.publicationKey != key {
		return errors.New("Plot layout changed the generation of its existing execution")
	}
	if n.current != nil {
		n.current.drawPrepared = false
	}
	if !replaced {
		return l.drawPlotBatches(world, n, body, batches, fogChanged)
	}
	fresh := make([]*plotModelFigure, 0, len(assets))
	staged := *n
	staged.current = nil
	defer func() {
		if err != nil {
			releasePlotModels(fresh, l.window)
			if staged.current != nil && staged.current != n.current {
				staged.current.release(l.window)
			}
		}
	}()
	if body.Published != nil && body.Published.Current != nil {
		if n.current != nil && !n.current.released && n.current.source == body.Published.Current {

			staged.current = n.current
		} else {
			staged.current, err = l.clonePlotCurrent(body.Published.Current)
			if err != nil {
				return err
			}
			staged.current.publicationKey = key
			if err = l.restorePlotActorHistory(id.serial, body.Generation, staged.current); err != nil {
				return err
			}
			if l.plotPublications != nil && l.plotPublications.poseDomain == PlotPoseSource {

				err = body.Published.Current.SelectFrozen(staged.current.parent, staged.current.parentExecution, body.Frozen)
			} else {
				err = staged.current.selectFrozen(assets, body.Frozen)
			}
			if err != nil {
				return err
			}
		}
	}
	for _, asset := range assets {
		frozen := body.Frozen
		if staged.current != nil {
			frozen = false
		}
		model, err := l.plotModel(&staged, id, frozen, body.UnitLight, asset)
		if err != nil {
			return err
		}
		fresh = append(fresh, model)
		if asset.Current != nil && asset.Current.HasFreeze {
			model.alternate, err = l.plotModel(&staged, id, true, body.UnitLight, asset)
			if err != nil {
				return err
			}
		}
		if err := l.plotFog(model, world); err != nil {
			return err
		}
	}
	if err := l.drawPlotBatches(world, n, body, batches, fogChanged); err != nil {
		return err
	}
	releasePlotModels(n.models, l.window)
	if n.current != nil && n.current != staged.current {
		n.current.release(l.window)
	}
	n.current = staged.current
	n.models = fresh
	n.assets = slices.Clone(assets)
	return nil
}

func (l *Land) plotFog(m *plotModelFigure, world *terrain.Surface) error {
	return l.bindPlotFog(m, mapFogSourceOf(world))
}

func (l *Land) bindPlotFog(m *plotModelFigure, fog mapFogSource) error {
	m.materialFog = l.retainMapFog(fog)
	if m.alternate != nil {
		if err := l.bindPlotFog(m.alternate, fog); err != nil {
			return err
		}
	}
	bind := func(parts []spatialPart, shift vec3) error {
		for i := range parts {
			if parts[i].mesh == nil {
				continue
			}

			if err := l.bindModelMapFog(&parts[i], fog, [3]float32{shift.X, shift.Y, shift.Z}); err != nil {
				return err
			}
		}
		return nil
	}
	if err := bind(m.parts, m.mapShift); err != nil {
		return err
	}
	for i := range m.images {
		image := &m.images[i]
		if err := bind(image.parts, image.mapShift); err != nil {
			return err
		}
	}
	return nil
}

func (l *Land) plotModel(n *plotNodes, owner placedModelOwner, frozen bool, unitLight string, a terrain.PlotAsset) (result *plotModelFigure, err error) {
	u := l.units
	m := &plotModelFigure{ref: a, unitLight: unitLight, details: PlotModelReport{Owner: owner.serial, Goal: a.Goal, Piece: a.Piece}}
	m.diagnostics = l.plotMaterialDiagnostics(n, owner)
	caps, err := l.window.PlotShaderPrograms()
	if err != nil {
		return nil, err
	}
	if a.Sequence < 0 || a.Sequence > math.MaxUint16 {
		return nil, fmt.Errorf("KFM sequence %d outside original action ID domain", a.Sequence)
	}
	key := plotModelKey{whole: owner.bridge, base: a.NIF, body: a.ModelPath(caps, caps), kfm: a.KFM, seq: uint16(a.Sequence)}
	src := a.PlacedModel
	if src != nil {
		key.body = src.BodyPath
	}
	if src == nil {
		src = u.plotModels[key]
	}
	if src == nil {
		if key.whole {
			src, err = nap.LoadWholeModel(l.window.textures.catalog, key.body)
		} else {
			src, err = nap.LoadPlotModel(l.window.textures.catalog, key.base, key.body, key.kfm, key.seq)
		}
		if err != nil {
			return nil, err
		}
		u.plotModels[key] = src
	}
	rig, ref, path, clip := src.Current(frozen)
	m.rig, m.source = rig, src
	m.details.Path, m.details.Source, m.details.KFM = path, ref, src.KFM
	m.details.Frozen = frozen && src.Freeze != nil
	m.details.UnavailableAnimation = src.UnavailableAnimation
	if a.Piece != nil && a.Piece.Static {
		clip = nil
		m.details.KFM = nap.AssetRef{}
		m.details.UnavailableAnimation = ""
	}
	if a.Current != nil {
		if n.current == nil {
			return nil, errors.New("Plot view has no cloned CURRENT BODY")
		}
		view := a.Current.Source
		if frozen && a.Current.HasFreeze {
			view = a.Current.Freeze
		}
		origin, exists := n.current.parent.ImportAt(view.Import)
		if !exists || origin == nil {
			return nil, errors.New("Plot model CURRENT view has no owning import")
		}

		if origin.Runtime() == nil && !slices.Contains(n.current.ordinaryViews, view) {
			n.current.ordinaryViews = append(n.current.ordinaryViews, view)
		}
		m.ref, m.sharedCurrent, m.sharedView = a, n.current, view
		if clip != nil {
			m.details.KF = src.KF
		}
		return m, nil
	}
	if a.Metadata != nil {
		m.mesh, err = a.Metadata.Instance()
		if err != nil {
			return nil, err
		}
		if clip != nil {
			m.clip, err = clip.OnPose(m.mesh)
			if err != nil {
				return nil, err
			}
			m.details.KF = src.KF
		}

		a.ArtScale, a.GlobalScale = 1, 1
		a.FacingDegrees, a.LocalHeight, a.LocalOffset = 0, 0, [2]float32{}
		m.ref = a
	} else if clip != nil {
		m.clip = clip.Instance()
		m.mesh = m.clip.Mesh
		m.details.KF = src.KF
	} else {
		m.mesh = rig.Instance()
		if owner.bridge {
			if err = m.mesh.PlaceAtOrigin(1); err != nil {
				return nil, err
			}
		}
	}
	if a.Metadata == nil && a.Current == nil {
		if err := a.RegisteredCuts().BindPose(m.mesh, m.details.Frozen); err != nil {
			return nil, err
		}
	}
	if src.Body == rig && a.Current == nil {
		m.mesh.PlotNodeTranslations = a.AlignedLocals()
	}
	if x := a.Replacement; x != nil && a.Current == nil {

		m.mesh.Shapes = []nap.RestShape{x.AttachmentShape()}
		a.ArtScale, a.GlobalScale = 1, 1
		a.FacingDegrees, a.LocalHeight = 0, 0
		a.LocalOffset = [2]float32{}
		m.ref = a
	}
	s := scene{w: l.window}
	parent := n.buildings
	if a.Piece != nil && a.Piece.Attachment == nap.PlotShadow {
		parent = n.shadow
	}
	m.root = s.add(parent, "Node3D")
	defer func() {
		if err != nil {
			m.release(nil, false)
			if m.root != nil {
				C.x5_scene_destroy(l.window.native, unsafe.Pointer(m.root))
			}
		}
	}()
	scale := m.scale()
	s.set(m.root, "set_scale", vec3{scale, scale, scale})
	s.set(m.root, "set_rotation", vec3{0, a.FacingDegrees * (math.Pi / 180), 0})
	s.set(m.root, "set_position", vec3{a.LocalOffset[0], a.LocalHeight, -a.LocalOffset[1]})
	if s.err != nil {
		return nil, s.err
	}

	if scale == 0 {
		return m, nil
	}
	if a.Piece != nil && a.Piece.Static && a.Replacement == nil {
		m.mesh.EnableRigidNormals(scale)
	}
	if _, err = m.initializeCamera(l, n); err != nil {
		return nil, err
	}
	if err = m.sample(); err != nil {
		return nil, fmt.Errorf("plot model %s: %w", path, err)
	}
	if m.clip != nil {
		for _, v := range m.clip.Emitters {
			m.details.Partial = append(m.details.Partial, fmt.Sprintf("particle system #%d emitter #%d: birth and drawing pending", v.System, v.Modifier))
		}
	}
	m.parts = make([]spatialPart, len(m.mesh.Shapes))
	if a.Current != nil {
		m.materialAttempted = make([]bool, len(m.parts))
		return m, nil
	}
	for i := range m.mesh.Shapes {
		if err = l.materializePlotPart(n, m, i); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func (l *Land) materializePlotPart(n *plotNodes, m *plotModelFigure, i int) error {
	return l.materializePlotPartUnder(n, m, i, m.root, &m.parts[i], &m.details)
}

func (l *Land) materializePlotPartUnder(n *plotNodes, m *plotModelFigure, i int, root nodeRef, part *spatialPart, report *PlotModelReport) (err error) {
	u, a, path, unitLight := l.units, m.ref, m.details.Path, m.unitLight
	s := scene{w: l.window}

	reported := len(report.Partial)
	defer func() {
		for _, reason := range report.Partial[min(reported, len(report.Partial)):] {
			l.window.reportOmittedShape(path, int(m.mesh.Shapes[i].Object), reason)
		}
	}()

	if a.Current == nil && !a.Piece.Includes(m.mesh.Shapes[i].Object) {
		return nil
	}
	shape := m.mesh.Shapes[i]
	if a.Replacement == nil && a.Current == nil {
		shape = a.Piece.Material(shape)
	}
	sh := &shape
	if len(sh.Data.TriangleIndices) == 0 || len(sh.Positions) == 0 {
		return nil
	}
	if sh.Shader == "TCiv4SkinningNoTColorFOW" {
		light, ok := u.plotLights[unitLight]
		if !ok {
			if unitLight == "" {
				return errors.New("missing active LIGHTING_UNITS")
			}
			light, err = nap.StaticLights(l.window.textures.catalog, unitLight)
			if err != nil {
				return err
			}
			u.plotLights[unitLight] = light
		}
		m.light = light
	}
	currentLighting := a.Current != nil && sh.Shader == "" && sh.Bones == 0 && (sh.Texturing != nil && sh.Texturing.ApplyMode == 0 || sh.Raster.Vertex != nil && sh.Raster.Vertex.Light == 1 && (sh.Raster.Vertex.Vertex == 0 || sh.Raster.Vertex.Vertex == 2))
	staticLight := !currentLighting && a.Piece != nil && a.Piece.Static && sh.Shader == ""
	if staticLight && (len(sh.Normals) != len(sh.Positions) || len(sh.Data.VertexColors) != 0 ||
		l.window.textures.light == nil || !l.window.textures.light.sun.Enabled) {
		report.Partial = append(report.Partial, sh.Name+": static normal, vertex color or sun binding unavailable")
		return nil
	}
	var code string
	var slot int
	var e error
	var oneOne *sourceDisplayOrdinaryOneOneEmission
	if a.Current != nil && plotSkinEnvironmentCandidate(sh) {
		currentLighting = true
		if len(sh.Normals) != len(sh.Positions) || len(sh.Data.Normals) != len(sh.Positions) {
			return errors.New("Plot Skin lost its deformed normals")
		}
		code, slot, e = currentRigidPrimaryShader(sh, part, u.fogWidth, u.fogHeight, false)
		if e == nil {
			setPlotSkinNormals(part, sh)
		}
	} else if currentLighting {
		if u.sourceDisplayProfile == sourceDisplayMIXTypedADD && sourceDisplayOrdinaryOneOneCandidate(sh) {
			var emission sourceDisplayOrdinaryOneOneEmission
			emission, slot, e = l.emitSourceDisplayOrdinaryOneOne(sh, part, u.fogWidth, u.fogHeight)
			if e == nil {
				code, oneOne = emission.code, &emission
			}
		} else {
			code, slot, e = currentRigidShader(sh, part, u.fogWidth, u.fogHeight)
		}
	} else {
		code, slot, e = m.material(sh, staticLight)
	}
	if e != nil {
		report.Partial = append(report.Partial, sh.Name+": "+e.Error())
		m.observeMaterialRefusal(sh, e)
		return nil
	}
	var tex cachedTexture
	if slot >= 0 {
		tex, e = l.window.loadModelTexture(path, sh.TextureFiles[slot])
		if e != nil {
			report.Partial = append(report.Partial, sh.Name+": "+e.Error())
			return nil
		}
	}
	if a.Current != nil {
		if e = l.prepareCurrentDecals(m, sh, part, tex); e != nil {
			var pending *nap.UnsupportedCurrent
			if !errors.As(e, &pending) {
				return e
			}
			report.Partial = append(report.Partial, sh.Name+": "+e.Error())
			return nil
		}
		if e = l.prepareCurrentEnvironment(n, m, sh, part, tex); e != nil {
			var pending *nap.UnsupportedCurrent
			if !errors.As(e, &pending) {
				return e
			}
			report.Partial = append(report.Partial, sh.Name+": "+e.Error())
			return nil
		}
	}
	part.bodyClass = n.parentClass
	part.points = make([][3]float32, len(sh.Positions))
	if sh.Shader != "" {
		part.auxUV = make([][2]float32, len(sh.Positions))
		part.auxLighting = true
	}
	m.posePart(n, l, sh, part)
	if data := sh.CurrentGeometryData(); data != nil && data.Resident() != nil {
		transform, err := m.mesh.CurrentDrawTransform(sh.Object)
		if err != nil {
			return err
		}
		part.resident = &residentSpatial{transform: transform}
	}
	if staticLight {
		sn, cs := math.Sincos(float64(a.FacingDegrees) * (math.Pi / 180))
		normals := make([][3]float32, len(sh.Normals))
		for j, v := range sh.Normals {
			normals[j] = [3]float32{float32(cs)*v.X - float32(sn)*v.Y, float32(sn)*v.X + float32(cs)*v.Y, v.Z}
		}
		part.colors = wallColor(normals, l.window.textures.light.sun, sh.Material)
	}
	if !currentLighting {
		code = mapSpatialShader(code, u.fogWidth, u.fogHeight, false, staticLight)
	}
	if oneOne != nil {
		e = l.window.createSourceDisplayOrdinaryOneOnePartUnder(root, sh, part, tex, slot, *oneOne)
	} else {
		e = l.createSpatialPartUnder(root, sh, part, tex, code, slot)
	}
	if e != nil {
		return fmt.Errorf("plot model %q object=%d name=%q BASE material: %w", path, sh.Object, sh.Name, e)
	}
	if a.Current != nil {
		if e = l.createCurrentDecals(sh, part, true); e != nil {
			return e
		}
		visible, e := l.publishCurrentDecals(sh, part)
		if e != nil {
			return e
		}
		if !visible {
			part.visible = false
			s.set(part.node, "set_visible", false)
		}
		if e = l.createCurrentEnvironment(sh, part); e != nil {
			return fmt.Errorf("plot model %q object=%d name=%q ENV material: %w", path, sh.Object, sh.Name, e)
		}
		visible, e = l.publishCurrentEnvironment(n, m, sh, part)
		if e != nil {
			return e
		}
		if !visible {
			part.visible = false
			s.set(part.node, "set_visible", false)
		}
	}
	if part.currentLight != nil {
		visible, e := l.publishCurrentRigidLight(n, m, sh, part)
		if e != nil {
			return e
		}
		if !visible {
			part.visible = false
			s.set(part.node, "set_visible", false)
		}
	}
	if e = m.setMapping(&s, sh, part); e != nil {
		return e
	}
	report.Shapes++
	report.Triangles += len(sh.Data.TriangleIndices) / 3
	if slot >= 0 {
		report.Textures = append(report.Textures, tex.info)
	}
	return s.err
}

func (m *plotModelFigure) posePart(n *plotNodes, l *Land, sh *nap.RestShape, p *spatialPart) {
	sn, cs := math.Sincos(float64(m.ref.FacingDegrees) * (math.Pi / 180))
	d := m.light.Direction
	scale := m.scale() / n.plotSize
	for i, v := range sh.Positions {
		p.points[i] = [3]float32{v.X, v.Z, -v.Y}
		height := n.elevation + m.ref.LocalHeight/n.plotSize + v.Z*scale
		l.units.minY = min(l.units.minY, height)
		l.units.maxY = max(l.units.maxY, height)
		if p.auxLighting {
			n := sh.Normals[i]
			x := float32(cs)*n.X - float32(sn)*n.Y
			y := float32(sn)*n.X + float32(cs)*n.Y
			p.auxUV[i][0] = max(0, min(1, -(x*d[0]+y*d[1]+n.Z*d[2])))
		}
	}
}

func (m *plotModelFigure) initializeCamera(l *Land, n *plotNodes) (bool, error) {
	if m.ref.Replacement != nil && m.ref.Current == nil || !m.mesh.RequiresCamera() {
		return false, nil
	}
	owner := l.plotPublications
	if owner != nil && owner.poseDomain == PlotPoseSource && l.plotFrameOrdinal != 0 {
		if owner.window != l.window || owner.incarnation == 0 || owner.incarnation != l.unitFrameIncarnation {
			return false, errors.New("Plot model initialization lost its retained source frame owner")
		}
		if _, attached := owner.lands[l]; !attached {
			return false, errors.New("Plot model initialization Land is detached")
		}
		view := l.plotFrameCamera
		view.Eye[0], view.Eye[1] = float64(float32(view.Eye[0])), float64(float32(view.Eye[1]))
		point := n.point
		point[0] += m.ref.LocalOffset[0]
		point[1] += m.ref.LocalOffset[1]
		point[2] += m.ref.LocalHeight
		return m.bindSourceCamera(n, point, &view)
	}

	return m.bindCamera(l, n, nil)
}

func (m *plotModelFigure) bindCamera(l *Land, n *plotNodes, view *presentation.WorldFrame) (bool, error) {
	if m.ref.Replacement != nil && m.ref.Current == nil || !m.mesh.RequiresCamera() {
		return false, nil
	}
	point := n.point
	point[0] += m.ref.LocalOffset[0]
	point[1] += m.ref.LocalOffset[1]
	point[2] += m.ref.LocalHeight
	if l.plotPublications != nil && l.plotPublications.poseDomain == PlotPoseSource && l.plotFrameOrdinal != 0 {
		if n.sourceDrawOrdinal != l.plotFrameOrdinal || view == nil {
			return false, errors.New("Plot model lost its retained source draw camera")
		}
		for i := range n.sourceDraws {
			draw := &n.sourceDraws[i]
			if draw.part == terrain.PlotParentEntityBody && &draw.view == view {
				return m.bindSourceCamera(n, point, view)
			}
		}
		return false, errors.New("Plot model did not borrow its reached draw occurrence")
	}
	eye := l.unitCameraEye()
	if eye == m.camera && m.cameraBearing == l.bearing && m.src.Point == point && m.src.PlotSize == n.plotSize {
		return false, nil
	}
	m.src = UnitFigure{Point: point, PlotSize: n.plotSize, Scale: m.scale(), Yaw: m.ref.FacingDegrees * (math.Pi / 180)}
	m.camera, m.cameraBearing = eye, l.bearing
	return true, l.bindFigureCamera(&m.spatialFigure)
}

func (m *plotModelFigure) bindSourceCamera(n *plotNodes, point [3]float32, view *presentation.WorldFrame) (bool, error) {
	m.src = UnitFigure{Point: point, PlotSize: n.plotSize, Scale: m.scale(), Yaw: m.ref.FacingDegrees * (math.Pi / 180)}
	if m.src.Scale <= 0 || m.src.PlotSize <= 0 {
		return false, errors.New("Plot camera requires a positive actor and plot scale")
	}
	var eye, forward, up, right [3]float32
	for i := range eye {
		eye[i], forward[i], up[i], right[i] = float32(view.Eye[i]), float32(view.Forward[i]), float32(view.Up[i]), float32(view.Right[i])
	}
	placement := nap.ActorTransform{Point: m.src.Point, Scale: m.src.Scale, Yaw: m.src.Yaw}
	m.cameraEye, m.cameraBasis = placement.Camera(eye, forward, up, right)
	m.mesh.Viewpoint, m.mesh.CameraBasis = &m.cameraEye, &m.cameraBasis
	return true, nil
}
func (m *plotModelFigure) sample() error {
	if m.ref.Replacement != nil && m.ref.Current == nil {
		return nil
	}
	if m.clip != nil {
		return m.clip.At(m.elapsed)
	}
	return m.mesh.Apply(nil)
}

func (l *Land) SetPlotTime(seconds float64) {
	if l.units != nil {
		l.units.plotTime = seconds
	}
}
func (l *Land) animatePlots(delta float64) error {
	if err := l.animateCurrentPlots(delta); err != nil {
		return err
	}
	s := scene{w: l.window}
	for _, n := range l.units.plotOwners {
		if n.current != nil {
			continue
		}
		for _, m := range n.models {
			if len(m.parts) == 0 {
				continue
			}
			moved, e := m.bindCamera(l, n, nil)
			if e != nil {
				return e
			}
			if m.clip == nil && !moved {
				continue
			}
			if d := m.departure; d != nil && d.Actions[m.ref.KFM] != nil {
				m.elapsed = max(0, l.units.plotTime-d.Start) * float64(n.rate)
			} else {
				m.elapsed += delta * float64(n.rate)
			}
			if e := m.sample(); e != nil {
				return fmt.Errorf("plot model %s: %w", m.details.Path, e)
			}
			for i := range m.parts {
				p := &m.parts[i]
				if p.mesh == nil {
					continue
				}
				sh := &m.mesh.Shapes[i]
				if p.visible == sh.Hidden {
					p.visible = !sh.Hidden
					s.set(p.node, "set_visible", p.visible)
				}
				if !p.visible {
					continue
				}
				if sh.Material != nil && sh.Material.Alpha != p.alpha {
					p.alpha = sh.Material.Alpha
					s.set(p.material, "set_shader_parameter", "opacity", float64(p.alpha))
				}
				if e := m.setMapping(&s, sh, p); e != nil {
					return e
				}
				m.posePart(n, l, sh, p)
				var failure C.x5_win_error
				if C.x5_unit_mesh_update(p.mesh, (*C.float)(unsafe.Pointer(unsafe.SliceData(p.points))), C.size_t(len(p.points)), &failure) == 0 {
					return errors.New(C.GoString(&failure.text[0]))
				}
				if p.auxLighting {
					uv := sh.Data.UVSets[sh.Texturing.Textures[0].UVSet]
					if C.x5_unit_mesh_uv(p.mesh, (*C.float)(unsafe.Pointer(unsafe.SliceData(uv))), (*C.float)(unsafe.Pointer(unsafe.SliceData(p.auxUV))), C.size_t(len(p.points)), &failure) == 0 {
						return errors.New(C.GoString(&failure.text[0]))
					}
				}
			}
			if s.err != nil {
				return s.err
			}
			l.report.PlotPoseSamples++
		}
	}
	return nil
}

func (l *Land) PlotRegions() []terrain.PlotRegionReply {
	if l.source == nil {
		return nil
	}
	var out []terrain.PlotRegionReply
	queries := l.source.PlotRegionRequests()
	if len(queries) == 0 {
		l.plotQueries = nil
		return nil
	}
	live := make(map[*terrain.PlotRegionRequest]bool, len(queries))
	for _, q := range queries {
		live[q] = true
		if l.plotQueries[q] {
			continue
		}
		out = append(out, l.queryPlotRegion(q))
	}
	l.plotQueries = live
	return out
}

func (l *Land) PlotRegion(expected *terrain.Surface, q *terrain.PlotRegionRequest) (terrain.PlotRegionReply, error) {
	if l == nil || l.root == nil {
		return terrain.PlotRegionReply{}, errors.New("Plot region has no live Land")
	}
	if err := l.window.check(); err != nil {
		return terrain.PlotRegionReply{}, err
	}
	if expected == nil || l.source != expected || q == nil || q.Local {
		return terrain.PlotRegionReply{}, errors.New("Plot region lost its exact BEGIN surface or request")
	}
	return l.queryPlotRegion(q), nil
}

func (l *Land) queryPlotRegion(q *terrain.PlotRegionRequest) terrain.PlotRegionReply {
	reply := terrain.PlotRegionReply{Request: q}
	if !q.City {
		reply.Circles = l.spatialCircles(q.Point, q.Radius, 4)
	}
	return reply
}
