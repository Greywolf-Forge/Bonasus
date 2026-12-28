// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"fmt"
	"io/fs"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type PlotCurrent struct {
	Parent, Ground                 *nap.PlotMetadata
	bonusSwitch, improvementSwitch nap.CurrentPlotAVView
}

type PlotEntityPart uint8

const (
	PlotParentEntityBody PlotEntityPart = iota
	PlotGroundEntityBody
)

type PlotEntityLifecycle struct {
	Register   func(*PlotCurrentBuilder, PlotEntityPart) error
	Unregister func(*PlotCurrentBuilder, PlotEntityPart) error
}
type PlotCurrentAsset struct {
	Source, Freeze nap.CurrentView
	Wrapper        int
	HasFreeze      bool
}

type PlotCurrentBuilder struct {
	physicalBody                                           *PlotBody
	body                                                   *PlotBody
	assets                                                 *nap.CurrentAssets
	tree, ground                                           *nap.CurrentTree
	bodyRoot, shadow, buildings, groundRoot                int
	bodySlot, shadowSlot, buildingsSlot, groundSlot        nap.CurrentAVSlot
	parentState, groundState                               *nap.PlotMetadata
	imports                                                map[plotCurrentPlacedKey]*nap.CurrentImport
	animations                                             []*presentation.CurrentAnimationWrapper
	bonusSwitch, improvementSwitch                         nap.CurrentAVReference
	animationServices                                      PlotAnimationServices
	fogSourceTexture                                       func() (nap.CurrentSourceTextureReference, error)
	pending                                                error
	entityLifecycle                                        PlotEntityLifecycle
	resetStep                                              uint8
	constructed, resetting, resetReady, retiring, finished bool
}

type plotCurrentPlacedKey struct {
	goal      *lsystem.PlotGoalPlacement
	model     *nap.PlotModel
	placement lsystem.DefinitionTransform
}

func (b *PlotBody) BeginPlotCurrent(clock *nap.InlineTimeCache, attach *nap.CurrentAttachServices, assets *nap.CurrentAssets) (*PlotCurrentBuilder, error) {
	return b.BeginPlotCurrentWithEntities(clock, attach, assets, PlotEntityLifecycle{})
}

func (b *PlotBody) BeginPlotCurrentWithEntities(clock *nap.InlineTimeCache, attach *nap.CurrentAttachServices, assets *nap.CurrentAssets, lifecycle PlotEntityLifecycle) (*PlotCurrentBuilder, error) {
	return b.beginPlotCurrent(b, clock, attach, assets, lifecycle)
}

func (b *PlotBody) BeginPlotCurrentWithMetadata(metadata *PlotBody, clock *nap.InlineTimeCache, attach *nap.CurrentAttachServices, assets *nap.CurrentAssets) (*PlotCurrentBuilder, error) {
	return b.beginPlotCurrent(metadata, clock, attach, assets, PlotEntityLifecycle{})
}

