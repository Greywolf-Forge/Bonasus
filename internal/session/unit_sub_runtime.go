//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/formation"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type unitBodyRuntime struct {
	host               *services
	binding            *entityBinding
	tree               *nap.CurrentTree
	parentRoot         int
	parentOwner        nap.CurrentAVSlot
	healthModel        *nap.CurrentHealthModel
	promotion, enemy   *unitParentOverlay
	overlayCall        unitParentOverlayCall
	constructorLocal   lsystem.DefinitionTransform
	pending            *unitSubRuntime
	serial, generation uint64
	incarnation        uint32
	parent             *presentation.UnitEntityFields
	subs               []*unitSubRuntime
	frame              uint64
	camera             *presentation.WorldFrame
	retired            bool
	retiring           bool
	journalPublished   bool
	failed             error
	publication        *presentation.UnitCurrentBody
}
type unitSubRuntime struct {
	*unitSubQueueOwner
	entityModelMetadata
	spatialOwner            *presentation.EntitySpatialOwner
	spatial                 *presentation.EntitySpatialEntry
	timeOrdinal             uint64
	drawVisible, drawShadow bool

	drawViews          []presentation.UnitCurrentView
	drawSpecialB8      *unitMotionBlur
	drawSpecialBC      *unitTrail
	trailStartOutput   *unitTrailStartOutput
	owner              *unitBodyRuntime
	ordinal, meshGroup int
	sourceKind         int32
	renderClass        int
	art                unitSubArt
	modelLight         nap.CurrentEffectProvenance
	file               string
	cullValue          float32
	fields             presentation.UnitEntityFields

	local                                   lsystem.DefinitionTransform
	yaw, bank                               float32
	origin, shadowOrigin                    *nap.CurrentImport
	sourceReference, shadowReference        nap.AssetRef
	rootOwner, shadowOwner                  nap.CurrentAVSlot
	modelOutput                             *nap.CurrentAsset
	modelArgument, switchLocal              nap.CurrentAVSlot
	root, selected, shadow, attach, wrapper int
	frozen                                  []unitSubFrozen
	association                             animationAssociation
	vm                                      *presentation.UnitAnimationPath
	kfmOutput                               *nap.CurrentKFMSource
	actorOutput                             *nap.CurrentActor
	path                                    int32
	runStarted                              bool
	runEndHandle                            int32
	runEndOutput                            *audio.Output
	runEndRetired                           <-chan struct{}
	audioDebt                               []unitAudioLease
	globalShadowScale                       float32
	primaryColor                            nap.UnitPrimaryColor
	textureOutputs                          *unitPlayerTextureOutputs
	failed                                  error
}
type unitSubFrozen struct {
	origin    *nap.CurrentImport
	file      string
	reference nap.AssetRef
}

type unitSubCall struct {
	queries     unitSubQueries
	drawCamera  *presentation.WorldFrame
	drawCameras []presentation.WorldFrame
	drawView    int
	drawParent  func(presentation.UnitCurrentParentDraw, int32) error
}

