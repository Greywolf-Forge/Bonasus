//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"io/fs"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/terrain"
)

func (sub *unitSubRuntime) acquireModel(file string, flags uint32, playerMaps bool, call unitSubCall) (*nap.CurrentImport, error) {
	if sub.failed != nil {
		return nil, sub.failed
	}
	if sub.modelOutput != nil {
		return nil, errors.New("Unit model acquisition has an unfinished caller output")
	}
	if err := call.queries.check(); err != nil {
		return nil, err
	}
	var endModelCall func(*nap.CurrentAsset, error)
	var observeModelCall nap.CurrentAssetAcquireObserver
	if traceUnitModelCall {
		endModelCall, observeModelCall = sub.beginUnitModelCall(call.queries, file, flags)
	}
	assets := call.queries.host.graphicsAssets
	acquire := assets.AcquireObserved
	if playerMaps {
		acquire = assets.AcquirePlayerModel
	}
	asset, err := acquire(file, flags, observeModelCall)

	sub.modelOutput = asset
	if endModelCall != nil {
		endModelCall(asset, err)
	}
	if err != nil {
		return nil, err
	}
	return sub.adoptModelOutput()
}

func (sub *unitSubRuntime) adoptModelOutput() (*nap.CurrentImport, error) {
	asset := sub.modelOutput
	if asset == nil || asset.Origin == nil {
		return nil, errors.New("Unit SOURCE acquisition has no reached CURRENT owner")
	}
	return sub.owner.tree.AdoptCurrent(asset.Origin)
}

func (sub *unitSubRuntime) modelOutputReference(origin *nap.CurrentImport) nap.AssetRef {
	if sub.modelOutput != nil && sub.modelOutput.Origin == origin {
		return sub.modelOutput.Reference
	}
	return nap.AssetRef{}
}

func (sub *unitSubRuntime) storeBodyModel(origin *nap.CurrentImport) error {
	if !sub.modelArgument.Borrow().IsNull() {
		return errors.New("Unit model receiver has an unfinished by-value argument")
	}
	ref, err := origin.RootReference()
	if err != nil {
		return err
	}
	if err := sub.modelArgument.Set(ref); err != nil {
		return err
	}
	err = sub.rootOwner.Set(sub.modelArgument.Borrow())
	if sub.rootOwner.Borrow() == ref {

		sub.root, sub.origin, sub.selected = origin.Root(), origin, origin.Root()
		sub.sourceReference = sub.modelOutputReference(origin)
	}
	return err
}

func (sub *unitSubRuntime) releaseModelOutput(origin *nap.CurrentImport) error {
	if sub.modelOutput == nil || sub.modelOutput.Origin != origin {
		return errors.New("Unit model suffix lost its actual acquired output")
	}

	if err := origin.ReleaseRoot(); err != nil {
		return err
	}
	sub.modelOutput = nil
	return nil
}

func (sub *unitSubRuntime) finishBodyModelCall() error {
	if err := sub.modelArgument.Clear(); err != nil {
		return err
	}
	return sub.releaseModelOutput(sub.origin)
}

func (sub *unitSubRuntime) beginModelSwitch() (int, error) {
	if !sub.switchLocal.Borrow().IsNull() {
		return -1, errors.New("Unit Switch construction has an unfinished local owner")
	}
	tree := sub.owner.tree
	wrapper := tree.NewSwitchNode()
	ref, err := tree.AVReference(wrapper)
	if err != nil {
		return wrapper, err
	}
	if err := sub.switchLocal.Set(ref); err != nil {
		return wrapper, err
	}
	if err := tree.Attach(wrapper, sub.root, false); err != nil {
		return wrapper, err
	}
	if err := tree.Select(wrapper, 0); err != nil {
		return wrapper, err
	}
	err = sub.rootOwner.Set(ref)
	if sub.rootOwner.Borrow() == ref {
		sub.root, sub.wrapper = wrapper, wrapper
		sub.frozen = nil
	}
	return wrapper, err
}