func (b *PlotBody) beginPlotCurrent(metadata *PlotBody, clock *nap.InlineTimeCache, attach *nap.CurrentAttachServices, assets *nap.CurrentAssets, lifecycle PlotEntityLifecycle) (s *PlotCurrentBuilder, err error) {
	s = &PlotCurrentBuilder{physicalBody: b, body: metadata, assets: assets, bodyRoot: -1, shadow: -1, buildings: -1, groundRoot: -1, entityLifecycle: lifecycle}
	if b == nil || metadata == nil {
		return s, errors.New("Plot constructor lacks its physical owner or metadata view")
	}
	if (lifecycle.Register == nil) != (lifecycle.Unregister == nil) {
		return s, errors.New("Plot entity lifetime lacks its paired registration or terminal")
	}
	local := new(nap.CurrentAVSlot)
	defer func() {
		var steps []func() error
		if PlotCleanupPending(err) {
			pending := err
			steps = append(steps, func() error { return finishPlotCleanupCause(pending) })
		}
		steps = append(steps, local.Clear)
		err = releasePlotCallers(err, false, steps...)
		s.KeepCleanup(err)
	}()
	if assets != nil {
		s.tree, err = assets.NewPlotTree()
		if err != nil {
			return s, err
		}
		s.ground, err = assets.NewPlotTree()
		if err != nil {
			return s, err
		}
	} else {

		process := nap.ProcessEffects()
		s.tree, s.ground = process.NewCurrentTree(clock), process.NewCurrentTree(clock)
	}
	s.bodyRoot = s.tree.NewNode("")
	ref, err := s.tree.AVReference(s.bodyRoot)
	if err != nil {
		return s, err
	}
	if err := local.Set(ref); err != nil {
		return s, err
	}
	if err := installPlotEntityBody(&s.bodySlot, ref); err != nil {
		return s, err
	}
	if err := s.initializeRoot(s.tree); err != nil {
		return s, err
	}

	s.shadow = s.tree.NewNode("")
	ref, err = s.tree.AVReference(s.shadow)
	if err != nil {
		return s, err
	}
	if err := s.shadowSlot.Set(ref); err != nil {
		return s, err
	}
	s.buildings = s.tree.NewNode("")
	ref, err = s.tree.AVReference(s.buildings)
	if err != nil {
		return s, err
	}
	if err := s.buildingsSlot.Set(ref); err != nil {
		return s, err
	}
	for _, child := range []int{s.shadow, s.buildings} {
		if err := s.tree.Attach(s.bodyRoot, child, false); err != nil {
			return s, err
		}
	}
	if err := s.tree.SetName(s.shadow, fmt.Sprintf("PlotShadow_%d_%d", b.At.X, b.At.Y)); err != nil {
		return s, err
	}
	if err := s.tree.SetName(s.buildings, fmt.Sprintf("PlotBuildings_%d_%d", b.At.X, b.At.Y)); err != nil {
		return s, err
	}
	if err := updatePlotRoot(s.tree); err != nil {
		return s, err
	}
	if s.entityLifecycle.Register != nil {
		if err := s.entityLifecycle.Register(s, PlotParentEntityBody); err != nil {
			return s, err
		}
	}

	s.groundRoot = s.ground.NewNode("")
	ref, err = s.ground.AVReference(s.groundRoot)
	if err != nil {
		return s, err
	}
	if err := installPlotEntityBody(&s.groundSlot, ref); err != nil {
		return s, err
	}
	if err := s.initializeRoot(s.ground); err != nil {
		return s, err
	}
	if err := updatePlotRoot(s.ground); err != nil {
		return s, err
	}
	if s.entityLifecycle.Register != nil {
		if err := s.entityLifecycle.Register(s, PlotGroundEntityBody); err != nil {
			return s, err
		}
	}
	if err := s.beginMetadata(metadata, attach); err != nil {
		return s, err
	}
	s.constructed = true
	return s, nil
}

func (s *PlotCurrentBuilder) Append(a *PlotAsset, fallback bool) (reason string, err error) {
	if s == nil || s.finished || s.retiring || s.resetting || s.pending != nil || a == nil {
		return "", errors.New("invalid or finished Plot CURRENT builder")
	}
	if fallback {
		return s.AppendFallback(a, "")
	}
	path := a.NIF
	defer func() {
		var pending *nap.UnsupportedCurrent
		if !PlotCleanupPending(err) && errors.As(err, &pending) {
			reason = fmt.Sprintf("%s: %s", path, pending.Operation)
			err = nil
		}
		s.KeepCleanup(err)
	}()
	var animation *plotAnimationCall
	defer func() {

		if animation != nil {
			err = releasePlotCallers(err, false, animation.releaseKFM)
		}
	}()
	tree, body := s.tree, s.bodyRoot
	shadow, buildings, parentState, imports := s.shadow, s.buildings, s.parentState, s.imports
	model := a.PlacedModel
	path = a.NIF
	if model == nil {
		return "Plot BODY requires its loaded source", nil
	}
	current := &PlotCurrentAsset{Wrapper: -1}
	{
		if a.Piece != nil && a.Piece.Attachment == nap.PlotGround {
			return "Plot direct Ground import requires its separate owner", nil
		}
		key := plotCurrentPlacedKey{a.Goal, model, a.Placement}
		origin := imports[key]
		if a.acquired != nil {
			if err := a.acquired.Adopt(tree); err != nil {
				return "", err
			}
			origin = a.acquired.Origin
		} else if a.Piece == nil || origin == nil {
			origin, err = tree.Import(model.Body, nil)
			if err != nil {
				return "", err
			}
			if err := origin.Prepare(); err != nil {
				return "", err
			}
			if a.Piece != nil {
				imports[key] = origin
			}
		}
		var root int
		if a.nodeContour != nil {
			if a.acquired == nil {
				return "", errors.New("forced node contour requires the physical acquired Plot")
			}
			root, err = a.acquired.PlaceContourPiece(a.Piece, a.Placement, a.nodeContour.name, a.nodeContour.site)
		} else if a.acquired != nil {
			root, err = a.acquired.PlacePiece(a.Piece, a.Placement)
		} else {
			root, err = origin.PlacePlotPiece(a.Piece, a.Placement)
		}
		if err != nil {
			return "", err
		}
		a.nodeContour = nil
		owner := buildings
		if a.Piece != nil && a.Piece.Attachment == nap.PlotShadow {
			owner = shadow
		}

		actorRoot := root
		root, why, err := parentState.AttachPlot(owner, root, a.ForceContour)
		if err != nil || why != "" {
			return why, err
		}
		if a.Piece == nil || !a.Piece.Static {
			if a.acquired != nil {

				animation, err = s.bindCurrentPlotAction(origin, actorRoot, model, a.KFM, uint16(a.Sequence))
				if err != nil {
					return "", err
				}
			} else if _, err := origin.BindClipAt(root, model.Clip); err != nil {
				return "", err
			}
		}
		current.Source, err = origin.View(root, body)
		if err != nil {
			return "", err
		}
	}
	a.Current = current
	return "", nil
}

