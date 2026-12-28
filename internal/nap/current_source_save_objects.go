// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"math"
)

func (s *currentSourceStream) saveObject(ref currentSourceRootReference) error {
	entry, err := currentSourceSaveRecord(ref)
	if err != nil {
		return err
	}
	switch entry.kind {
	case "NiTriShape", "NiTriStrips":
		return s.saveGeometryObject(ref.av)
	case "NiTriShapeData":
		return s.saveTriShapeData(ref.geometryData)
	case "NiTriStripsData":
		return s.saveTriStripsData(ref.geometryData)
	case "NiSkinData":
		return s.saveSkinData(ref.skinData)
	case "NiSourceTexture":
		return s.saveSourceTexture(ref.texture)
	case "NiNode":
		return s.saveNode(ref.av)
	case "NiBillboardNode":
		return s.saveBillboardNode(ref.av)
	case "NiSwitchNode":
		return s.saveSwitchNode(ref.av)
	case "NiTexturingProperty":
		return s.saveTexturingProperty(ref.property)
	case "NiMaterialProperty":
		return s.saveMaterialProperty(ref.property)
	case "NiAlphaProperty":
		return s.saveAlphaProperty(ref.property)
	case "NiFogProperty":
		return s.saveFogProperty(ref.property)
	case "NiStencilProperty":
		return s.saveStencilProperty(ref.property)
	case "NiSpecularProperty", "NiDitherProperty", "NiWireframeProperty", "NiShadeProperty",
		"NiZBufferProperty", "NiVertexColorProperty":
		return s.savePassiveProperty(ref.property, entry.kind)
	case "NiMaterialColorController":
		return s.saveMaterialColorController(ref.controller)
	case "NiTransformController", "NiVisController", "NiAlphaController", "NiLightDimmerController":
		return s.saveSingleController(ref.controller)
	case "NiFloatExtraDataController":
		return s.saveFloatExtraController(ref.controller)
	case "NiTextureTransformController":
		return s.saveTextureController(ref.controller)
	case "NiPSysModifierActiveCtlr", "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr":
		return s.saveNamedModifierController(ref.controller)
	case "NiPSysEmitterCtlr":
		return s.saveEmitterController(ref.controller)
	case "NiLookAtController":
		return s.saveLegacyLookAtController(ref.controller)
	case "NiUVController":
		return s.saveUVController(ref.controller)
	case "NiMultiTargetTransformController":
		return s.saveMultiTargetController(ref.controller)
	case "NiPSysUpdateCtlr", "NiPSysResetOnLoopCtlr":
		return s.saveTimeController(ref.controller)
	case "NiControllerSequence":
		return s.saveSequence(ref.sequence)
	case "NiTransformInterpolator":
		p := ref.interpolator
		pose := &p.value.Pose
		if p.sampled != nil {
			pose = &p.sampled.value
		}
		if err := s.savePose(pose); err != nil {
			return err
		}
		return s.saveLink(currentSourceRootReference{transformData: p.data})
	case "NiPoint3Interpolator":
		return s.saveOrdinaryPoint3(ref.point3)
	case "NiBSplineCompPoint3Interpolator":
		return s.saveCompactPoint3(ref.point3)
	case "NiBSplineCompFloatInterpolator":
		return s.saveCompactFloat(ref.scalar)
	case "NiBSplineCompTransformInterpolator":
		return s.saveCompactTransform(ref.interpolator)
	case "NiLookAtInterpolator":
		return s.saveLookAt(ref.interpolator)
	case "NiPixelData":
		return s.savePixelData(ref.pixels)
	case "NiPalette":
		return s.savePixelPalette(ref.palette)
	case "NiStringPalette":
		p := ref.stringPalette
		used := p.used
		if err := s.saveU32(used); err != nil {
			return err
		}
		if used != 0 {
			if p.buffer == nil || p.buffer.freed || uint64(used) > uint64(len(p.buffer.bytes)) {
				return unsupportedCurrent("SOURCE palette Save cannot read its physical used prefix")
			}
			if err := s.saveBytes(p.buffer.bytes[:used]); err != nil {
				return err
			}
		}
		return s.saveU32(p.used)
	case "NiFloatInterpolator":
		p := ref.scalar
		if p.floating == nil {
			return errors.New("SOURCE Float Save lost its physical sampler")
		}
		if err := s.saveFloat(p.floating.value); err != nil {
			return err
		}
		return s.saveScalarDataLink(p)
	case "NiBoolInterpolator", "NiBoolTimelineInterpolator":
		p := ref.scalar
		if p.boolean == nil {
			return errors.New("SOURCE Bool Save lost its physical sampler")
		}
		if err := s.saveByte(p.boolean.value); err != nil {
			return err
		}
		return s.saveScalarDataLink(p)
	case "NiPosData":
		return s.savePosData(ref.keyData)
	case "NiFloatData":
		return s.saveFloatData(ref.keyData)
	case "NiBoolData":
		return s.saveBoolData(ref.keyData)
	case "NiTransformData":
		return s.saveTransformKeys(ref.transformData)
	case "NiUVData":
		return s.saveUVData(ref.uvData)
	case "NiBSplineData":
		return s.saveCompactData(ref.compactData)
	case "NiBSplineBasisData":
		return s.saveCompactBasis(ref.compactBasis)
	case "NiExtraData", "NiIntegerExtraData", "NiBooleanExtraData", "NiFloatExtraData", "NiColorExtraData", "NiStringExtraData",
		"NiBinaryExtraData", "NiFloatsExtraData", "NiIntegersExtraData", "NiStringsExtraData":
		e := ref.extra
		if err := s.saveExtraName(e); err != nil {
			return err
		}
		switch entry.kind {
		case "NiExtraData":
			return nil
		case "NiStringExtraData":

			return s.saveInternedName(e.current.payloadName, e.current.payloadPresent)
		case "NiBinaryExtraData", "NiFloatsExtraData", "NiIntegersExtraData":
			return s.saveBulkExtra(e)
		case "NiStringsExtraData":
			return s.saveStringsExtra(e)
		case "NiIntegerExtraData":
			return s.saveU32(e.value.Integer)
		case "NiBooleanExtraData":
			return s.saveByte(e.value.Boolean)
		case "NiFloatExtraData":
			return s.saveFloat(e.value.Float)
		case "NiColorExtraData":

			color := &e.value.Color
			if err := s.saveFloat(color.X); err != nil {
				return err
			}
			if err := s.saveFloat(color.Y); err != nil {
				return err
			}
			if err := s.saveFloat(color.Z); err != nil {
				return err
			}
			return s.saveFloat(color.W)
		}
	case "NiTextKeyExtraData":
		e := ref.extra
		if err := s.saveExtraName(e); err != nil {
			return err
		}
		if err := s.saveU32(uint32(e.current.textKeyCount)); err != nil {
			return err
		}
		for i := 0; i < int(e.current.textKeyCount); i++ {
			if i >= len(e.keys) {
				return unsupportedCurrent("SOURCE TextKey Save lost its physical key allocation")
			}
			key := &e.keys[i]
			owners := e.current.keyOwners
			if err := s.saveFloat(key.Time); err != nil {
				return err
			}
			if i >= len(owners) {
				return unsupportedCurrent("SOURCE TextKey Save lost its physical name location")
			}
			owner := owners[i]
			if err := s.saveInternedName(owner, owner.key != nil); err != nil {
				return err
			}
		}
		return nil
	}
	return unsupportedCurrent("SOURCE %s Save virtual is not qualified", entry.kind)
}