func (sub *unitSubRuntime) attachFrozenModel(wrapper int, freeze *nap.CurrentImport, file string, id uint16) error {
	tree := sub.owner.tree
	if err := tree.SetName(freeze.Root(), fmt.Sprintf("EC%04d", id)); err != nil {
		return err
	}
	if err := tree.Attach(wrapper, freeze.Root(), false); err != nil {
		return err
	}
	sub.frozen = append(sub.frozen, unitSubFrozen{origin: freeze, file: file, reference: sub.modelOutputReference(freeze)})
	return sub.releaseModelOutput(freeze)
}

func (sub *unitSubRuntime) modelOnly(root int, at float32, controllers bool) error {
	if sub.vm != nil {
		return sub.vm.Actor().UpdateModel(root, at, controllers)
	}
	return sub.owner.tree.Update(root, nap.CurrentUpdate{Time: at, VisitHidden: true, Controllers: controllers})
}

func (sub *unitSubRuntime) acquireBody(call unitSubCall) (err error) {
	if sub.failed != nil {
		return sub.failed
	}
	defer func() { sub.fail(err) }()
	if sub.root >= 0 || !sub.rootOwner.Borrow().IsNull() {
		return errors.New("Unit load attempted over an existing Sub+C")
	}
	origin, err := sub.acquireModel(sub.file, 0x64, true, call)
	if err != nil {
		return err
	}
	if err := sub.storeBodyModel(origin); err != nil {
		return err
	}
	metadataComplete := false
	if traceUnitModelCall {
		if finishTrace := sub.beginUnitBodyMetadataTrace(call.queries); finishTrace != nil {
			defer func() { finishTrace(metadataComplete, metadataComplete && err == nil, err) }()
		}
	}
	attach := call.queries.host.currentAttachServices(call.queries.provider)
	call.queries.host.bindUnitAttachmentIsolation(attach, sub, call.queries)
	if err = sub.completeModelMetadata(nap.CurrentModelMetadataCall{
		Tree: sub.owner.tree, WalkRoot: sub.root, CurrentRoot: func() int { return sub.root },
		Assets: call.queries.host.graphicsAssets, Attach: attach,
	}); err != nil {
		return err
	}
	metadataComplete = true
	return sub.finishBodyModelCall()
}
func (sub *unitSubRuntime) prepareLoadedBody() error {
	tree := sub.owner.tree
	if sub.root < 0 {
		return errors.New("Unit loaded preparation has NULL Sub+C")
	}
	if err := tree.PrepareUnitProperties(sub.root); err != nil {
		return err
	}
	if err := tree.RefreshLightScopes(sub.root); err != nil {
		return err
	}
	return tree.Update(sub.root, nap.CurrentUpdate{Time: sub.fields.PoseTime, VisitHidden: true, Controllers: true})
}
func (sub *unitSubRuntime) loadModel(call unitSubCall) error {
	if err := sub.acquireBody(call); err != nil {
		return err
	}
	return sub.finishLoadedBody(call)
}
func (sub *unitSubRuntime) finishLoadedBody(call unitSubCall) (err error) {
	if sub.failed != nil {
		return sub.failed
	}
	defer func() { sub.fail(err) }()
	tree, origin := sub.owner.tree, sub.origin
	if origin == nil || sub.root < 0 {
		return errors.New("unit: figure has no model")
	}
	if err := sub.prepareLoadedBody(); err != nil {
		return err
	}
	if sub.shadow < 0 && sub.art.shadow != "" {
		shadow, err := sub.acquireModel(sub.art.shadow, 0x64, false, call)
		if err != nil {
			return err
		}
		ref, err := shadow.RootReference()
		if err != nil {
			return err
		}
		err = sub.shadowOwner.Set(ref)
		if sub.shadowOwner.Borrow() == ref {
			sub.shadowOrigin, sub.shadow = shadow, shadow.Root()
			sub.shadowReference = sub.modelOutputReference(shadow)
		}
		if err != nil {
			return err
		}
		if err := sub.releaseModelOutput(shadow); err != nil {
			return err
		}
		scale, err := detailFloat(call.queries.provider, "SHADOW_SCALE")
		if err != nil {
			return err
		}
		sub.globalShadowScale = scale
		if err := tree.SetUnitShadowScale(sub.shadow, sub.art.shadowScale, scale); err != nil {
			return err
		}
		if err := tree.PrepareUnitShadowAlpha(sub.shadow); err != nil {
			return err
		}
	}
	sub.attach = -1
	if sub.art.shadowNode != "" {
		sub.attach, err = tree.FindUnitShadowAttachNode(sub.root, sub.art.shadowNode)
		if err != nil {
			return err
		}
	}
	if sub.shadow >= 0 {
		if _, err := tree.ShareUnitShadowMaterial(sub.root, sub.shadow); err != nil {
			return err
		}
		if err := tree.PrepareUnitProperties(sub.shadow); err != nil {
			return err
		}
	}
	if sub.art.kfm != "" {
		bound, err := sub.bindAnimationPath(call)
		if err != nil {
			return err
		}

		if bound {
			if err := tree.PrepareUnitBoundAlpha(sub.root); err != nil {
				return err
			}
			if err := sub.registerAnimationAssociation(); err != nil {
				return err
			}
			call.queries.host.entities.initializeAnimationTextReceiver()
			if err := tree.PrepareUnitProperties(sub.root); err != nil {
				return err
			}
		}
	}
	if sub.vm != nil {
		wrapper, err := sub.beginModelSwitch()
		if err != nil {
			return err
		}
		if len(sub.art.kfm) < 4 {
			return errors.New("Unit freeze source KFM path lacks its four-byte suffix")
		}
		for _, id := range []uint16{1000, 1021, 1031, 1051, 1052, 1054, 1055, 1057, 1058, 1060, 1061, 1063, 1064, 1066, 1067, 2021, 3021} {
			present, err := sub.vm.DefinesSequence(id)
			if err != nil {
				return err
			}
			if !present {
				continue
			}
			file := fmt.Sprintf("%s_freeze%04d.nif", sub.art.kfm[:len(sub.art.kfm)-4], id)
			freeze, err := sub.acquireModel(file, 0xe4, true, call)
			var pending interface{ FinishCleanup() error }
			if sub.modelOutput == nil && errors.Is(err, fs.ErrNotExist) && !errors.As(err, &pending) {
				continue
			}
			if err != nil {
				return err
			}
			if err := sub.attachFrozenModel(wrapper, freeze, file, id); err != nil {
				return err
			}
		}
		if err := sub.switchLocal.Clear(); err != nil {
			return err
		}
	}

	sub.path = -1
	sub.runStarted = false
	if sub.fields.Flags&0x1000 == 0 {
		sub.fields.Flags |= 0x1000
		if err := sub.initializeAudio(call); err != nil {
			return err
		}
	}
	sub.fields.Flags &^= 0x1000
	event := sub.defaultEvent
	if event == -1 {
		event, err = call.queries.missionEvent(42)
		if err != nil {
			return err
		}
	}
	path, err := call.queries.eventPath(event)
	if err != nil {
		return err
	}
	draw, err := call.queries.RandomFloat()
	if err != nil {
		return err
	}
	if !unitSubFinite(draw) || draw < 0 || draw > 1 {
		return errors.New("Unit warmup draw outside current ASync float domain")
	}
	remaining := float32(pc24.Add(pc24.Mul(float64(draw), 3), 1))
	if err := sub.enqueue(unitSubCommand{kind: unitWarmup, path: path, remaining: remaining}); err != nil {
		return err
	}
	if err := sub.attachUnitLight(call); err != nil {
		return err
	}
	visual, err := call.queries.visualSource()
	if err != nil {
		return err
	}
	sub.primaryColor, err = nap.ObserveUnitPrimaryColor(int(visual.visualOwner), int(visual.playerColor), int(visual.primary), visual.primaryRGBA)
	if err != nil {
		return err
	}
	if err := sub.applyUnitPlayerTextures(call.queries.host.graphicsAssets, visual); err != nil {
		return err
	}
	if err := tree.PrepareUnitProperties(sub.root); err != nil {
		return err
	}
	if err := tree.RefreshLightScopes(sub.root); err != nil {
		return err
	}
	if err := sub.modelOnly(sub.root, sub.fields.PoseTime, true); err != nil {
		return err
	}
	sub.fields.Flags |= 4
	if _, err := call.queries.host.observeCurrentNotify(call.queries, 44); err != nil {
		return err
	}
	if err := sub.refreshAdditionalLayers(call); err != nil {
		return err
	}
	return sub.releaseAnimationKFMOutput()
}

