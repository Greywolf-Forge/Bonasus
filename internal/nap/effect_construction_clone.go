// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"maps"
	"math"
	"strings"
)

func (i *CurrentImport) NativeClone(selected int, clock *InlineTimeCache, cloneRuntime NativeCloneRuntime) (*CurrentImport, error) {
	return i.nativeClone(selected, clock, cloneRuntime, false)
}

func (i *CurrentImport) nativeClone(selected int, clock *InlineTimeCache, cloneRuntime NativeCloneRuntime, selectedProjection bool) (result *CurrentImport, returned error) {
	if i == nil || i.tree == nil || i.rig == nil {
		return nil, errors.New("native CURRENT clone has no source owner")
	}
	if i.tree.shadowMaterialPending != nil {
		return nil, unsupportedCurrent("native CURRENT clone must finish the pending Unit shadow material call")
	}
	if selected == -1 {
		selected = i.root
	}
	if !i.tree.valid(selected) || i.tree.nodes[selected].origin != i {
		return nil, errors.New("native CURRENT clone selects a foreign AV")
	}
	if i.actor != nil {
		return nil, unsupportedCurrent("native CURRENT clone of a managed actor requires its typed copy operator")
	}
	if i.runtime != nil && cloneRuntime == nil {
		return nil, unsupportedCurrent("native CURRENT clone lacks its typed runtime copy operator")
	}
	if i.runtime != nil && selected != i.root && !selectedProjection {
		return nil, unsupportedCurrent("selected native CURRENT runtime clone requires an occurrence projection")
	}
	if selectedProjection {
		if _, ok := i.runtime.(CurrentNativeObjectRuntime); !ok {
			return nil, unsupportedCurrent("selected native CURRENT clone requires a staged runtime projection")
		}
	}
	out := NewCurrentTree(clock)
	out.effects = i.tree.effects
	out.graphicsRandom = i.tree.graphicsRandom
	out.pathBankProcess = i.tree.pathBankProcess
	copyImport := &CurrentImport{identity: newCurrentImportIdentity(), physicalSource: i.physicalSource, tree: out, rig: i.rig, root: -1, records: make(map[int][]int), controllerIssues: maps.Clone(i.controllerIssues)}
	copyImport.extensionReport = i.extensionReport
	copyImport.effectSockets = i.effectSockets
	var inline *nativeInlineCopy
	defer func() {
		if returned != nil {
			result = copyImport
			returned = &CurrentNativeCloneError{cause: returned, prefix: copyImport, context: inline}
		}
	}()
	inline, err := newNativeInlineCopy(i, copyImport)
	if err != nil {
		return nil, err
	}
	var typed CurrentNativeObjectRuntime
	if _, staged := i.runtime.(CurrentNativeObjectRuntime); staged {

		copyImport.occurrences = make([]int, len(i.occurrences))
		for at := range copyImport.occurrences {
			copyImport.occurrences[at] = -1
		}
		copyImport.runtime, err = cloneRuntime(i.runtime, copyImport.World)
		if err != nil {
			return nil, err
		}
		var ok bool
		typed, ok = copyImport.runtime.(CurrentNativeObjectRuntime)
		if !ok {
			return nil, errors.New("native staged source requires its typed object-copy receiver")
		}
		if selectedProjection {
			projection, ok := copyImport.runtime.(CurrentNativeSelectionBinding)
			if !ok {
				return nil, unsupportedCurrent("selected native CURRENT clone lacks its explicit projection receiver")
			}
			if err := projection.BindNativeSelection(i, i.tree.nodes[selected].occurrence); err != nil {
				return nil, err
			}
		}
		if receiver, ok := copyImport.runtime.(CurrentSourceControlsReceiver); ok && inline.playback != nil {
			if err := receiver.BindSourceControls(inline.playback); err != nil {
				return nil, err
			}
		}
		if binder, ok := copyImport.runtime.(CurrentNativeRuntimeCopyBinding); ok {
			if err := binder.BindNativeCopy(copyImport); err != nil {
				return nil, err
			}
		}
		if binder, ok := copyImport.runtime.(CurrentNativeParticleColliderBinding); ok {
			if err := binder.BindNativeParticleColliderProcess(CurrentNativeParticleColliderProcess{context: inline}); err != nil {
				return nil, err
			}
		}
	}
	objects := make(map[int]int)
	inline.objectCopies = objects
	geometrySlots := make(map[*currentGeometrySkinSlot]int)
	visiting := make(map[int]bool)
	var copyObject func(int, int) (int, error)
	var copyAV func(CurrentAVReference) (CurrentAVReference, error)
	copyAV = func(ref CurrentAVReference) (CurrentAVReference, error) {
		if ref.IsNull() {
			return CurrentAVReference{}, nil
		}
		tree, id, err := ref.Resolve()
		if err != nil {
			return CurrentAVReference{}, err
		}
		if tree != i.tree || tree.nodes[id].origin != i {
			return CurrentAVReference{}, errors.New("native owned AV is outside its source namespace")
		}
		next, err := copyObject(id, -1)
		if err != nil {
			return CurrentAVReference{}, err
		}
		return out.AVReference(next)
	}
	inline.directAVCopy = copyAV
	copyObject = func(oldID, parent int) (int, error) {
		if !i.tree.valid(oldID) || visiting[oldID] {
			return -1, errors.New("native CURRENT clone has an invalid/cyclic child")
		}
		if _, found := objects[oldID]; found {
			return -1, errors.New("native direct AV copy repeats physical identity")
		}
		old := i.tree.nodes[oldID]
		if old.origin != i || old.replaced || old.replacement != 0 || len(old.capturedLights) != 0 {
			return -1, unsupportedCurrent("native CURRENT AV %d requires its reached runtime copy operator", oldID)
		}
		if old.unitProperties != nil && !old.unitProperties.physical {
			return -1, unsupportedCurrent("native Unit property-list clone requires its qualified physical copy operator")
		}
		if old.record == nil {
			return -1, errors.New("native CURRENT clone has no typed AV")
		}
		if old.switchState != nil {
			if !i.physicalSource || old.effectSnapshot || old.effectLifetime == nil || !old.childStorageKnown ||
				(old.record.Type != "NiSwitchNode" && old.record.Type != "NiLODNode") {
				return -1, unsupportedCurrent("native Switch clone requires its physical SOURCE receiver")
			}
			if err := old.liveCurrentSwitch(); err != nil {
				return -1, err
			}
		}
		if old.shape != nil && old.skinSlot != nil {
			if previous, exists := geometrySlots[old.skinSlot]; exists {
				return -1, unsupportedCurrent("native Geometry clone aliases one physical slot through AV %d and %d", previous, oldID)
			}
			geometrySlots[old.skinSlot] = oldID
		}
		var node *plotCurrentAV
		if kind, effect := dynamicEffectKind(old.record.Type); effect {
			if old.effectIdentity.issuer == nil || old.effectIdentity.issuer != out.effects {
				return -1, unsupportedCurrent("native CURRENT effect #%d lacks real SOURCE construction", old.source)
			}
			node, err = out.effects.constructAV(kind)
			if err != nil {
				return -1, err
			}
		} else {
			node = newCurrentAV(out.constructionProfile())
			if old.record.Type == "NiCamera" {
				node.initCurrentCamera()
			}
			switch old.record.Type {
			case "NiBillboardNode":
				node.initCurrentBillboard()
			case "NiSwitchNode":
				node.initCurrentSwitch()
			case "NiLODNode":
				node.initCurrentLOD()
			}
		}
		initializeCurrentAVLifetime(node)
		node.effectLifetime.namespace = out
		if old.geometry != nil {
			if old.particle() {
				err = initializeCurrentParticleSystem(node)
			} else {
				err = initializeCurrentGeometryLifetime(node)
			}
			if err != nil {
				return -1, err
			}
			node.geometry.issuer, node.geometry.assets = old.geometry.issuer, old.geometry.assets
		}
		if i.tree.IsNode(oldID) && old.childStorageKnown {
			if err := initializeCurrentAVChildren(node, int(old.childCapacity), 1); err != nil {
				return -1, err
			}

			node.effectLinks, node.effectLinksObserved = currentEmptyNodeEffects, true
		}
		if old.record.Type == "NiParticleMeshes" {
			node.legacyMeshC4 = 1
		}
		fresh := *node
		*node = *old
		node.switchState, node.lod = fresh.switchState, fresh.lod
		node.legacyMeshC4 = fresh.legacyMeshC4
		node.legacyMeshTime, node.legacyMeshTimeKnown = fresh.legacyMeshTime, fresh.legacyMeshTimeKnown
		node.billboard = fresh.billboard
		node.origin, node.parent = copyImport, -1
		node.skin, node.skinSlot, node.shader, node.shape = nil, nil, nil, nil
		node.geometry, node.particleLifetime = fresh.geometry, fresh.particleLifetime
		node.geometryObserved = nil
		node.geometryProperties = fresh.geometryProperties
		node.controller = fresh.controller
		node.collision = fresh.collision
		node.local, node.flags, node.namePresent = fresh.local, fresh.flags, false
		node.nameOwner = currentNameOwner{manager: out.effects.currentNames()}

		clonedRecord := cloneAVRecord(old.record)
		node.record = clonedRecord
		if old.record.Name != "" {
			metadata := *clonedRecord
			metadata.Name = ""
			node.record = &metadata
		}
		node.world, node.bound, node.camera, node.texture = fresh.world, fresh.bound, fresh.camera, fresh.texture
		node.effectIdentity, node.effectExclusions = fresh.effectIdentity, nil
		node.effectEnabled, node.effectState = fresh.effectEnabled, fresh.effectState
		node.effectLinks, node.effectTargets, node.effectLinksObserved = fresh.effectLinks, nil, fresh.effectLinksObserved
		node.effectSnapshot = false
		node.effectLifetime, node.effectProvenance = fresh.effectLifetime, fresh.effectProvenance
		node.children, node.childCapacity, node.childGrow = fresh.children, fresh.childCapacity, fresh.childGrow
		node.childStorageKnown, node.childCount = fresh.childStorageKnown, 0
		node.unitProperties = nil
		node.extras = currentExtraList{}
		node.lightBinding = currentLightBinding{}
		node.rootSun = nil
		node.lights, node.localLights, node.hasLocalLights = CurrentLightsUnknown, CurrentLightsUnknown, false
		node.environment = currentEnvironmentScope{}
		if i.tree.IsNode(oldID) && !old.childStorageKnown {
			node.effectLifetime = nil
		}
		if !node.childStorageKnown {
			node.children = make([]int, len(old.children))
			for at := range node.children {
				node.children[at] = -1
			}
		}
		id := len(out.nodes)
		if typed != nil {
			node.occurrence = old.occurrence
			copyImport.occurrences[node.occurrence] = id
		} else {
			node.occurrence = len(copyImport.occurrences)
			copyImport.occurrences = append(copyImport.occurrences, id)
		}
		out.nodes = append(out.nodes, node)
		copyImport.records[node.source] = append(copyImport.records[node.source], id)
		objects[oldID] = id
		visiting[oldID] = true
		defer delete(visiting, oldID)
		if typed != nil {

			if selectedProjection && (old.particle() || old.legacyParticle()) {
				return -1, unsupportedCurrent("selected native mesh reaches %s at System constructor occurrence %d", old.record.Type, old.occurrence)
			}
			if err := typed.ConstructNativeObject(old.occurrence); err != nil {
				return -1, err
			}
		}

		if old.geometry != nil && old.geometry.data != nil {
			if err := setCurrentGeometryData(node, old.geometry.data, false); err != nil {
				return -1, err
			}
		}
		if typed != nil {
			if err := typed.CopyNativeGeometryBase(old.occurrence); err != nil {
				return -1, err
			}
		}

		name, present, err := inline.copyName(&node.nameOwner, old.nameOwner, old.namePresent)
		if name == old.record.Name {
			node.record = clonedRecord
		} else if name != node.record.Name {
			metadata := *clonedRecord
			metadata.Name = name
			node.record = &metadata
		}
		node.namePresent = present
		if err != nil {
			return -1, err
		}
		node.extras, err = old.extras.nativeClone(inline.registerExtra)
		if err != nil {
			return -1, err
		}
		if typed != nil {
			if err := typed.CopyNativeObjectNET(old.occurrence); err != nil {
				return -1, err
			}
		}
		if err := inline.copyOwner(int32(old.source), typed != nil && old.particle()); err != nil {
			return -1, err
		}

		node.flags, node.local = old.flags, old.local
		if old.unitProperties != nil {
			if err := cloneNativeAVProperties(old, node, copyImport, inline.copyProperty); err != nil {
				return -1, err
			}
		} else {
			for _, ref := range old.record.References {
				if ref.Value >= 0 && strings.HasPrefix(ref.Role, "property[") {
					if err := inline.copyLegacyProperty(ref.Value); err != nil {
						return -1, err
					}
				}
			}
		}

		if old.collision != nil {
			copied, err := inline.copyCollision(old.collision)
			if err != nil {
				return -1, err
			}
			if err := setNativeAVCollision(node, copied); err != nil {
				return -1, err
			}
		} else if old.effectLifetime != nil && !old.effectLifetime.collisionKnownNull {
			return -1, unsupportedCurrent("native AV copy lacks its physical collision owner")
		}
		node.effectEnabled, node.effectState = old.effectEnabled, old.effectState
		inline.copyLightMembers(int32(old.source))
		if old.texture != nil {
			if fresh.texture == nil {
				return -1, unsupportedCurrent("native texture effect lacks its actual constructor")
			}
			node.texture, err = old.texture.cloneNative(fresh.texture)
			if err != nil {
				return -1, err
			}
		}
		if old.camera != nil {
			if fresh.camera == nil {
				return -1, unsupportedCurrent("native Camera lacks its actual constructor")
			}
			world := rawPlotTransform(node.world)
			copyCurrentCameraMembers(fresh.camera, old.camera, &world, rawPlotTransform(old.world))
			node.world = cityTRS(&world)
		}
		if old.shape != nil {
			shape := old.currentShape()
			shape.currentShader, shape.currentShaderState = nil, nil
			node.shape = &shape
			node.skinSlot = &currentGeometrySkinSlot{constructed: 1}
		}
		if typed != nil {
			if err := typed.CopyNativeObjectMembers(old.occurrence, copyAV); err != nil {
				return -1, err
			}
		}

		for slot, child := range old.children {
			if child < 0 {
				continue
			}
			next, err := copyObject(child, id)
			if err != nil {
				return -1, err
			}
			if node.childStorageKnown {
				incoming, err := out.AVReference(next)
				if err != nil {
					return -1, err
				}
				previous, err := out.setCurrentAVChildAt(id, slot, incoming)
				if err != nil {
					return -1, err
				}
				if !previous.IsNull() {
					if err := previous.Release(); err != nil {
						return -1, err
					}
				}
			} else {
				node.children[slot] = next
				out.nodes[next].parent = id
				out.nodes[next].effectLifetime = nil
			}
		}
		if old.switchState != nil {

			node.switchState.flags, node.switchState.selected = old.switchState.flags, old.switchState.selected
			if old.record.Type == "NiLODNode" {
				if old.lod == nil {
					return -1, unsupportedCurrent("native NiLOD Data copy requires its physical receiver")
				}
				if old.lod.data != nil {
					data, err := old.lod.data.cloneNative(out.constructionProfile())
					if err != nil {
						return -1, err
					}
					if err := node.lod.setData(data); err != nil {
						return -1, err
					}
				}

			}
		}
		if old.record.Type == "NiBillboardNode" {

			if !old.billboard.modeKnown {
				return -1, unsupportedCurrent("native Billboard source D0 is unknown after base copy")
			}
			node.billboard.mode, node.billboard.modeKnown = old.billboard.mode, true

		}
		if typed == nil {
			owned, err := i.nativeOwnedAVs(oldID)
			if err != nil {
				return -1, err
			}
			for _, child := range owned {
				if _, err := copyObject(child, -1); err != nil {
					return -1, err
				}
			}
		}
		for len(node.children) > 0 && node.children[len(node.children)-1] < 0 {
			node.children = node.children[:len(node.children)-1]
		}
		return id, nil
	}
	root, err := copyObject(selected, -1)
	if err != nil {
		return nil, err
	}
	copyImport.root, out.root = root, root
	if typed == nil {
		copyImport.occurrences = nil
		copyImport.records = make(map[int][]int)
		for _, oldID := range i.occurrences {
			id, exists := objects[oldID]
			if !exists {
				continue
			}
			node := out.nodes[id]
			node.occurrence = len(copyImport.occurrences)
			copyImport.occurrences = append(copyImport.occurrences, id)
			copyImport.records[node.source] = append(copyImport.records[node.source], id)
		}
	} else if !selectedProjection {
		for occurrence, id := range copyImport.occurrences {
			if id >= 0 {
				continue
			}

			oldID := i.occurrences[occurrence]
			if oldID >= 0 && oldID < len(i.tree.nodes) {
				old := i.tree.nodes[oldID]
				if old != nil && old.origin == i && old.parent == -1 &&
					!old.effectSnapshot && !old.replaced && old.replacement == 0 {
					life := old.effectLifetime
					if life != nil && life.terminal && life.retired && life.references == 0 && life.phase == "retired" {
						continue
					}
				}
			}
			return nil, unsupportedCurrent("native CURRENT runtime clone requires complete occurrence transport")
		}
	}
	out.imports = append(out.imports, copyImport)
	if i.runtime != nil && typed == nil {
		copyImport.runtime, err = cloneRuntime(i.runtime, copyImport.World)
		if err != nil {
			return nil, err
		}
		if copyImport.runtime == nil {
			return nil, errors.New("native CURRENT clone factory returned no runtime")
		}
		if provider, ok := copyImport.runtime.(CurrentControlsProvider); ok && provider.CurrentControls() != nil {
			if copyImport.controls != nil && provider.CurrentControls() != copyImport.controls {
				return nil, unsupportedCurrent("native runtime must join the per-object controls bank")
			}
			copyImport.controls = provider.CurrentControls()
		}
		if binder, ok := copyImport.runtime.(CurrentNativeRuntimeCopyBinding); ok {
			if err := binder.BindNativeCopy(copyImport); err != nil {
				return nil, err
			}
		}
	}

	skinContext := newNativeSkinCopy(i, copyImport, objects)
	inline.skins = skinContext
	mapped := make(map[*plotCurrentAV]*plotCurrentAV, len(objects))
	for old, next := range objects {
		mapped[i.tree.nodes[old]] = out.nodes[next]
	}

	lookupAV := func(ref CurrentAVReference) (CurrentAVReference, bool, error) {
		if ref.IsNull() {
			return CurrentAVReference{}, false, nil
		}

		next, hit := mapped[ref.node]
		if !hit {
			return CurrentAVReference{}, false, nil
		}
		return CurrentAVReference{node: next}, true, nil
	}
	var processObject func(int) error
	processAV := func(ref CurrentAVReference) error {
		if ref.IsNull() {
			return nil
		}
		tree, id, err := ref.Resolve()
		if err != nil {
			return err
		}
		if tree != i.tree || tree.nodes[id].origin != i {
			return errors.New("native Process owned AV is outside source")
		}
		return processObject(id)
	}
	processObject = func(oldID int) error {
		if inline.processed[i.tree.nodes[oldID]] {
			return nil
		}
		next, found := objects[oldID]
		if !found {
			return errors.New("native Process lacks its completed AV copy")
		}
		old := i.tree.nodes[oldID]
		if err := inline.processAV(old); err != nil {
			return err
		}
		if err := skinContext.processOne(oldID); err != nil {
			return err
		}
		if err := cloneNativeGeometryShader(i.tree, out, oldID, next); err != nil {
			return err
		}
		if err := cloneCurrentNodeEffectMembers(i.tree, out, oldID, next, mapped); err != nil {
			return err
		}
		if typed != nil {
			if err := typed.ProcessNativeObjectMembers(old.occurrence, processAV, lookupAV); err != nil {
				return err
			}
		}
		for _, child := range old.children {
			if child >= 0 {
				if err := processObject(child); err != nil {
					return err
				}
			}
		}
		if typed == nil {
			owned, err := i.nativeOwnedAVs(oldID)
			if err != nil {
				return err
			}
			for _, child := range owned {
				if err := processObject(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := processObject(selected); err != nil {
		return nil, err
	}
	skinContext.finish()
	if typed != nil {
		if err := typed.FinishNativeObjects(); err != nil {
			return nil, err
		}
	}
	return copyImport, nil
}

func cloneNativeInline(source *InlinePlayback, owners map[int32]bool, lights map[int32]*currentLightController) (*InlinePlayback, error) {
	if source == nil {
		return nil, nil
	}
	if source.source == nil || !source.source.stateOnly && source.source.rig != nil {
		return nil, unsupportedCurrent("native CURRENT clone requires the neutral inline state owner")
	}
	copy := source.CloneState()
	rig := *source.source
	rig.channels = nil
	rig.materials = make(map[int32]*InlineMaterial)
	for owner, material := range source.source.materials {
		if owners[owner] {
			rig.materials[owner] = material
		}
	}
	rig.textures = make(map[int32]*InlineTexture)
	for owner, texture := range source.source.textures {
		if owners[owner] {
			rig.textures[owner] = texture
		}
	}
	copy.source, copy.states = &rig, nil

	copy.lookAts = nil
	copy.transforms = nil
	copy.legacyLookAts = nil
	copy.textureControllers = nil
	copy.namedModifiers = nil
	copy.namedModifierPostLinkNext, copy.namedModifierPostLinkIssue = 0, nil
	copy.morphs, copy.morphData = nil, nil
	for index, channel := range source.source.channels {
		owner := channel.property
		if channel.node >= 0 {
			owner = int32(channel.node)
		}
		if !owners[owner] {
			continue
		}
		if channel.legacyLookAt != nil {
			return nil, unsupportedCurrent("native CURRENT legacy LookAt copy requires its typed pointer remap and retained member copy")
		}
		if channel.transformInput != nil {
			return nil, unsupportedCurrent("native CURRENT Transform input copy requires its typed constructor and retained member copy")
		}
		if channel.modifierActive != nil {
			return nil, unsupportedCurrent("native CURRENT ModifierActive copy requires its typed controller and cached Modifier remap")
		}
		if channel.morphInput != nil || channel.physicalController != nil &&
			(channel.physicalController.morph != nil || channel.physicalController.life.kind == "NiGeomMorpherController") {
			return nil, unsupportedCurrent("native CURRENT Morph Copy requires its physical controller receiver")
		}
		if channel.lookAtInput != nil {
			return nil, unsupportedCurrent("native CURRENT LookAt copy requires its typed constructor and target remap")
		}
		rig.channels = append(rig.channels, channel)
		state := source.states[index]
		state.scaled = -math.MaxFloat32
		copy.states = append(copy.states, state)
	}
	if err := copy.cloneNativeBools(source); err != nil {
		return nil, err
	}
	if err := copy.cloneNativePoints(source, lights); err != nil {
		return nil, err
	}
	if err := copy.cloneNativeFloats(source, lights); err != nil {
		return nil, err
	}
	for node := range copy.nodes {
		if !owners[int32(node)] {
			delete(copy.nodes, node)
		}
	}
	for property := range copy.Pose.materials {
		if !owners[property] {
			delete(copy.Pose.materials, property)
			delete(copy.materialRevisions, property)
		} else {
			if _, exists := copy.materialRevisions[property]; !exists {
				return nil, errors.New("native CURRENT material clone lacks its source counter")
			}

			copy.materialRevisions[property] = 1
		}
	}
	for property, value := range copy.Pose.textures {
		if !owners[property] {
			delete(copy.Pose.textures, property)
		} else {
			if err := cloneNativeTexturingHeader(value, source.Pose.textures[property]); err != nil {
				return nil, err
			}
			if err := cloneNativeCurrentTextureProperty(value); err != nil {
				return nil, err
			}
		}
	}
	if err := copy.cloneNativeTextureControllers(source); err != nil {
		return nil, err
	}
	return copy, nil
}

func (dst *CurrentTree) AdoptCurrent(source *CurrentImport) (*CurrentImport, error) {
	return dst.adoptCurrent(source, true)
}

func (dst *CurrentTree) AdoptCurrentOwned(source *CurrentImport) (*CurrentImport, error) {
	return dst.adoptCurrent(source, false)
}

func (dst *CurrentTree) adoptCurrent(source *CurrentImport, publishRoot bool) (*CurrentImport, error) {
	if dst == nil || source == nil || source.tree == nil || source.tree == dst {
		return nil, errors.New("invalid CURRENT transfer owner")
	}
	old := source.tree
	if dst.shadowMaterialPending != nil || old.shadowMaterialPending != nil {
		return nil, unsupportedCurrent("CURRENT transfer must finish the pending Unit shadow material call")
	}
	if len(old.imports) != 1 || old.imports[0] != source || !old.valid(old.root) ||
		!old.valid(source.root) || old.nodes[old.root].parent != -1 || source.actor != nil || len(old.actors) != 0 || len(old.attachments) != 0 {
		return nil, unsupportedCurrent("CURRENT transfer requires one complete detached import owner")
	}

	root := source.root
	seen := make(map[int]bool)
	for old.nodes[root].parent >= 0 {
		if seen[root] {
			return nil, errors.New("CURRENT transfer has a cyclic wrapper")
		}
		seen[root] = true
		root = old.nodes[root].parent
		if !old.valid(root) || !old.generatedTransferNode(root) {
			return nil, unsupportedCurrent("CURRENT transfer requires its actual generated wrapper")
		}
	}
	if root != old.root {
		return nil, unsupportedCurrent("CURRENT transfer root is outside its import owner")
	}
	if dst.effects != nil && old.effects != nil && dst.effects != old.effects {
		return nil, errors.New("CURRENT transfer mixes DynamicEffect process issuers")
	}

	if dst.graphicsRandom != old.graphicsRandom {
		if dst.graphicsRandom != nil || old.graphicsRandom == nil || len(dst.imports) != 0 {
			return nil, unsupportedCurrent("CURRENT transfer mixes graphics RNG capabilities")
		}
	}

	if dst.pathBankProcess != old.pathBankProcess {
		if dst.pathBankProcess != nil || old.pathBankProcess == nil || len(dst.imports) != 0 {
			return nil, unsupportedCurrent("CURRENT transfer mixes Path banking process owners")
		}
	}
	for handle, state := range old.skins {
		if existing := dst.skins[handle]; existing != nil && existing != state {
			return nil, unsupportedCurrent("CURRENT transfer mixes independent snapshots of one Skin identity")
		}
	}
	if err := dst.checkAdoptCurrentShaders(old); err != nil {
		return nil, err
	}

	if source.controls != nil {
		for _, input := range source.controls.lookAts {
			if input == nil || !input.bound || input.target < -1 || input.target >= 0 && !old.valid(input.target) {
				return nil, errors.New("CURRENT transfer has an invalid retained LookAt target")
			}
		}
	}
	for _, node := range old.nodes {
		if node == nil || node.origin != source && !isGeneratedTransferNode(node) || node.replacement != 0 {
			return nil, unsupportedCurrent("CURRENT transfer contains an unrelated/retired AV")
		}
		if node.effectIdentity.issuer != nil && node.effectIdentity.issuer != old.effects {
			return nil, errors.New("CURRENT transfer has a foreign effect identity")
		}
		if node.parent >= 0 && !old.valid(node.parent) {
			return nil, errors.New("CURRENT transfer has an invalid parent")
		}
		for _, child := range node.children {
			if child >= 0 && !old.valid(child) {
				return nil, errors.New("CURRENT transfer has an invalid child")
			}
		}
		for _, target := range node.effectExclusions {
			if target < 0 || target >= len(old.nodes) {
				return nil, errors.New("CURRENT transfer has an invalid effect exclusion")
			}
		}
		for _, links := range [][]CurrentEffectReference{node.effectLinks.references(), node.lightBinding.objects, node.lightBinding.projectedLights, node.lightBinding.projected} {
			for _, ref := range links {
				if err := old.checkAdoptEffectReference(ref); err != nil {
					return nil, err
				}
			}
		}
		for _, target := range node.effectTargets {
			if target == nil || !node.effectSnapshot && (target.replaced || target.record == nil) {
				return nil, errors.New("CURRENT transfer has an invalid reverse effect target")
			}
		}
		if !node.lightBinding.fogMap.IsNull() {
			if err := old.checkAdoptEffectReference(node.lightBinding.fogMap); err != nil {
				return nil, err
			}
		}
		if node.environment.known && node.environment.effect.node != nil {
			if err := old.checkAdoptEffectReference(node.environment.effect); err != nil {
				return nil, err
			}
		}
	}

	if dst.graphicsRandom == nil {
		dst.graphicsRandom = old.graphicsRandom
	}
	if dst.pathBankProcess == nil {
		dst.pathBankProcess = old.pathBankProcess
	}
	base := len(dst.nodes)
	for _, node := range old.nodes {
		if node.effectLifetime != nil {
			node.effectLifetime.namespace = dst
		}
		if node.parent >= 0 {
			node.parent += base
		}
		for slot, child := range node.children {
			if child >= 0 {
				node.children[slot] += base
			}
		}
		for index := range node.effectExclusions {
			node.effectExclusions[index] += base
		}

	}

	if source.controls != nil {
		for _, input := range source.controls.lookAts {
			if input.target >= 0 {
				input.target += base
			}
		}
	}
	for occurrence, object := range source.occurrences {
		if object >= 0 {
			source.occurrences[occurrence] += base
		}
	}
	for _, objects := range source.records {
		for index := range objects {
			objects[index] += base
		}
	}
	source.root += base
	source.tree = dst
	dst.nodes = append(dst.nodes, old.nodes...)
	dst.imports = append(dst.imports, source)
	if publishRoot && dst.root < 0 {
		dst.root = old.root + base
	}
	if dst.effects == nil {
		dst.effects = old.effects
	}
	if len(old.skins) != 0 {
		if dst.skins == nil {
			dst.skins = make(map[*CurrentSkinInstance]*currentSkinState)
		}
		for handle, state := range old.skins {
			dst.skins[handle] = state
		}
	}
	dst.adoptCurrentShaders(old)
	old.skins = nil
	old.nodes, old.imports, old.root = nil, nil, -1
	return source, nil
}

func (s *CurrentTree) generatedTransferNode(id int) bool {
	return s.valid(id) && isGeneratedTransferNode(s.nodes[id])
}

func isGeneratedTransferNode(node *plotCurrentAV) bool {
	return node != nil && node.origin == nil && node.record != nil && node.record.Type == "NiNode" &&
		node.shape == nil && node.skin == nil && node.switchState == nil && node.texture == nil &&
		node.effectIdentity.issuer == nil && !node.replaced && node.replacement == 0
}