type PlotFallbackSource struct {
	Read           func(*PlotAsset) (selected string, err error)
	Riverside      func() (bool, error)
	RiverPlacement *PlotRiversideSource

	ImprovementWorked bool
}

func (s *PlotCurrentBuilder) AppendFallback(a *PlotAsset, selected string) (reason string, err error) {
	return s.appendFallback(a, selected, nil)
}

func (s *PlotCurrentBuilder) AppendFallbackSource(a *PlotAsset, source PlotFallbackSource) (reason string, err error) {
	return s.appendFallback(a, "", &source)
}

func (s *PlotCurrentBuilder) appendFallback(a *PlotAsset, selected string, sourceRead *PlotFallbackSource) (reason string, err error) {
	if s == nil || s.finished || s.retiring || s.resetting || s.pending != nil || a == nil {
		return "", errors.New("invalid Plot fallback builder")
	}
	if sourceRead != nil {
		if sourceRead.Read == nil || (a.Improvement && sourceRead.Riverside == nil) {
			return "", errors.New("Plot fallback SOURCE lacks its required reached reads")
		}
		if s.assets == nil {
			return "", errors.New("Plot fallback SOURCE lacks its actual asset owner")
		}
	}
	fogFailed := false
	sourceFailed := false
	defer func() {
		var pending *nap.UnsupportedCurrent
		if !fogFailed && !sourceFailed && !PlotCleanupPending(err) && errors.As(err, &pending) {
			reason, err = fmt.Sprintf("%s: %s", a.NIF, pending.Operation), nil
		}
		s.KeepCleanup(err)
	}()
	if sourceRead == nil {
		if why := a.CurrentFallbackIssue(); why != "" {
			return why, nil
		}
	} else {
		improvement := a.Improvement
		selected, err = sourceRead.Read(a)
		if err != nil {
			sourceFailed = true
			return "", err
		}
		if a.Improvement != improvement {
			return "", errors.New("Plot fallback SOURCE changed Improvement identity")
		}
		if a.Riverside || a.FacingDegrees != 0 || a.LocalHeight != 0 || a.LocalOffset != [2]float32{} {
			return a.CurrentFallbackIssue(), nil
		}
	}
	tree := s.tree
	model := a.PlacedModel
	var source *nap.CurrentImport
	var acquired *nap.AcquiredPlotSource
	var frozen *nap.CurrentAsset
	var switchLocal *nap.CurrentAVSlot
	var animation *plotAnimationCall
	pendingRelease := false
	defer func() {

		var steps []func() error
		if frozen != nil {
			steps = append(steps, frozen.ReleaseRoot)
		}
		if animation != nil {
			steps = append(steps, animation.releaseKFM)
		}
		if switchLocal != nil {
			steps = append(steps, switchLocal.Clear)
		}
		if acquired != nil {
			steps = append(steps, acquired.ReleaseRoot)
		}
		err = releasePlotCallers(err, pendingRelease, steps...)
	}()
	if s.assets != nil {
		var e error
		acquired, e = s.assets.AcquirePlacedPlot(tree, selected, nil)
		if e != nil {
			if info, allowed := nap.CurrentAssetPreparationIsolation(e); allowed && info.Path == selected {
				return "", &plotFallbackPreparationRefusal{cause: e, builder: s, row: a}
			}
			return "", e
		}
		source = acquired.Origin
		if err := s.applyFogSourceTexture(source); err != nil {
			fogFailed = true
			return "", err
		}
		model, err = s.assets.DescribePlacedPlot(acquired, "", 0)
		if err != nil {
			return "", err
		}
		a.PlacedModel = model
	} else {
		if model == nil || model.Body == nil {
			return "Plot fallback requires its loaded source", nil
		}
		source, err = tree.Import(model.Body, nil)
		if err != nil {
			return "", err
		}
		if err := source.Prepare(); err != nil {
			return "", err
		}
	}
	wrapper := tree.NewSwitchNode()
	wrapperRef, err := tree.AVReference(wrapper)
	if err != nil {
		return "", err
	}
	if s.assets != nil {

		switchLocal = new(nap.CurrentAVSlot)
		if e := switchLocal.Set(wrapperRef); e != nil {
			return "", e
		}
	}
	current := &PlotCurrentAsset{Wrapper: wrapper}
	local, _ := tree.Local(wrapper)
	local.Scale = float32(math.Abs(float64(a.ArtScale * a.GlobalScale)))
	if err := tree.SetLocal(wrapper, local); err != nil {
		return "", err
	}
	if err := tree.Attach(wrapper, source.Root(), false); err != nil {
		return "", err
	}
	current.Source, err = source.View(-1, s.bodyRoot)
	if err != nil {
		return "", err
	}
	if a.Improvement {

		if err := tree.Attach(s.buildings, wrapper, false); err != nil {
			return "", err
		}
		if err := tree.RefreshLightScopes(s.buildings); err != nil {
			return "", err
		}
		if err := tree.RefreshLightScopes(s.bodyRoot); err != nil {
			return "", err
		}
		if sourceRead != nil {
			riverside, e := sourceRead.Riverside()
			if e != nil {
				sourceFailed = true
				return "", e
			}
			a.Riverside = riverside
			if a.Riverside {
				if sourceRead.RiverPlacement == nil {
					return a.CurrentFallbackIssue(), nil
				}
				sequence, err := s.placeRiverside(wrapper, sourceRead.RiverPlacement)
				if err != nil {
					sourceFailed = true
					return "", err
				}
				if sourceRead.ImprovementWorked {
					a.Sequence = sequence
				} else {
					a.Sequence = 2
				}
			}
		}
		s.improvementSwitch = wrapperRef
	}
	var freeze *nap.CurrentImport
	if s.assets != nil {
		if len(a.NIF) < 4 {
			return "", fmt.Errorf("invalid freeze source %q", a.NIF)
		}
		for _, sequence := range []int{a.Sequence, 0} {
			path := fmt.Sprintf("%s_freeze%04d.nif", a.NIF[:len(a.NIF)-4], sequence)
			asset, e := s.assets.Acquire(path, 0xe4)
			if PlotCleanupPending(e) {
				return "", e
			}
			if errors.Is(e, fs.ErrNotExist) {
				continue
			}
			if e != nil {
				return "", e
			}
			frozen = asset
			freeze, err = tree.AdoptCurrent(asset.Origin)
			if err != nil {
				return "", err
			}
			model.Freeze, model.FreezeRef, model.FreezePath = freeze.Rig(), asset.Reference, path
			value := uint16(sequence)
			model.FreezeSequence = &value
			break
		}
	} else if model.Freeze != nil {
		freeze, err = tree.Import(model.Freeze, nil)
		if err != nil {
			return "", err
		}
		if err := freeze.Prepare(); err != nil {
			return "", err
		}
	}
	if freeze != nil {
		sequence := uint16(a.Sequence)
		if model.FreezeSequence != nil {
			sequence = *model.FreezeSequence
		}
		if err := tree.SetName(freeze.Root(), fmt.Sprintf("EC%04d", sequence)); err != nil {
			return "", err
		}
		if err := tree.Attach(wrapper, freeze.Root(), false); err != nil {
			return "", err
		}
		current.Freeze, err = freeze.View(-1, s.bodyRoot)
		if err != nil {
			return "", err
		}
		current.HasFreeze = true
		if frozen != nil {
			if err := frozen.ReleaseRoot(); err != nil {
				pendingRelease = true
				return "", err
			}
			frozen = nil
		}
	}
	if !a.Improvement {

		s.bonusSwitch = wrapperRef
		if err := tree.Attach(s.buildings, wrapper, false); err != nil {
			return "", err
		}
	}
	if s.assets != nil {
		animation, err = s.bindCurrentPlotAction(source, wrapper, model, a.KFM, uint16(a.Sequence))
		if err != nil {
			return "", err
		}
	} else if _, err := source.BindClipAt(wrapper, model.Clip); err != nil {
		return "", err
	}
	if err := tree.SelectFrozen(wrapper, s.body.Frozen); err != nil {
		return "", err
	}
	a.Current = current
	return "", nil
}