func (sub *unitSubRuntime) attachUnitLight(call unitSubCall) error {
	manager := call.queries.host.graphicsLights
	if manager == nil || manager.failure != nil {
		return errors.New("Unit light lacks the actual graphics bootstrap owner")
	}
	light := manager.units
	if sub.sourceKind != 2 && sub.art.mech {
		light = manager.mechanical
	}
	if light.asset == nil || light.asset.Origin == nil {
		return errors.New("Unit light lacks its actual selected SOURCE")
	}

	ref, err := light.asset.Origin.Tree().EffectReference(light.object)
	if err != nil {
		return err
	}
	if err := sub.owner.tree.AttachEffectReference(sub.root, ref); err != nil {
		return err
	}
	sub.modelLight = ref.Provenance()
	return sub.owner.tree.RefreshLightScopes(sub.root)
}
func (sub *unitSubRuntime) selectFrozen(sequence uint16, call unitSubCall) error {
	requested, err := ClientOption(call.queries.provider, true, 5)
	if err != nil {
		return err
	}
	frozen, err := sub.owner.tree.SelectUnitFrozen(sub.wrapper, sequence, requested, sub.owner.parent.Flags, sub.runStarted, sub.fields.Flags&0x2000 != 0)
	if err != nil {
		return err
	}
	if frozen {
		sub.fields.Flags |= 0x2000
	} else {
		sub.fields.Flags &^= 0x2000
	}
	return nil
}
func (sub *unitSubRuntime) terrain(call unitSubCall) (*terrain.Relief, error) {
	value, ok := call.queries.host.landscape.(*terrain.Relief)
	if !ok || value == nil {
		return nil, errors.New("Unit CURRENT needs the current actual terrain sampler")
	}
	return value, nil
}
func (sub *unitSubRuntime) updateModel(call unitSubCall) error {
	h := call.queries.host
	tree := sub.owner.tree
	if sub.vm != nil && sub.fields.Flags&0x2000 == 0 && !h.plotAnimationDisabled && sub.fields.Flags&4 != 0 {
		if err := sub.vm.Advance(sub.fields.PoseTime, sub.services(call)); err != nil {
			return err
		}
		sub.fields.Flags |= 2
	}
	if sub.root < 0 {
		return nil
	}
	local, err := tree.Local(sub.root)
	if err != nil {
		return err
	}
	scale, err := call.globalUnitScale()
	if err != nil {
		return err
	}
	base := pc24.Mul(float64(sub.art.scale), float64(scale))
	if err := sub.applyModelScale(&local, base); err != nil {
		return err
	}
	if sub.fields.Flags&6 != 0 {
		if err := sub.modelOnly(sub.root, sub.fields.PoseTime, true); err != nil {
			return err
		}
	}

	if sub.metadata.HasNodes() && !h.plotAnimationDisabled {
		land, err := sub.terrain(call)
		if err != nil {
			return err
		}
		if err := sub.advanceModelMetadata(tree, func() int { return sub.root }, func(point [3]float32, normal, water bool) (float32, [3]float32, error) {
			return land.SampleCurrentTerrainWithQueries(point, normal, water, func(axis int) (bool, error) {
				return h.currentMapWrap(call.queries.provider, axis)
			})
		}); err != nil {
			return err
		}
	}
	terrain, err := sub.terrain(call)
	if err != nil {
		return err
	}
	if sub.art.mech && sub.art.domain == 2 && sub.art.bankRate == 0 {
		if err := tree.AlignToTerrain(sub.root, true, true, 0, terrain.SampleCurrentTerrain); err != nil {
			return err
		}
		if err := sub.modelOnly(sub.root, 0, false); err != nil {
			return err
		}
	}
	_, err = tree.UpdateUnitShadow(nap.UnitShadowUpdate{Root: sub.root, Shadow: sub.shadow, Attach: sub.attach, ArtScale: sub.art.scale, ArtShadowScale: sub.art.shadowScale, GlobalShadowScale: sub.globalShadowScale, CullValue: sub.cullValue, Sea: sub.art.domain == 0,
		FrozenAnimations: func() (bool, error) { return ClientOption(call.queries.provider, true, 5) }, GlobalUnitScale: call.globalUnitScale, WaterHeight: func() (float32, error) { return terrain.WaterElevation(), nil }, TerrainHeight: terrain.HeightAt, Terrain: terrain.SampleCurrentTerrain, ModelUpdate: sub.modelOnly})
	return err
}
func (sub *unitSubRuntime) updateShadowRotation(rotation [9]float32, call unitSubCall) error {
	if sub.shadow < 0 {
		return nil
	}
	tree := sub.owner.tree
	local, err := tree.Local(sub.shadow)
	if err != nil {
		return err
	}
	local.Rotation = rotation
	if err := tree.SetLocal(sub.shadow, local); err != nil {
		return err
	}
	if err := sub.modelOnly(sub.shadow, 0, true); err != nil {
		return err
	}
	domain, err := call.queries.domain()
	if err != nil {
		return err
	}
	terrain, err := sub.terrain(call)
	if err != nil {
		return err
	}
	if err := tree.AlignToTerrain(sub.shadow, domain != 0, true, sub.cullValue, terrain.SampleCurrentTerrain); err != nil {
		return err
	}
	return sub.modelOnly(sub.shadow, 0, true)
}

