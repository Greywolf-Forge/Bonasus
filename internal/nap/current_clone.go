// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"maps"
	"slices"
)

type CurrentSkinPartitionSnapshot func(CurrentSkinPartitionReference) CurrentSkinPartitionReference

type CurrentRuntimeSnapshotFactory func(CurrentRuntime, CurrentWorld, CurrentSkinPartitionSnapshot, CurrentAVSnapshot) (CurrentRuntime, error)

func (s *CurrentTree) Clone(clock *InlineTimeCache, runtime CurrentRuntimeSnapshotFactory) (*CurrentTree, error) {
	return s.cloneCurrent(clock, runtime, nil)
}

func (s *CurrentTree) cloneCurrent(clock *InlineTimeCache, runtime CurrentRuntimeSnapshotFactory, capture func(*currentCloneLineage)) (*CurrentTree, error) {
	if s == nil {
		return nil, errors.New("cannot clone a nil CURRENT tree")
	}
	out := &CurrentTree{observation: true, root: s.root, owner: s.owner, ownerSet: s.ownerSet, clock: clock, effects: s.effects, graphicsRandom: s.graphicsRandom, pathBankProcess: s.pathBankProcess, attachments: slices.Clone(s.attachments)}
	out.snapshotCurrentShaders(s)
	geometryData := make(map[*CurrentGeometryData]*CurrentGeometryData)
	rangeLOD := make(map[*currentRangeLODData]*currentRangeLODData)
	collisions := make(map[*currentCollisionData]*currentCollisionData)
	generatedProperties := make(map[*currentGeneratedProperty]*currentGeneratedProperty)
	extraMemo := make(map[*CurrentExtraData]*CurrentExtraData)
	animation := newCurrentAnimationSnapshot()
	sink := s.cloneLineageSink
	if capture != nil || sink != nil {
		animation.actorGraphs = make(map[*CurrentActor]*currentActorGraphCopy)
	}
	animation.extras = extraMemo
	textures := new(currentSourceTextureMemo)
	propertyObservations := &currentPropertyObservationMemo{textures: textures}
	xyz := animation.xyz
	origins := make(map[*CurrentImport]*CurrentImport, len(s.imports))
	for _, source := range s.imports {
		copy := *source
		copy.tree, copy.runtime, copy.actor, copy.managed = out, nil, nil, nil
		copy.controls = nil
		copy.sourceRoot = nil
		copy.sourceTextures = nil
		copy.effectNameIssues = nil
		copy.controllerIssues = maps.Clone(source.controllerIssues)
		copy.skinRecords = maps.Clone(source.skinRecords)
		copy.cloneUnitAlphas(source)
		copy.cloneCurrentLights(source)
		copy.occurrences = slices.Clone(source.occurrences)
		copy.records = make(map[int][]int, len(source.records))
		for record, ids := range source.records {
			copy.records[record] = slices.Clone(ids)
		}
		origins[source] = &copy
		out.imports = append(out.imports, &copy)
	}
	var skinPayloads currentSkinSnapshot
	if err := out.snapshotSkins(s, origins, &skinPayloads); err != nil {
		return nil, err
	}
	animation.skins = out.skins
	out.nodes = make([]*plotCurrentAV, len(s.nodes))

	for id, source := range s.nodes {
		if source == nil {
			continue
		}
		if source.collision == nil && source.effectLifetime != nil && !source.effectLifetime.collisionKnownNull {
			return nil, unsupportedCurrent("CURRENT snapshot cannot turn unqualified AV+A8 into NULL")
		}
		copy := *source
		copy.origin = origins[source.origin]
		if source.drawOrigin != nil {
			var found bool
			copy.drawOrigin, found = origins[source.drawOrigin]
			if !found {
				return nil, errors.New("CURRENT contour draw association has a foreign import")
			}
		}
		copy.effectSnapshot, copy.effectLifetime = true, nil
		copy.nameOwner = currentNameOwner{}
		copy.collision = nil
		out.nodes[id], animation.avs[source] = &copy, &copy
	}
	var managerHeads []*currentActorManager
	seenControllers := make(map[*currentTimeController]bool)
	for _, node := range s.nodes {
		if node == nil {
			continue
		}
		for c := node.controller; c != nil && !seenControllers[c]; c = c.next {
			seenControllers[c] = true
			if c.manager != nil {
				managerHeads = append(managerHeads, c.manager)
			}
		}
	}
	animation.prepareActorTracks(s.actors, managerHeads...)
	for id, source := range s.nodes {
		if source == nil {
			continue
		}
		copy := out.nodes[id]
		collision, err := source.collision.snapshot(collisions, animation.avs)
		if err != nil {
			return nil, err
		}
		copy.collision = collision
		copy.controller = animation.controller(source.controller)
		if _, known := currentConstructorNullGeometryEffectState(source); known {

			copy.lightBinding.observed, copy.environment.known = true, true
		}
		copy.geometryObserved = nil
		if source.legacyParticle() {
			data, _ := s.GeometryData(id)
			copy.geometryObserved = cloneCurrentGeometry(data, geometryData)
		}
		copy.geometry = nil
		copy.geometryProperties = nil

		copy.children = slices.Clone(source.children)
		copy.effectExclusions = slices.Clone(source.effectExclusions)
		copy.capturedLights = slices.Clone(source.capturedLights)
		copy.lightBinding.captures = slices.Clone(source.lightBinding.captures)
		copy.extras = source.extras.snapshot(extraMemo)

		fogObserved := false
		if source.shape != nil {
			view := RestShape{currentFog: currentFogPropertyBindingOf(source)}
			_, _, fogErr := view.CurrentFogProperty()
			fogObserved = fogErr == nil
		}
		copy.unitProperties, err = source.unitProperties.snapshot(origins, generatedProperties, propertyObservations, animation)
		if err != nil {
			return nil, err
		}
		if source.shape != nil && copy.unitProperties != nil {
			copy.unitProperties.fogObserved = fogObserved
		}
		if source.texture != nil {
			copy.texture, err = source.texture.snapshot(textures)
			if err != nil {
				return nil, err
			}
		}
		if source.camera != nil {
			value := *source.camera
			copy.camera = &value
		}
		if source.switchState != nil {
			v := *source.switchState
			v.stamps = slices.Clone(v.stamps)
			copy.switchState = &v
		}
		if source.lod != nil {
			v := *source.lod
			v.data = source.lod.data.snapshot(rangeLOD)
			v.dataRetainPending = false
			copy.lod = &v
		}
		if source.shape != nil {
			v := source.currentShape()

			v.currentFog = currentFogPropertyBindingOf(copy)
			v.currentShaderState = out.shaders[copy.shader]
			v.currentData = cloneCurrentGeometry(v.currentData, geometryData)
			if v.currentData != nil {
				v.Data = v.currentData.drawData()
			}

			if source.replaced && v.currentData == nil {
				v.Data.Vertices = slices.Clone(v.Data.Vertices)
			}
			copy.shape = &v
		}
		if request := s.plotCloneRequest; request != nil && request.enabled && request.plotSourceDraw {

			copy.plotSourceDraw = nil
			if copy.shape != nil || copy.particle() || copy.legacyParticle() {
				copy.plotSourceDraw = capturePlotSourceGeometryPublication(s, out, id, source, copy, request.plotSourceDrawErr)
			}
		}
	}
	if err := out.snapshotEffectReferences(s, textures); err != nil {
		return nil, err
	}
	snapshotPartition := CurrentSkinPartitionSnapshot(func(ref CurrentSkinPartitionReference) CurrentSkinPartitionReference {
		return CurrentSkinPartitionReference{state: skinPayloads.partition(ref.state)}
	})
	snapshotAV := CurrentAVSnapshot{snapshot: animation}
	for _, source := range s.imports {
		copy := origins[source]
		if source.runtime != nil {
			if runtime == nil {
				return nil, errors.New("CURRENT clone lacks its typed runtime factory")
			}
			var err error
			copy.runtime, err = runtime(source.runtime, copy.World, snapshotPartition, snapshotAV)
			if err != nil {
				return nil, err
			}
			if copy.runtime == nil {
				return nil, errors.New("CURRENT clone factory returned no runtime")
			}
			if suffix, ok := copy.runtime.(CurrentRuntimeKeyDataSnapshot); ok {
				if err := suffix.SnapshotCurrentKeyData(source.runtime, &animation.keyData); err != nil {
					return nil, err
				}
			}
			if provider, ok := copy.runtime.(CurrentControlsProvider); ok {
				copy.controls = provider.CurrentControls()
				copy.controls.snapshotControllerChannels(source.controls, animation)
			}
			if err := copy.controls.shareCurrentXYZSnapshot(source.controls, xyz); err != nil {
				return nil, err
			}
		} else {
			copy.controls = source.controls.cloneStateWithAnimation(animation)
		}
		copy.controls.cloneCurrentTextureAVTargets(source.controls, origins)
		copy.snapshotPhysicalLightControllers(source, animation)
	}
	if err := out.snapshotCurrentPropertySources(textures); err != nil {
		return nil, err
	}
	for _, source := range s.actors {
		copy := *source
		copy.cloneActorLifecycle(source, origins, animation)
		out.actors = append(out.actors, &copy)
	}
	animation.completeAuthoredGraphs(origins)

	for old, next := range animation.controllers {
		if old.named.cached == nil {
			continue
		}
		next.named.cached = nil
		for from, to := range origins {
			owner, ok := from.runtime.(CurrentParticleModifierLookup)
			if !ok || owner != old.named.cached.owner {
				continue
			}
			copied, ok := to.runtime.(CurrentParticleModifierLookup)
			if !ok {
				return nil, errors.New("snapshot named Modifier cache lacks its copied runtime")
			}
			next.named.cached = &currentParticleModifierRef{owner: copied, record: old.named.cached.record}
			break
		}
		if next.named.cached == nil {
			return nil, errors.New("snapshot named Modifier cache is outside copied runtime namespaces")
		}
	}

	if animation.issue != nil {
		return nil, animation.issue
	}
	for source := range animation.sequences {
		if !animation.sequenceGraphs[source] {
			return nil, unsupportedCurrent("physical sequence snapshot lacks its reachable Actor execution graph")
		}
	}
	for source := range animation.managers {
		if !animation.managerGraphs[source] {
			return nil, unsupportedCurrent("physical manager snapshot lacks its reachable Actor execution graph")
		}
	}

	for old, copy := range animation.controllers {
		rebaseSnapshotMaterialTarget(old, copy, s, out, origins)
		rebaseSnapshotMultiTargets(old.multi, copy.multi, s, out)
		if old.target != nil {
			copy.target = nil
			for id, node := range s.nodes {
				if node == old.target {
					copy.target = out.nodes[id]
					break
				}
			}
		}
	}
	s.recordPublicationClone(out)
	if capture != nil || sink != nil {
		lineage := &currentCloneLineage{source: s, tree: out, origins: origins, animation: animation}
		if capture != nil {
			capture(lineage)
		}
		if sink != nil {
			sink(lineage)
		}
	}
	return out, nil
}

func (s *CurrentTree) Imports() []*CurrentImport { return slices.Clone(s.imports) }

func (s *CurrentTree) ImportAt(index int) (*CurrentImport, bool) {
	if s == nil || index < 0 || index >= len(s.imports) {
		return nil, false
	}
	return s.imports[index], true
}