func unitIdentity() lsystem.DefinitionTransform {
	return lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
}
func (sub *unitSubRuntime) fail(err error) error {
	if err != nil && sub.failed == nil {
		sub.failed = err
		if traceUnitModelCall {
			sub.traceModelCallerFailure("first-failure", err)
			if sub.drawSpecialBC != nil {
				sub.drawSpecialBC.trace("first-failure")
			}
		}
	}
	return err
}
func (sub *unitSubRuntime) currentLocal() (lsystem.DefinitionTransform, error) {
	if sub.root >= 0 {
		return sub.owner.tree.Local(sub.root)
	}
	return sub.local, nil
}
func (sub *unitSubRuntime) storeLocal(local lsystem.DefinitionTransform) error {
	if err := lsystem.ValidateInstanceTransform(local); err != nil {
		return err
	}
	if sub.root >= 0 {
		if err := sub.owner.tree.SetLocal(sub.root, local); err != nil {
			return err
		}
	} else {
		sub.local = local
	}
	sub.fields.Flags |= 2
	return nil
}
func (sub *unitSubRuntime) setPosition(point [3]float32, ground bool, call unitSubCall) error {
	local, err := sub.currentLocal()
	if err != nil {
		return err
	}
	terrain, err := sub.terrain(call)
	if err != nil {
		return err
	}
	point, err = terrain.NormalizeCurrentPosition(point)
	if err != nil {
		return err
	}

	if ground {
		point[2] = 0
		if sub.art.domain == 1 && !sub.art.actAsLand {
			point[2], err = detailFloat(call.queries.provider, "AIR_BOMB_HEIGHT")
			if err != nil {
				return err
			}
			if !unitSubFinite(point[2]) {
				return errors.New("nonfinite AIR_BOMB_HEIGHT")
			}
			ground = false
		}
	}
	if ground {

		water := terrain.WaterElevation()
		height, err := terrain.HeightAt(point, false)
		if err != nil {
			return err
		}
		if height < water {
			height = water
		}
		point[2] = unitSubAdd(point[2], height)
	}
	if local.Translation == point {
		return nil
	}
	local.Translation = point
	if err := sub.storeLocal(local); err != nil {
		return err
	}
	return relocateEntitySpatial(call.queries.host, sub.spatialOwner, sub.spatial, &sub.fields, point)
}
func (sub *unitSubRuntime) setHeading(yaw, bank float32, call unitSubCall) error {
	if !unitSubFinite(yaw) || !unitSubFinite(bank) {
		return errors.New("nonfinite Unit heading/bank")
	}
	local, err := sub.currentLocal()
	if err != nil {
		return err
	}

	sin, cos := pc24.SinCos(float64(yaw))
	local.Rotation = [9]float32{cos, -sin, 0, sin, cos, 0, 0, 0, 1}
	if err := sub.updateShadowRotation(local.Rotation, call); err != nil {
		return err
	}
	amount := float32(pc24.Mul(float64(sub.art.bankRate), float64(bank)))
	if amount != 0 {
		amount = max(math.Float32frombits(0xbf490fdb), min(math.Float32frombits(0x3f490fdb), amount))
		sn, cs := pc24.SinCos(float64(amount))
		right := unitIdentity()

		right.Rotation = [9]float32{cs, 0, -sn, 0, 1, 0, sn, 0, cs}
		left := unitIdentity()
		left.Rotation = local.Rotation
		composed, err := lsystem.ComposeInstanceTransform(left, right, lsystem.DefinitionPrecision24)
		if err != nil {
			return err
		}
		local.Rotation = composed.Rotation
	}

	if sub.root >= 0 {
		if err := sub.owner.tree.SetLocal(sub.root, local); err != nil {
			return err
		}
	} else {
		sub.local = local
	}
	sub.yaw, sub.bank = yaw, bank
	return nil
}
func (sub *unitSubRuntime) temporaryHide(hidden bool, call unitSubCall) (err error) {
	if sub.failed != nil {
		return sub.failed
	}
	defer func() { sub.fail(err) }()
	hidden = hidden || sub.fields.Flags&0x200 != 0
	sub.fields.Hidden(hidden)
	if !call.queries.host.catalog.DynamicUnitPaging() {
		return nil
	}
	if hidden {
		if sub.root >= 0 {
			local, err := sub.owner.tree.Local(sub.root)
			if err != nil {
				return err
			}
			sub.local = local
			if err := sub.releaseBodyRoot(); err != nil {
				return err
			}

			sub.owner.tree.ReleaseRetired()
		}
		return nil
	}
	if sub.root >= 0 {
		return nil
	}
	if err := sub.loadModel(call); err != nil {
		return err
	}

	if sub.root >= 0 {
		if err := sub.restorePagedBody(); err != nil {
			return err
		}
		if err := sub.describe(call); err != nil {
			return err
		}
		if err := sub.setHeading(sub.yaw, sub.bank, call); err != nil {
			return err
		}

		sub.owner.tree.ReleaseRetired()
	}
	return nil
}

func (sub *unitSubRuntime) restorePagedBody() error {
	local := sub.local
	local.Scale = float32(math.Abs(float64(local.Scale)))
	if err := sub.storeLocal(local); err != nil {
		return err
	}
	for range 2 {
		if err := sub.rootOwner.Borrow().Update(sub.fields.PoseTime, true); err != nil {
			return err
		}
	}
	return nil
}