type unitPlayerTextureOutputs struct {
	slots       [3]nap.CurrentSourceTextureSlot
	colorFrames [3]*nap.CurrentUnitColorTextureCallFrame
	unfinished  [3]nap.CurrentSourceTextureReference
}

func (outputs *unitPlayerTextureOutputs) hold(index int, ref nap.CurrentSourceTextureReference) error {
	if err := outputs.slots[index].Set(ref); err != nil {

		outputs.unfinished[index] = ref
		return err
	}
	return nil
}

func (sub *unitSubRuntime) releaseUnitTextureOutputs() error {
	outputs := sub.textureOutputs
	if outputs == nil {
		return nil
	}
	for i := range outputs.slots {
		if frame := outputs.colorFrames[i]; frame != nil {
			if err := frame.FinishRelease(); err != nil {
				return err
			}
			outputs.colorFrames[i] = nil
		}
		if !outputs.unfinished[i].IsNull() {
			if err := outputs.unfinished[i].FinishRelease(); err != nil {
				return err
			}
			outputs.unfinished[i] = nap.CurrentSourceTextureReference{}
		}
		if err := outputs.slots[i].Clear(); err != nil {
			return err
		}
	}
	sub.textureOutputs = nil
	return nil
}

func (sub *unitSubRuntime) applyUnitPlayerTextures(assets *nap.CurrentAssets, visual unitSubVisual) (err error) {
	if sub.textureOutputs != nil {
		return errors.New("Unit texture outputs require explicit release before another assignment")
	}
	primary, err := nap.UnitColorTexture(visual.primary, visual.primaryRGBA)
	if err != nil {
		return err
	}
	secondary, err := nap.UnitColorTexture(visual.secondary, visual.secondaryRGBA)
	if err != nil {
		return err
	}
	decal, err := nap.UnitAssetTexture(visual.decal)
	if err != nil {
		return err
	}
	outputs := new(unitPlayerTextureOutputs)
	sub.textureOutputs = outputs
	for i, request := range []nap.UnitTextureSource{primary, secondary, decal} {
		if color, rgba, ok := request.Color(); ok {

			outputs.colorFrames[i], err = assets.AcquireUnitColorTexture(color, rgba, &outputs.slots[i])
			if err != nil {
				return err
			}
			continue
		}
		var ref nap.CurrentSourceTextureReference
		var acquireErr error
		if filename, ok := request.Asset(); ok {
			ref, acquireErr = assets.AcquireFileSourceTexture(filename, nil, 0)
		}

		ownErr := outputs.hold(i, ref)
		if err = errors.Join(acquireErr, ownErr); err != nil {
			return err
		}
	}
	if err = sub.owner.tree.ApplyUnitPlayerColor(sub.root,
		nap.UnitPlayerTextures{Primary: primary, Secondary: secondary, Decal: decal},
		nap.UnitPlayerTextureSources{Primary: outputs.slots[0].Borrow(),
			Secondary: outputs.slots[1].Borrow(), Decal: outputs.slots[2].Borrow()}); err != nil {
		return err
	}
	return sub.releaseUnitTextureOutputs()
}