func (s *PlotCurrentBuilder) Finish(v *PlotLayout, batches *PlotBatchRows) (reason string, err error) {
	if s == nil || s.finished || s.retiring || s.resetting || s.pending != nil || v == nil {
		return "", errors.New("invalid or finished Plot CURRENT builder")
	}
	s.finished = true
	tree, ground := s.tree, s.ground
	shadow, buildings, groundRoot := s.shadow, s.buildings, s.groundRoot
	parentState, groundState := s.parentState, s.groundState
	v.Current = nil
	defer func() {

		err = ReleasePlotAssetRoots(err, v.Placed, v.Fallback)
		if err == nil && reason == "" {
			v.Current = &PlotCurrent{Parent: parentState, Ground: groundState}
		}
	}()
	if s.assets != nil {
		if err := s.finishCurrentBatches(batches, v.Joined); err != nil {
			return "", err
		}
	} else {

		for _, batch := range v.Joined {
			owner, dst := tree, buildings
			switch batch.Attachment {
			case nap.PlotShadow:
				dst = shadow
			case nap.PlotGround:
				owner, dst = ground, groundRoot
			case nap.PlotBuildings:
			default:
				return "", errors.New("unknown generated Plot attachment")
			}
			root, err := owner.NewGeometry(batch.CurrentShape())
			if err != nil {
				return "", err
			}
			if err := owner.Attach(dst, root, false); err != nil {
				return "", err
			}
		}
	}

	for _, owner := range []*nap.CurrentTree{ground, tree} {
		ref, err := owner.AVReference(owner.Root())
		if err != nil {
			return "", err
		}
		if err := ref.UpdateSelected(0, false); err != nil {
			return "", err
		}
	}
	return "", nil
}