func (sub *unitSubRuntime) services(call unitSubCall) presentation.UnitPathServices {
	return presentation.UnitPathServices{Queries: call.queries, SelectFrozen: func(id uint16) error { return sub.selectFrozen(id, call) }, Command: func(command presentation.UnitTextCommand) error { return sub.textCommand(command, call) }}
}
func (sub *unitSubRuntime) startPath(path int32, changeOnly bool, call unitSubCall) error {
	if sub.failed != nil {
		return sub.failed
	}
	if path == -1 || changeOnly && path == sub.path {
		return nil
	}
	if sub.vm != nil {
		if err := sub.vm.Start(path, sub.services(call)); err != nil {
			return sub.fail(err)
		}
	}
	if path != sub.path {
		if path == 1 {
			sub.runStarted = true
			sub.fields.Flags &^= 0x1000
			if err := sub.startAudio(call); err != nil {
				return sub.fail(err)
			}
			if err := sub.startTrail(call); err != nil {
				return sub.fail(err)
			}
		}
		if sub.path == 1 {
			sub.runStarted = false
			if sub.fields.Flags&0x1000 == 0 {
				sub.fields.Flags |= 0x1000
				if err := sub.initializeAudio(call); err != nil {
					return sub.fail(err)
				}
			}
			sub.fields.Flags &^= 0x1000
		}
	}
	sub.path = path
	return nil
}
func (sub *unitSubRuntime) tick(delta float32, call unitSubCall) error {
	if sub.failed != nil {
		return sub.failed
	}
	if err := sub.tickQueue(delta, call); err != nil {
		return sub.fail(err)
	}
	if err := sub.fields.AdvanceTime(delta); err != nil {
		return sub.fail(err)
	}
	if sub.drawSpecialBC != nil {
		alive, err := sub.drawSpecialBC.tick(delta, call)
		if err != nil {
			return sub.fail(err)
		}
		if !alive {
			if err := sub.retireTrail(); err != nil {
				return sub.fail(err)
			}
		}
	}
	if sub.drawSpecialB8 != nil {
		alive, err := sub.drawSpecialB8.tick(delta)
		if err != nil {
			return sub.fail(err)
		}
		if !alive {
			if err := sub.retireMotionBlur(); err != nil {
				return sub.fail(err)
			}
		}
	}
	return nil
}

func (h *services) newUnitBodyRuntime(binding *entityBinding, defaultSize func() (float32, error)) error {
	body := binding.UnitBody
	if body == nil || body.Generation == 0 || !h.render.live || h.graphicsAssets == nil {
		return errors.New("UnitSub setup lacks the current UnitBody/graphics owner")
	}
	runtime := binding.unitRuntime
	if err := runtime.checkParentBinding(binding); err != nil {
		return err
	}
	if runtime.retired || runtime.retiring || body.Serial != binding.Serial {
		return errors.New("Unit Setup lost its live constructor-owned Parent")
	}
	if err := runtime.checkBeforeSetup(); err != nil {
		return err
	}
	runtime.host = h
	runtime.tree = nap.ProcessEffects().NewCurrentTree(&h.inlineTime)
	runtime.generation, runtime.incarnation = body.Generation, h.render.epoch
	body.runtime = runtime
	runtime.parent.Setup()
	if err := runtime.initializeParentRoot(); err != nil {
		return err
	}
	local, err := runtime.tree.Local(runtime.parentRoot)
	if err != nil {
		return err
	}
	runtime.constructorLocal = local
	return runtime.registerParentEntity(3, defaultSize)
}

func (h *services) appendUnitSub(p gamecore.Provider, binding *entityBinding, group int) (err error) {
	body := binding.UnitBody
	runtime := body.runtime
	ordinal := len(runtime.subs)
	if ordinal != len(body.Members) {
		return errors.New("Unit constructor lost its appended member prefix")
	}

	sub := &unitSubRuntime{owner: runtime, ordinal: ordinal, meshGroup: group, sourceKind: 0, renderClass: 22, fields: presentation.NewUnitEntityFields(), local: runtime.constructorLocal, root: -1, selected: -1, shadow: -1, attach: -1, wrapper: -1, path: -1}
	runtime.pending = sub
	defer func() { sub.fail(err) }()

	q := unitSubQueries{provider: p, host: h, binding: binding, body: body, parent: true, ordinal: ordinal}
	queueOwner := &unitSubQueueOwner{sub: sub, needsApply: true}
	defaultCommand := &unitSubDefaultCommand{}
	if err := defaultCommand.constructNormal(q.missionEvent); err != nil {
		return err
	}
	queueOwner.unitSubDefaultCommand = defaultCommand
	sub.unitSubQueueOwner = queueOwner
	art, err := q.artSource(group)
	if err != nil {
		return err
	}
	sub.art = art
	q.art = art.identity
	sub.fields.Setup()
	sub.file = art.nif
	if h.render.plotShaders && art.shader != "" {
		sub.file = art.shader
	}
	call := unitSubCall{queries: q}
	if !h.catalog.DynamicUnitPaging() || sub.fields.Flags&0x40 == 0 {
		if err := sub.acquireBody(call); err != nil {
			return err
		}

		if err := sub.prepareLoadedBody(); err != nil {
			return err
		}
	}
	sub.cullValue = 3
	if err := applyUnitSubWater(sub.sourceKind, &sub.cullValue, &sub.renderClass, q.belowWater, func() (bool, error) {
		if h.entities.initialAlpha == nil {
			return false, errors.New("Unit constructor lacks actual initial Landscape alpha")
		}
		return *h.entities.initialAlpha, nil
	}); err != nil {
		return err
	}
	if sub.root >= 0 {
		if err := sub.finishLoadedBody(call); err != nil {
			return err
		}
	}
	if err := sub.registerSpatial(call); err != nil {
		return err
	}
	sub.fields.Flags &^= 0x200
	sub.fields.Time = 0
	sub.runEndHandle = 0
	runtime.subs = append(runtime.subs, sub)
	body.Members = append(body.Members, formation.Figure{MeshGroup: group, Point: sub.local.Translation})
	body.Warmups = append(body.Warmups, 0)
	runtime.pending = nil
	return nil
}

