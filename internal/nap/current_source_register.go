// SPDX-License-Identifier: MIT
package nap

import "errors"

func currentSourceSaveRecord(ref currentSourceRootReference) (currentSourceRecord, error) {
	var entry currentSourceRecord
	var life *currentAnimationLifetime
	switch {
	case ref.av != nil && ref == (currentSourceRootReference{av: ref.av}):
		state, err := currentAVLifetimeOf(ref.av)
		if err != nil {
			return entry, err
		}
		if state.terminal {
			return entry, unsupportedCurrent("SOURCE AV Register/Save reached a terminal receiver")
		}
		if tree := currentAVNamespace(ref.av); tree != nil && tree.observation {
			return entry, unsupportedCurrent("SOURCE AV Register/Save cannot use an observation namespace")
		}
		if state.fxWidgetTerminal != nil {
			return entry, unsupportedCurrent("SOURCE FxWidget Register/Save virtuals are not qualified")
		}
		if ref.av.record.Type != "NiNode" && ref.av.record.Type != "NiBillboardNode" && ref.av.record.Type != "NiSwitchNode" && ref.av.record.Type != "NiTriShape" && ref.av.record.Type != "NiTriStrips" {
			return entry, unsupportedCurrent("SOURCE %s AV Register/Save virtual is not qualified", ref.av.record.Type)
		}
		entry.av, entry.avOwned, entry.kind = ref.av, true, ref.av.record.Type
		return entry, nil
	case ref.geometryData != nil && ref == (currentSourceRootReference{geometryData: ref.geometryData}):
		if _, err := currentSourceStaticTriDataPayload(ref.geometryData); err != nil {
			return entry, err
		}
		entry.geometryData, entry.kind = ref.geometryData, ref.geometryData.current.kind
		return entry, nil
	case ref.skinData != nil && ref == (currentSourceRootReference{skinData: ref.skinData}):
		if err := currentSourceSkinDataHeader(ref.skinData); err != nil {
			return entry, err
		}
		entry.skinData, entry.kind = ref.skinData, "NiSkinData"
		return entry, nil
	case ref.texture != nil && ref == (currentSourceRootReference{texture: ref.texture}):
		if err := currentSourceTextureObjectNETHeader(ref.texture); err != nil {
			return entry, err
		}
		entry.texture, entry.kind = ref.texture, "NiSourceTexture"
		return entry, nil
	case ref.pixels != nil && ref == (currentSourceRootReference{pixels: ref.pixels}):
		if err := ref.pixels.valid(); err != nil {
			return entry, err
		}
		entry.pixels, entry.kind = ref.pixels, "NiPixelData"
		return entry, nil
	case ref.palette != nil && ref == (currentSourceRootReference{palette: ref.palette}):
		if err := ref.palette.valid(); err != nil {
			return entry, err
		}
		entry.palette, entry.kind = ref.palette, "NiPalette"
		return entry, nil
	case ref.property != nil && ref == (currentSourceRootReference{property: ref.property}):
		if err := currentSourcePropertyObjectNETHeader(ref.property); err != nil {
			return entry, err
		}
		entry.property, entry.kind = ref.property, ref.property.kind
		return entry, nil
	case ref.controller != nil && ref == (currentSourceRootReference{controller: ref.controller}):
		entry.controller, life = ref.controller, &ref.controller.life
	case ref.sequence != nil && ref == (currentSourceRootReference{sequence: ref.sequence}):
		entry.sequence, life = ref.sequence, &ref.sequence.life
	case ref.interpolator != nil && ref == (currentSourceRootReference{interpolator: ref.interpolator}):
		entry.interpolator, life = ref.interpolator, &ref.interpolator.life
	case ref.stringPalette != nil && ref == (currentSourceRootReference{stringPalette: ref.stringPalette}):
		entry.stringPalette, life = ref.stringPalette, &ref.stringPalette.life
	case ref.scalar != nil && ref == (currentSourceRootReference{scalar: ref.scalar}):
		entry.scalar, life = ref.scalar, &ref.scalar.life
	case ref.point3 != nil && ref == (currentSourceRootReference{point3: ref.point3}):
		entry.point3, life = ref.point3, &ref.point3.life
	case ref.keyData != nil && ref == (currentSourceRootReference{keyData: ref.keyData}):
		entry.keyData, life = ref.keyData, &ref.keyData.life
	case ref.transformData != nil && ref == (currentSourceRootReference{transformData: ref.transformData}):
		entry.transformData, life = ref.transformData, &ref.transformData.life
	case ref.uvData != nil && ref == (currentSourceRootReference{uvData: ref.uvData}):
		entry.uvData, life = ref.uvData, &ref.uvData.life
	case ref.compactData != nil && ref == (currentSourceRootReference{compactData: ref.compactData}):
		if err := currentSourceCompactDataRead(ref.compactData); err != nil {
			return entry, err
		}
		entry.compactData, life = ref.compactData, &ref.compactData.life
	case ref.compactBasis != nil && ref == (currentSourceRootReference{compactBasis: ref.compactBasis}):
		if err := currentSourceCompactBasisRead(ref.compactBasis); err != nil {
			return entry, err
		}
		entry.compactBasis, life = ref.compactBasis, &ref.compactBasis.life
	case ref.extra != nil && ref == (currentSourceRootReference{extra: ref.extra}):
		if ref.extra.current == nil || ref.extra.current.terminal || ref.extra.current.retired {
			return entry, unsupportedCurrent("SOURCE ExtraData Save needs a live qualified physical receiver")
		}
		switch ref.extra.kind {
		case "NiExtraData", "NiIntegerExtraData", "NiBooleanExtraData",
			"NiFloatExtraData", "NiColorExtraData", "NiTextKeyExtraData", "NiStringExtraData",
			"NiBinaryExtraData", "NiFloatsExtraData", "NiIntegersExtraData", "NiStringsExtraData":
			entry.extra, entry.kind = ref.extra, ref.extra.kind
			return entry, nil
		}
		return entry, unsupportedCurrent("SOURCE ExtraData Save needs a live qualified physical receiver")
	default:
		return entry, unsupportedCurrent("SOURCE Register/Save reached an unqualified or NULL virtual receiver")
	}
	if life.snapshot || life.terminal {
		return entry, unsupportedCurrent("SOURCE Register/Save cannot use an animation observation or terminal owner")
	}
	entry.kind = life.kind
	switch entry.kind {
	case "NiTransformController", "NiVisController", "NiAlphaController", "NiLightDimmerController", "NiMaterialColorController", "NiFloatExtraDataController", "NiTextureTransformController", "NiPSysModifierActiveCtlr", "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr", "NiPSysUpdateCtlr", "NiPSysResetOnLoopCtlr", "NiPSysEmitterCtlr", "NiLookAtController", "NiUVController", "NiMultiTargetTransformController", "NiControllerSequence", "NiTransformInterpolator", "NiLookAtInterpolator", "NiStringPalette", "NiPoint3Interpolator", "NiFloatInterpolator", "NiBoolInterpolator", "NiBoolTimelineInterpolator", "NiFloatData", "NiBoolData", "NiPosData", "NiTransformData", "NiUVData", "NiBSplineCompTransformInterpolator", "NiBSplineCompFloatInterpolator", "NiBSplineCompPoint3Interpolator", "NiBSplineData", "NiBSplineBasisData":
		return entry, nil
	}
	return entry, unsupportedCurrent("SOURCE %s Register/Save virtual is not qualified", entry.kind)
}