func (s *currentSourceStream) saveExtraName(e *CurrentExtraData) error {
	if e.current.legacyNextMode && e.current.legacyNext != nil {
		return unsupportedCurrent("SOURCE ExtraData Save name is an unconverted borrowed next")
	}
	return s.saveRawCString(e.current.rawName)
}

func (s *currentSourceStream) saveBulkExtra(e *CurrentExtraData) error {
	state := e.current
	if state == nil || state.terminal || state.retired {
		return unsupportedCurrent("SOURCE bulk ExtraData Save reached a terminal count receiver")
	}
	if err := s.saveU32(state.payloadCount); err != nil {
		return err
	}
	if state.terminal || state.retired {
		return unsupportedCurrent("SOURCE bulk ExtraData Save reached a terminal count receiver")
	}
	count := state.payloadCount
	n := count

	words := e.kind == "NiFloatsExtraData" || e.kind == "NiIntegersExtraData"
	if words {
		n = count * 4
	}
	if n == 0 {
		if words {
			return s.saveBytes(nil)
		}
		return nil
	}
	if !state.payloadPresent || state.payloadFreed || uint64(n) > state.payloadKnownBytes {
		return unsupportedCurrent("SOURCE bulk ExtraData Save exceeds its known physical payload span")
	}
	if !words {
		if uint64(n) > uint64(len(e.value.Binary)) {
			return unsupportedCurrent("SOURCE Binary Save lost its physical byte buffer")
		}
		return s.saveBytes(e.value.Binary[:n])
	}
	values := e.value.Integers
	if e.kind == "NiFloatsExtraData" {
		values = make([]uint32, len(e.value.Floats))
		for i, value := range e.value.Floats {
			values[i] = math.Float32bits(value)
		}
	}
	if uint64(n)/4 > uint64(len(values)) {
		return unsupportedCurrent("SOURCE %s Save lost its physical DWORD buffer", e.kind)
	}

	raw := make([]byte, int(n))
	for i := range values[:n/4] {
		binary.LittleEndian.PutUint32(raw[i*4:], values[i])
	}
	return s.saveBytes(raw)
}

