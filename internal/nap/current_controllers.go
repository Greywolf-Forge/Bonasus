// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func currentControllerChain(records []NIFRecordRange, owner int) ([]int32, error) {
	return currentControllerChainForImport(records, owner, false)
}

func currentControllerChainForImport(records []NIFRecordRange, owner int, physicalSource bool) ([]int32, error) {
	if owner < 0 || owner >= len(records) {
		return nil, errors.New("CURRENT controller owner outside source")
	}
	var ids []int32
	seen := make(map[int32]bool)
	for id := recordLink(records[owner], "controller"); id >= 0; id = recordLink(records[id], "next") {
		if int(id) >= len(records) || seen[id] {
			return nil, errors.New("invalid CURRENT physical controller chain")
		}
		seen[id] = true
		r := records[id]
		for _, role := range []string{"interpolator", "controller-data", "target"} {
			if ref := recordLink(r, role); ref >= 0 && int(ref) >= len(records) {
				return nil, fmt.Errorf("CURRENT controller %d has invalid %s", id, role)
			}
		}
		if c := currentControllerClock(&r); c != nil {

			validTarget := c.Target == int32(owner) || isCurrentParticleSystemControllerKind(r.Type) ||
				r.Type == "NiMultiTargetTransformController" && c.Target == -1

			if !validTarget && physicalSource &&
				c.Target >= -1 && c.Target < int32(len(records)) && c.Interpolator == -1 && currentNullController(&r) {
				for _, ref := range r.References {
					if ref.Role == "interpolator" {
						validTarget = ref.Value == -1
						break
					}
				}
			}
			if !validTarget || c.Interpolator >= int32(len(records)) {
				target := "outside record table"
				if c.Target >= 0 && int(c.Target) < len(records) {
					target = records[c.Target].Type
				} else if c.Target == -1 {
					target = "NULL"
				}
				return nil, fmt.Errorf("CURRENT controller %d has invalid owner or input (%s, owner #%d %s, target #%d %s, interpolator #%d)", id, r.Type, owner, records[owner].Type, c.Target, target, c.Interpolator)
			}
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func currentControllerClock(r *NIFRecordRange) *KFController {
	if r.TextureMotion != nil {
		return &r.TextureMotion.KFController
	}
	return r.Clock
}

func prepareCurrentInline(rig *Rig, streams ...*currentSourceStream) (*InlinePlayback, map[int32]error, error) {
	return prepareCurrentInlineVisit(rig, func(visit func(int32, int) error) error { return visitInlineOwners(rig.geometry.Walk, visit) }, streams...)
}

func prepareCurrentInlineVisit(rig *Rig, visitOwners func(func(int32, int) error) error, streams ...*currentSourceStream) (*InlinePlayback, map[int32]error, error) {
	src := &InlineRig{rig: rig, stateOnly: true, materials: make(map[int32]*InlineMaterial), textures: make(map[int32]*InlineTexture)}
	issues := make(map[int32]error)
	records := rig.geometry.Walk.Records
	var owners []int32
	chains := make(map[int32][]int32)
	if err := visitOwners(func(id int32, _ int) error {
		if _, found := chains[id]; found {
			return nil
		}
		ids, err := currentControllerChainForImport(records, int(id), len(streams) > 0 && streams[0] != nil && !streams[0].closed)
		if err != nil {
			return err
		}
		chains[id] = ids
		owners = append(owners, id)
		return nil
	}); err != nil {
		return nil, nil, err
	}

	for _, sh := range rig.shapes {
		if sh.Material != nil {
			src.materials[sh.materialID] = &InlineMaterial{id: sh.materialID, initial: sh.Material}
		}
		if sh.Texturing != nil {
			src.textures[sh.texturingID] = &InlineTexture{id: sh.texturingID, initial: sh.Texturing}
		}
	}
	var physicalSource *currentSourceStream
	if len(streams) > 0 {
		physicalSource = streams[0]
	}
	var legacyTransforms *currentLegacyTransformLink
	var legacyTransformIssue error
	if physicalSource == nil {
		legacyTransforms, legacyTransformIssue = currentInlineLegacyTransformLink(records)
	}
	modernData := make(map[int32]*currentTransformDataSource)
	for _, owner := range owners {
		r := records[owner]
		if r.Type == "NiMaterialProperty" && src.materials[owner] == nil || r.Type == "NiTexturingProperty" && src.textures[owner] == nil {
			property, err := DecodeNIFPropertyRaw(rig.sourceData, rig.geometry.Header, r)
			if err != nil {
				return nil, nil, err
			}
			if property.Material != nil {
				src.materials[owner] = &InlineMaterial{id: owner, initial: property.Material}
			}
			if property.Texturing != nil {
				src.textures[owner] = &InlineTexture{id: owner, initial: property.Texturing}
			}
		}
		for _, id := range chains[owner] {
			record := &records[id]
			c := currentControllerClock(record)
			if record.Type == "NiControllerManager" && physicalSource != nil {
				ctrl := physicalSource.records[id].controller
				if ctrl == nil || ctrl.manager == nil || ctrl.manager.physical != ctrl || !ctrl.loaded || ctrl.life.terminal {
					return nil, nil, unsupportedCurrent("CURRENT manager requires its loaded physical controller")
				}
				continue
			}
			if record.Type == "NiBoneLODController" && physicalSource != nil {

				ctrl := physicalSource.records[id].controller
				if ctrl == nil || ctrl.boneLOD == nil || !ctrl.loaded || ctrl.life.terminal {
					return nil, nil, unsupportedCurrent("CURRENT BoneLOD requires its loaded physical controller")
				}
				continue
			}
			if isCurrentTextureController(record) {
				ch, err := bindCurrentTextureController(records, owner, id)
				if err != nil {
					var pending *UnsupportedCurrent
					if !errors.As(err, &pending) {
						return nil, nil, err
					}
					issues[id] = err
				} else {
					src.channels = append(src.channels, ch)
				}
				continue
			}
			if record.Type == "NiLookAtController" {
				ch, err := bindCurrentLegacyLookAt(records, owner, id)
				if err != nil {
					var pending *UnsupportedCurrent
					if !errors.As(err, &pending) {
						return nil, nil, err
					}
					issues[id] = err
				} else {
					src.channels = append(src.channels, ch)
				}
				continue
			}
			if record.Type == "NiPathController" && physicalSource != nil {
				ch, err := physicalSource.prepareLegacyPathChannel(records, owner, id)
				if err != nil {
					var pending *UnsupportedCurrent
					if !errors.As(err, &pending) {
						return nil, nil, err
					}
					issues[id] = err
				} else {
					src.channels = append(src.channels, ch)
				}
				continue
			}
			if isCurrentLegacyTransform(record) {
				var ch inlineChannel
				var err error
				if physicalSource != nil {
					ch, err = physicalSource.prepareLegacyTransformChannel(records, owner, id)
				} else {
					ch, err = bindCurrentLegacyTransform(records, owner, id, legacyTransforms)
				}
				if legacyTransformIssue != nil {
					err = legacyTransformIssue
				}
				if err != nil {
					var pending *UnsupportedCurrent
					if !errors.As(err, &pending) {
						return nil, nil, err
					}
					issues[id] = err
				} else {
					src.channels = append(src.channels, ch)
				}
				continue
			}
			if record.Type == "NiGeomMorpherController" {
				ch, err := bindCurrentInlineMorph(records, owner, id)
				if err != nil {
					var pending *UnsupportedCurrent
					if !errors.As(err, &pending) {
						return nil, nil, err
					}
					issues[id] = err
				} else {
					src.channels = append(src.channels, ch)
				}
				continue
			}
			if recordLink(*record, "controller-data") >= 0 && record.Type != "NiVisController" && !isCurrentLegacyMaterialColor(record) && !isCurrentLegacyAlpha(record) &&
				(physicalSource == nil || !isCurrentLegacyNamedBoolSource(physicalSource.version, record.Type)) {
				issues[id] = unsupportedCurrent("CURRENT controller #%d %s requires its legacy data operator", id, record.Type)
				continue
			}
			if record.Type == "NiFloatExtraDataController" {
				if c == nil || len(streams) == 0 || streams[0] == nil || streams[0].records[id].controller == nil {
					issues[id] = unsupportedCurrent("CURRENT FloatExtra requires its physical SOURCE controller")
				} else {
					src.channels = append(src.channels, inlineChannel{controller: id, node: int(owner), property: -1, clock: *c})
				}
				continue
			}
			if record.Type == "NiPSysModifierActiveCtlr" {
				ch, err := bindCurrentModifierActive(records, id)
				if err != nil {
					return nil, nil, err
				}
				src.channels = append(src.channels, ch)
				continue
			}
			if record.Type == "NiVisController" {
				var ch inlineChannel
				var err error
				if physicalSource != nil && isCurrentLegacyVisSourceVersion(physicalSource.version) {
					ch, err = physicalSource.prepareLegacyVisChannel(records, owner, id)
				} else {
					ch, err = bindCurrentVisibility(records, owner, id)
				}
				if err != nil {
					var pending *UnsupportedCurrent
					if !errors.As(err, &pending) {
						return nil, nil, err
					}
					issues[id] = err
				} else {
					src.channels = append(src.channels, ch)
				}
				continue
			}
			if isCurrentLegacyAlpha(record) {
				var ch inlineChannel
				var err error
				if physicalSource != nil {
					ch, err = physicalSource.prepareLegacyAlphaChannel(records, owner, id)
				} else {
					ch, err = bindCurrentLegacyAlpha(records, owner, id)
				}
				if err != nil {
					var pending *UnsupportedCurrent
					if !errors.As(err, &pending) {
						return nil, nil, err
					}
					issues[id] = err
				} else {
					src.channels = append(src.channels, ch)
				}
				continue
			}
			if isCurrentLegacyMaterialColor(record) {
				var ch inlineChannel
				var err error
				if physicalSource != nil {
					ch, err = physicalSource.prepareLegacyMaterialColorChannel(records, owner, id)
				} else {
					ch, err = bindCurrentLegacyMaterialColor(records, owner, id)
				}
				if err != nil {
					var pending *UnsupportedCurrent
					if !errors.As(err, &pending) {
						return nil, nil, err
					}
					issues[id] = err
				} else {
					src.channels = append(src.channels, ch)
				}
				continue
			}
			if currentNullController(record) || currentManagedBlend(records, c) {
				continue
			}
			if c == nil || c.Flags&0x20 != 0 {
				issues[id] = unsupportedCurrent("CURRENT controller #%d %s requires its input producer", id, record.Type)
				continue
			}
			switch record.Type {
			case "NiTransformController", "NiAlphaController", "NiMaterialColorController", "NiTextureTransformController":
			default:
				issues[id] = unsupportedCurrent("CURRENT controller #%d %s requires its typed operator", id, record.Type)
				continue
			}
			if record.Type == "NiTransformController" && records[c.Interpolator].Type == "NiPathInterpolator" && physicalSource != nil {

				controller := physicalSource.records[id].controller
				input := physicalSource.records[c.Interpolator].interpolator
				if controller == nil || !controller.loaded || controller.life.terminal || input == nil || input.path == nil || !input.loaded {
					issues[id] = unsupportedCurrent("CURRENT Path channel lacks its physical SOURCE factory receivers")
				} else {
					src.channels = append(src.channels, inlineChannel{physicalPath: true, physicalTransformTarget: true, controller: id, node: int(owner), property: -1, clock: *c})
				}
				continue
			}
			if record.Type == "NiTransformController" && records[c.Interpolator].Type == "NiBSplineCompTransformInterpolator" && physicalSource != nil {

				controller := physicalSource.records[id].controller
				input := physicalSource.records[c.Interpolator].interpolator
				if controller == nil || controller.record != int(id) || !controller.loaded || controller.life.terminal ||
					controller.life.snapshot || controller.life.kind != "NiTransformController" || controller.input != input ||
					input == nil || input.record != int(c.Interpolator) || !input.loaded || input.life.terminal ||
					input.life.snapshot || input.life.kind != "NiBSplineCompTransformInterpolator" || input.compact == nil {
					issues[id] = unsupportedCurrent("CURRENT compact Transform channel lacks its physical SOURCE factory receivers")
				} else {
					src.channels = append(src.channels, inlineChannel{physicalTransformTarget: true, controller: id, node: int(owner), property: -1, clock: *c})
				}
				continue
			}
			if why := currentInlineVariant(record, &records[c.Interpolator]); why != "" {
				issues[id] = unsupportedCurrent("CURRENT controller #%d: %s", id, why)
				continue
			}
			var ch inlineChannel
			var err error
			if record.Type == "NiTransformController" && records[c.Interpolator].Type == "NiTransformInterpolator" {
				input := records[c.Interpolator].TransformInterpolator
				if input != nil && input.Data >= 0 && (legacyTransforms != nil || legacyTransformIssue != nil) {

					err = unsupportedCurrent("CURRENT serialized Transform requires its shared legacy Load/Link Data owner")
				} else {
					ch, err = bindCurrentModernTransform(records, owner, id, rig.geometry.Header.VersionCode, modernData)
				}
			} else {
				ch, err = bindInline(records, owner, id)
			}
			if err != nil {
				var pending *UnsupportedCurrent
				if !errors.As(err, &pending) {
					return nil, nil, err
				}

				issues[id] = err
				continue
			}
			src.channels = append(src.channels, ch)
		}
	}
	if len(streams) > 0 && streams[0] != nil {
		p, err := streams[0].instanceControls(src)
		return p, issues, err
	}
	return src.Instance(), issues, nil
}

func currentInlineVariant(controller, input *NIFRecordRange) string {
	switch controller.Type {
	case "NiMaterialColorController":
		if input.Type != "NiPoint3Interpolator" {
			return "material color input requires its typed sampler"
		}
	case "NiTextureTransformController":
		if motion := controller.TextureMotion; motion != nil && (motion.ShaderMap || motion.Member > 4) {
			return "texture target requires its descriptor/member operator"
		}
		if input.Type != "NiFloatInterpolator" {
			return "texture input requires its typed sampler"
		}
	case "NiAlphaController":
		if input.Type != "NiFloatInterpolator" {
			return "material alpha input requires its typed sampler"
		}
	case "NiTransformController":
		if lookAt := currentLookAtDescriptor(input); lookAt != nil {
			if lookAt.Flags>>1&3 > 2 {
				return "LookAt axis has no source basis"
			}
			return transformValidityIssue(&lookAt.Pose)
		}
		if input.Type == "NiPathInterpolator" {
			return "NiPathInterpolator Update is not source-qualified"
		}
		if input.Type != "NiTransformInterpolator" {
			return "transform input requires its typed sampler"
		}
		if input.TransformInterpolator != nil {
			return transformValidityIssue(&input.TransformInterpolator.Pose)
		}
	}
	return ""
}

func currentManagedBlend(records []NIFRecordRange, c *KFController) bool {
	if c == nil || c.Flags&0x20 == 0 || c.Interpolator < 0 || int(c.Interpolator) >= len(records) {
		return false
	}
	input := &records[c.Interpolator]
	return isCurrentSourceBlendKind(input.Type) && input.Animation != nil &&
		input.Animation.Blend != nil && input.Animation.Blend.ManagerControlled
}

func currentNullController(r *NIFRecordRange) bool {

	if recordLink(*r, "controller-data") >= 0 {
		return false
	}
	switch r.Type {
	case "NiMultiTargetTransformController":
		return true
	case "NiTransformController", "NiVisController", "NiAlphaController", "NiMaterialColorController", "NiTextureTransformController":
		if c := currentControllerClock(r); c != nil {
			return c.Interpolator < 0
		}
		return recordLink(*r, "interpolator") < 0
	}
	return false
}

func (i *CurrentImport) sampleCurrentOwner(owner, object int, at float32, property ...currentPropertyControllerVisit) error {

	var ids []int32
	var err error
	if i.managed != nil {
		ids, err = i.managed.controllerChain(owner)
	} else {
		ids, err = currentControllerChainForImport(i.rig.geometry.Walk.Records, owner, i.physicalSource)
	}
	if err != nil {
		return err
	}
	return i.sampleCurrentControllers(ids, owner, object, at, property...)
}

func (i *CurrentImport) sampleCurrentControllers(ids []int32, owner, object int, at float32, property ...currentPropertyControllerVisit) error {
	for _, id := range ids {
		if err := i.visitController(id, func() error { return i.sampleCurrentController(id, owner, object, at, property...) }); err != nil {
			return err
		}
	}
	return nil
}

func (i *CurrentImport) sampleCurrentController(id int32, owner, object int, at float32, property ...currentPropertyControllerVisit) error {
	records := i.rig.geometry.Walk.Records
	if id >= 0 && int(id) < len(records) && records[id].Type == "NiBoneLODController" {
		if err := i.updatePhysicalBoneLOD(int(id)); err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.samplePhysicalLegacyParticleController(id, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.sampleCurrentParticleSystemController(id, object, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.samplePhysicalMultiTarget(id, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.samplePhysicalUV(id, object, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.samplePhysicalFlip(id, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.samplePlotMaterialColor(id, owner, at, property...); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.samplePhysicalMaterialColor(id, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.samplePhysicalFloatExtra(id, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.samplePhysicalLightDimmer(id, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.samplePhysicalLightColor(id, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if i.managed != nil {
		if handled, err := i.managed.sampleControllerAt(id, at); handled || err != nil {
			if err != nil {
				return err
			}
			return nil
		}
	} else if handled, err := i.sampleSourceManager(id, at); handled {
		return err
	}
	if handled, err := i.sampleCurrentLight(id, owner, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.sampleCurrentLegacyLookAt(id, owner, object); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.sampleCurrentLegacyPath(id, owner, object, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.sampleCurrentPhysicalTransform(id, owner, object, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if handled, err := i.sampleCurrentLookAt(id, owner, object, at); handled || err != nil {
		if err != nil {
			return err
		}
		return nil
	}
	if runtime, ok := i.runtime.(CurrentControllerRuntime); ok {
		occurrence := -1
		if object >= 0 {
			occurrence = i.tree.nodes[object].occurrence
		}
		if handled, err := runtime.SampleCurrentController(id, owner, occurrence, at, i.tree.clock); handled || err != nil {
			if err != nil {
				return err
			}
			return nil
		}
	}
	var value PoseNode
	var current *PoseNode
	if object >= 0 {
		n := i.tree.nodes[object]
		value = PoseNode{Local: rawPlotTransform(n.local), Hidden: n.flags&1 != 0}
		current = &value
	}
	if handled, err := i.controls.SampleController(id, owner, current, at, i.tree.clock); handled || err != nil {
		if err != nil {
			return err
		}
		if current != nil {
			n := i.tree.nodes[object]
			n.local = cityTRS(&current.Local)
			n.flags &^= 1
			if current.Hidden {
				n.flags |= 1
			}
		}
		return nil
	}
	if err := i.controllerIssues[id]; err != nil {
		return err
	}
	if !currentNullController(&records[id]) && !currentManagedBlend(records, currentControllerClock(&records[id])) {
		return unsupportedCurrent("CURRENT controller #%d %s has no producer", id, records[id].Type)
	}
	return nil
}

type CurrentControlsProvider interface {
	CurrentControls() *InlinePlayback
}

type CurrentSourceControlsReceiver interface {
	BindSourceControls(*InlinePlayback) error
}

type CurrentControllerRuntime interface {
	CurrentControlsProvider
	SampleCurrentController(id int32, owner, occurrence int, at float32, cache *InlineTimeCache) (bool, error)
	AfterCurrentProperty(owner int) error
}

func (p *InlinePlayback) bindCurrentProperties(pose *Pose) {
	if p == nil {
		return
	}
	pose.materials, pose.textures = p.Pose.materials, p.Pose.textures
	for index := range pose.Shapes {
		sh := &pose.Shapes[index]
		if current := pose.materials[sh.materialID]; sh.Material != nil && current != nil {
			sh.Material = current
		}
		if current := pose.textures[sh.texturingID]; sh.Texturing != nil && current != nil {
			sh.Texturing = current
		}
	}
}