func (s *currentSourceStream) registerSaveBase(ref currentSourceRootReference, entry currentSourceRecord) (bool, error) {
	if s == nil || s.closed || s.destroyed || s.saveIDs == nil {
		return false, errors.New("SOURCE Register requires a live Save operation")
	}
	if _, found := s.saveIDs[ref]; found {
		return false, nil
	}
	if !s.saveRegisterTemp.value.isNull() || s.saveTablePending {
		return false, unsupportedCurrent("SOURCE Register cannot overwrite an interrupted owning call")
	}
	s.saveIDs[ref] = uint16(len(s.records))
	if err := s.saveRegisterTemp.Set(ref); err != nil {
		return false, err
	}
	count := len(s.records)
	if count >= cap(s.records) {
		capacity := count + 1024
		if capacity > 65535 {
			return false, unsupportedCurrent("SOURCE Register reached unqualified WORD capacity wrap after map/temporary retain")
		}
		if err := s.reserveSaveRecords(capacity); err != nil {
			return false, err
		}
	}
	if count >= 65535 {
		return false, unsupportedCurrent("SOURCE Register reached unqualified WORD table high-water wrap")
	}
	s.records = s.records[:count+1]
	s.records[count] = entry
	s.saveTablePending = true
	if err := ref.retain(); err != nil {
		return false, err
	}
	s.saveTablePending = false
	if err := s.saveRegisterTemp.Clear(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *currentSourceStream) registerSaveObject(ref currentSourceRootReference) (bool, error) {
	entry, err := currentSourceSaveRecord(ref)
	if err != nil {
		return false, err
	}
	added, err := s.registerSaveBase(ref, entry)
	if err != nil || !added {
		return added, err
	}
	switch entry.kind {
	case "NiTriShape", "NiTriStrips":
		if err := s.registerSaveGeometryObject(ref.av); err != nil {
			return false, err
		}
	case "NiTriShapeData", "NiTriStripsData":
		return s.registerSaveStaticTriData(ref.geometryData)
	case "NiTexturingProperty":
		if err := s.registerSaveTexturing(ref.property); err != nil {
			return false, err
		}
	case "NiSourceTexture":
		return s.registerSaveSourceTexture(ref.texture)
	case "NiPixelData":
		if err := ref.pixels.valid(); err != nil {
			return false, err
		}
		if palette := ref.pixels.palette; palette != nil {
			if _, err := s.registerSaveObject(currentSourceRootReference{palette: palette}); err != nil {
				return false, err
			}
		}
	case "NiNode", "NiBillboardNode", "NiSwitchNode":
		if err := s.registerSaveNode(ref.av); err != nil {
			return false, err
		}
	case "NiMaterialProperty", "NiAlphaProperty", "NiSpecularProperty", "NiDitherProperty",
		"NiWireframeProperty", "NiShadeProperty", "NiZBufferProperty", "NiVertexColorProperty", "NiFogProperty", "NiStencilProperty":

		if err := s.registerSavePropertyObjectNET(ref.property); err != nil {
			return false, err
		}
	case "NiTransformController", "NiVisController", "NiAlphaController", "NiLightDimmerController", "NiMaterialColorController", "NiFloatExtraDataController", "NiTextureTransformController", "NiPSysModifierActiveCtlr", "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr":

		if err := s.registerSaveSingleController(ref.controller); err != nil {
			return false, err
		}
	case "NiPSysEmitterCtlr":
		if err := s.registerSaveSingleController(ref.controller); err != nil {
			return false, err
		}
		active, err := currentSourceEmitterActiveInput(ref.controller)
		if err != nil {
			return false, err
		}
		if !active.isNull() {
			if _, err := s.registerSaveObject(active); err != nil {
				return false, err
			}
		}
	case "NiLookAtController":
		if err := s.registerSaveTimeController(ref.controller); err != nil {
			return false, err
		}
		aim, err := currentSourceLegacyLookAtAim(ref.controller)
		if err != nil {
			return false, err
		}
		if !aim.isNull() {
			if _, err := s.registerSaveObject(aim); err != nil {
				return false, err
			}
		}
	case "NiUVController":
		if err := s.registerSaveTimeController(ref.controller); err != nil {
			return false, err
		}
		u, err := currentSourceUVController(ref.controller)
		if err != nil {
			return false, err
		}
		if u.data != nil {
			if _, err := s.registerSaveObject(currentSourceRootReference{uvData: u.data}); err != nil {
				return false, err
			}
		}
	case "NiPSysUpdateCtlr", "NiPSysResetOnLoopCtlr", "NiMultiTargetTransformController":

		if err := s.registerSaveTimeController(ref.controller); err != nil {
			return false, err
		}
	case "NiControllerSequence":
		p := ref.sequence
		for i := 0; i < int(p.count); i++ {
			if i >= len(p.blocks) {
				return false, unsupportedCurrent("SOURCE Sequence Register lost block%d", i)
			}
			if child := p.blocks[i].input.value.root(); !child.isNull() {
				if _, err := s.registerSaveObject(child); err != nil {
					return false, err
				}
			}
			if i >= len(p.blocks) {
				return false, unsupportedCurrent("SOURCE Sequence Register lost controller block%d", i)
			}
			if child := p.blocks[i].controller.value.root(); !child.isNull() {
				if _, err := s.registerSaveObject(child); err != nil {
					return false, err
				}
			}
			if i >= len(p.descriptors) {
				return false, unsupportedCurrent("SOURCE Sequence Register lost descriptor%d", i)
			}

			if _, err := s.registerSaveObject(p.descriptors[i].palette.value.root()); err != nil {
				return false, err
			}
		}
		if !p.text.value.isNull() {
			if _, err := s.registerSaveObject(p.text.value); err != nil {
				return false, err
			}
		}
		if !p.palette.value.isNull() {
			if _, err := s.registerSaveObject(p.palette.value.root()); err != nil {
				return false, err
			}
		}
	case "NiTransformInterpolator":
		if p := ref.interpolator.data; p != nil {
			if _, err := s.registerSaveObject(currentSourceRootReference{transformData: p}); err != nil {
				return false, err
			}
		}
	case "NiPoint3Interpolator":
		if err := s.registerSaveOrdinaryPoint3(ref.point3); err != nil {
			return false, err
		}
	case "NiBSplineCompPoint3Interpolator":
		if err := s.registerSaveCompactPoint3(ref.point3); err != nil {
			return false, err
		}
	case "NiBSplineCompFloatInterpolator":
		if err := s.registerSaveCompactFloat(ref.scalar); err != nil {
			return false, err
		}
	case "NiBSplineCompTransformInterpolator":
		if err := s.registerSaveCompactTransform(ref.interpolator); err != nil {
			return false, err
		}
	case "NiLookAtInterpolator":
		v := ref.interpolator.lookAt
		if v == nil {
			return false, errors.New("SOURCE LookAt Register lost its physical body")
		}
		for i := range v.children {
			if child := v.children[i].value; !child.isNull() {
				added, err := s.registerSaveObject(child)
				if err != nil || !added {
					return false, err
				}
			}
		}
	case "NiFloatInterpolator", "NiBoolInterpolator", "NiBoolTimelineInterpolator":
		if d := ref.scalar.data.Borrow().data; d != nil {
			if _, err := s.registerSaveObject(currentSourceRootReference{keyData: d}); err != nil {
				return false, err
			}
		}
	}
	return true, nil
}