func (b *PlotBody) AssemblePlotCurrent(v *PlotLayout, clock *nap.InlineTimeCache, attach *nap.CurrentAttachServices) (reason string, err error) {
	finishOwnsRows := false
	defer func() {
		if !finishOwnsRows && v != nil && (reason != "" || err != nil) {
			err = ReleasePlotAssetRoots(err, v.Placed, v.Fallback)
		}
	}()
	builder, err := b.BeginPlotCurrent(clock, attach, nil)
	if err != nil {
		return "", err
	}
	for phase, rows := range v.modelSlots() {
		for index := range rows {
			if why, err := builder.Append(&rows[index], phase == 1); why != "" || err != nil {
				return why, err
			}
		}
	}
	finishOwnsRows = true
	return builder.Finish(v, nil)
}

func (b *PlotBatch) CurrentShape() nap.RestShape {
	shape := b.Material
	data := nap.NIFTriShapeDataRaw{TriangleCount: uint16(b.TriangleCount), TrianglePointCount: uint32(len(b.Indices)), HasTriangles: true, TriangleIndices: b.Indices}
	data.HasVertices, data.VertexCount = true, uint16(len(b.Vertices))
	data.HasNormals, data.DataFlags = true, 1
	data.Vertices = make([]nap.NIFVec3, len(b.Vertices))
	data.Normals = make([]nap.NIFVec3, len(b.Normals))
	for i, p := range b.Vertices {
		data.Vertices[i] = nap.NIFVec3{X: p[0], Y: p[1], Z: p[2]}
	}
	for i, p := range b.Normals {
		data.Normals[i] = nap.NIFVec3{X: p[0], Y: p[1], Z: p[2]}
	}
	data.UVSets = [][]nap.NIFVec2{b.UV}
	data.Bounds = nap.NIFBoundingSphere{Center: nap.NIFVec3{X: b.Bound.Center[0], Y: b.Bound.Center[1], Z: b.Bound.Center[2]}, Radius: b.Bound.Radius}
	data.ConsistencyType = b.Consistency
	shape.Data = data
	return shape
}