func (sub *unitSubRuntime) captureCurrentMember() presentation.UnitCurrentMember {
	return sub.captureMemberFrom(0)
}

func (sub *unitSubRuntime) captureMemberFrom(first int) presentation.UnitCurrentMember {
	end := len(sub.drawViews)
	views := sub.drawViews[first:end:end]
	member := presentation.UnitCurrentMember{Ordinal: sub.ordinal, MeshGroup: sub.meshGroup, RenderClass: sub.renderClass, Visible: len(views) != 0, Cold: sub.root < 0, Flags: sub.fields.Flags, Path: sub.path, Time: sub.fields.Time, PoseTime: sub.fields.PoseTime, PrimaryColor: sub.primaryColor, Views: views}
	member.ModelLight = sub.modelLight
	if sub.fields.Descriptor != nil {
		member.Spatial = *sub.fields.Descriptor
	}
	if sub.failed != nil {
		member.Issue = sub.failed.Error()
	} else if sub.owner.failed != nil {
		member.Issue = sub.owner.failed.Error()
	}
	return member
}

func (runtime *unitBodyRuntime) capture(h *services, body *UnitBody) error {
	return runtime.captureWithFrameLights(h, body, nil)
}

func (runtime *unitBodyRuntime) captureWithFrameLights(h *services, body *UnitBody, first *presentation.UnitCurrentBody) error {
	if runtime == nil || runtime.retired || body == nil || body.runtime != runtime {
		return errors.New("Unit CURRENT capture outside body lifetime")
	}
	value := &presentation.UnitCurrentBody{Incarnation: runtime.incarnation, Serial: runtime.serial, Generation: runtime.generation, Frame: runtime.frame, Camera: runtime.camera, PlotSize: body.PlotSize}
	if runtime.failed != nil {
		value.Issue = runtime.failed.Error()
	}
	if len(runtime.subs) > 0 {
		value.Members = make([]presentation.UnitCurrentMember, len(runtime.subs))
		for i, sub := range runtime.subs {
			value.Members[i] = sub.captureCurrentMember()
		}
	}
	if first != nil {
		value.UnitLight, value.MechLight = first.UnitLight, first.MechLight
		runtime.publication = value
		return nil
	}
	var err error
	value.UnitLight, value.MechLight, err = h.graphicsLights.captureNamed()
	if err != nil {
		return err
	}
	runtime.publication = value
	return nil
}
func (runtime *unitBodyRuntime) retire() (err error) {
	if runtime == nil || runtime.retired {
		return nil
	}
	runtime.retiring = true
	defer func() {
		if err != nil {
			runtime.failed = errors.Join(runtime.failed, err)
		}
	}()

	if runtime.overlayCall.pending() {
		return errors.Join(runtime.overlayCall.failure, &nap.UnsupportedCurrent{Operation: "Unit Parent overlay constructor has unfinished caller ownership; exception unwind is not qualified"})
	}

	if err := retireUnitParentOverlay(&runtime.promotion); err != nil {
		return err
	}
	if err := retireUnitParentOverlay(&runtime.enemy); err != nil {
		return err
	}

	seen := make(map[*unitSubRuntime]bool)
	for _, sub := range runtime.subs {
		if sub == nil || seen[sub] {
			continue
		}
		seen[sub] = true
		if err := sub.retireWithModelCallerLocals(); err != nil {
			return err
		}
	}
	if runtime.pending != nil && !seen[runtime.pending] {
		if err := runtime.pending.retireWithModelCallerLocals(); err != nil {
			return err
		}
	}
	if err := runtime.retireParent(); err != nil {
		return err
	}
	runtime.retired = true
	return nil
}

func unitSubError(body *UnitBody, sub *unitSubRuntime, err error) error {
	return fmt.Errorf("Unit %d:%d serial%d generation%d member%d: %w", body.Unit.Owner, body.Unit.ID, body.Serial, body.Generation, sub.ordinal, err)
}