func (s *currentSourceStream) saveSequence(p *currentControllerSequence) error {
	if err := s.saveInternedName(p.nameOwner, p.namePresent); err != nil {
		return err
	}
	if err := s.saveU32(uint32(p.count)); err != nil {
		return err
	}
	if err := s.saveU32(uint32(p.grow)); err != nil {
		return err
	}
	for i := 0; i < int(p.count); i++ {
		if i >= len(p.blocks) {
			return unsupportedCurrent("SOURCE Sequence Save has no physical block%d", i)
		}
		if err := s.saveLink(p.blocks[i].input.value.root()); err != nil {
			return err
		}
		if i >= len(p.blocks) {
			return unsupportedCurrent("SOURCE Sequence Save lost block%d after input link", i)
		}
		if err := s.saveLink(p.blocks[i].controller.value.root()); err != nil {
			return err
		}
		if i >= len(p.descriptors) {
			return unsupportedCurrent("SOURCE Sequence Save has no physical descriptor%d", i)
		}
		descriptor := &p.descriptors[i]
		if err := s.saveLink(descriptor.palette.value.root()); err != nil {
			return err
		}
		for j := 0; j < 5; j++ {
			if err := s.saveU32(uint32(descriptor.offsets[j])); err != nil {
				return err
			}
		}
	}
	if err := s.saveFloat(p.time.weight); err != nil {
		return err
	}
	if err := s.saveLink(p.text.value); err != nil {
		return err
	}
	if err := s.saveU32(p.cycle); err != nil {
		return err
	}
	if err := s.saveFloat(p.frequency); err != nil {
		return err
	}
	if err := s.saveFloat(p.start); err != nil {
		return err
	}
	if err := s.saveFloat(p.stop); err != nil {
		return err
	}
	manager := p.sourceManager
	if p.manager != nil {
		physical := p.manager.physical
		if physical == nil || physical.manager != p.manager || (!manager.isNull() && manager.controller != physical) {
			return unsupportedCurrent("SOURCE Sequence Save has conflicting physical Manager aliases")
		}
		manager = currentSourceRootReference{controller: physical}
	}
	if err := s.saveLink(manager); err != nil {
		return err
	}
	if err := s.saveInternedName(p.targetNameOwner, p.targetNamePresent); err != nil {
		return err
	}
	return s.saveLink(p.palette.value.root())
}

func (s *currentSourceStream) saveScalarDataLink(p *currentScalarInterpolator) error {
	if p == nil || p.life.snapshot || p.life.terminal || p.life.retired {
		return unsupportedCurrent("SOURCE scalar Save Data read lacks its live physical receiver")
	}
	return s.saveLink(currentSourceRootReference{keyData: p.data.Borrow().data})
}