func (h *Relief) PrepareCurrentPlotContours(v *PlotLayout, groundOffset func() (float32, error)) (reason string, err error) {
	defer func() {
		var pending *nap.UnsupportedCurrent
		if !PlotCleanupPending(err) && errors.As(err, &pending) {
			reason = pending.Operation
			err = nil
		}
	}()
	if v.Current == nil {
		return "", errors.New("Plot contour lacks its assembled BODY")
	}
	var offset *float32
	for _, state := range []*nap.PlotMetadata{v.Current.Parent, v.Current.Ground} {
		if why, err := state.Register(); why != "" || err != nil {
			return why, err
		}
		if err := state.BeginGeometry(state.HasGeometry()); err != nil {
			return "", err
		}
		if state.HasGeometry() && offset == nil {
			value, err := groundOffset()
			if err != nil {
				return "", err
			}
			offset = &value
		}
		if err := state.DeformGeometry(func(g *nap.PlotContourGeometry, world lsystem.DefinitionTransform) error {
			return h.deformPlotGeometryAt(g, world, *offset, state)
		}); err != nil {
			return "", err
		}
		if err := state.AlignNodes(h.sampleCurrentTerrain); err != nil {
			return "", err
		}
		if err := state.FinishNodes(state.HasNodes()); err != nil {
			return "", err
		}
	}
	v.ParentContour, v.ParentNodes = v.Current.Parent.HasGeometry(), v.Current.Parent.HasNodes()
	return "", nil
}

func (a *PlotAsset) CurrentFallbackIssue() string {
	if a.Riverside || a.Goody || a.FacingDegrees != 0 || a.LocalHeight != 0 || a.LocalOffset != [2]float32{} {
		return fmt.Sprintf("Plot fallback requires its additional placement or goody operation: improvement=%t goody=%t riverside=%t facing=%g localHeight=%g localOffset=%v NIF=%q shaderNIF=%q KFM=%q",
			a.Improvement, a.Goody, a.Riverside, a.FacingDegrees, a.LocalHeight, a.LocalOffset,
			a.NIF, a.ShaderNIF, a.KFM)
	}
	return ""
}

func (v *PlotCurrent) FinishActors() (string, error) { return v.FinishActorsWithHost(nil) }

func (v *PlotCurrent) FinishActorsWithHost(host *PlotHostState) (string, error) {
	return v.FinishActorsWithReceivers(host, PlotAnimationReceivers{})
}

func (v *PlotCurrent) FinishActorsWithReceivers(host *PlotHostState, receivers PlotAnimationReceivers) (string, error) {
	if v == nil || v.Parent == nil || v.Ground == nil {
		return "", errors.New("Plot actor finalization lacks its Parent/Ground CURRENT")
	}

	if err := v.Parent.AdvanceCurrentActors(v.Parent.CurrentTree, 0, func(actor *nap.CurrentActor, event nap.CurrentAnimationEvent) error {
		return receivePlotAnimationEventWithReceivers(v.Parent.CurrentTree, actor, event, host, false, receivers)
	}); err != nil {
		return "", err
	}
	for _, state := range []*nap.PlotMetadata{v.Parent, v.Ground} {
		if why, err := state.FinishCurrentActors(); why != "" || err != nil {
			return why, err
		}
	}
	return "", nil
}

func (h *Relief) AdvancePlotCurrent(state *nap.PlotMetadata, tree *nap.CurrentTree, seconds float32, host *PlotHostState) error {
	return h.AdvancePlotCurrentWithReceivers(state, tree, seconds, host, PlotAnimationReceivers{})
}

func (h *Relief) AdvancePlotCurrentWithReceivers(state *nap.PlotMetadata, tree *nap.CurrentTree, seconds float32, host *PlotHostState, receivers PlotAnimationReceivers) error {
	if host == nil {
		return errors.New("Plot frame lacks its graphics Host snapshot")
	}
	if !host.AnimationDisabled {
		if err := state.AdvanceCurrentActors(tree, seconds, func(actor *nap.CurrentActor, event nap.CurrentAnimationEvent) error {
			return receivePlotAnimationEventWithReceivers(tree, actor, event, host, true, receivers)
		}); err != nil {
			return err
		}
	}
	return state.AdvanceCurrent(tree, seconds, host.AnimationDisabled, h.sampleCurrentTerrain)
}
