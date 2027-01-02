// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func isCurrentPhysicalControllerKind(kind string) bool {
	switch kind {
	case "NiControllerManager", "NiMultiTargetTransformController", "NiTransformController", "NiKeyframeController", "NiPSysEmitterCtlr", "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr", "NiPSysModifierActiveCtlr", "NiPSysUpdateCtlr", "NiPSysResetOnLoopCtlr",
		"NiAlphaController", "NiVisController", "NiLightDimmerController", "NiLightColorController", "NiTextureTransformController", "NiMaterialColorController", "NiFloatExtraDataController", "NiBoneLODController", "NiGeomMorpherController", "NiUVController", "NiFlipController", "NiLookAtController", "NiPathController", "NiParticleSystemController":
		return true
	}
	return false
}
func isCurrentPhysicalAnimationKind(kind string) bool {
	return isCurrentPhysicalCompactKind(kind) || isCurrentPhysicalControllerKind(kind) || isCurrentSourceBlendKind(kind) || kind == "NiUVData" || kind == "NiTransformInterpolator" || kind == "NiLookAtInterpolator" || kind == "NiPathInterpolator" || kind == "NiTransformData" || kind == "NiKeyframeData" || kind == "NiFloatInterpolator" || kind == "NiBoolInterpolator" || kind == "NiBoolTimelineInterpolator" || kind == "NiPoint3Interpolator" || kind == "NiMorphData"
}
func (s *currentSourceStream) constructAnimation(record int, kind string) error {
	if (kind == "NiKeyframeController" || kind == "NiKeyframeData") && !isCurrentLegacyTransformSourceVersion(s.version) {
		return unsupportedCurrent("SOURCE Keyframe aliases require their qualified exact legacy Load ABI")
	}
	r := &s.records[record]
	switch kind {
	case "NiBSplineCompTransformInterpolator", "NiBSplineCompPoint3Interpolator", "NiBSplineCompFloatInterpolator", "NiBSplineData", "NiBSplineBasisData":
		return s.constructCompact(record, kind)
	case "NiBoneLODController", "NiControllerManager", "NiMultiTargetTransformController", "NiTransformController", "NiKeyframeController", "NiPSysEmitterCtlr", "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr", "NiPSysModifierActiveCtlr", "NiPSysUpdateCtlr", "NiPSysResetOnLoopCtlr", "NiAlphaController", "NiVisController", "NiLightDimmerController", "NiLightColorController", "NiTextureTransformController", "NiMaterialColorController", "NiFloatExtraDataController", "NiGeomMorpherController", "NiUVController", "NiFlipController", "NiLookAtController", "NiPathController", "NiParticleSystemController":
		var c *currentTimeController
		var err error
		if kind == "NiParticleSystemController" {
			if !isCurrentLegacyParticleControllerVersion(s.version) {
				return unsupportedCurrent("SOURCE old ParticleSystemController factory requires its 3.3.0.15 or later layout")
			}
			c = newCurrentLegacyParticleController(s.issuer.ConstructionProfile())
		} else {
			c, err = newCurrentTimeController(kind)
		}
		if err != nil {
			return err
		}
		if c.floatExtra != nil {
			c.floatExtra.nameOwner = currentNameOwner{manager: s.issuer.currentNames()}
		}
		s.hostInitialization.applyFresh(c)
		c.record = record
		if err := c.retain(); err != nil {
			return err
		}
		r.controller = c
		if err := c.retain(); err != nil {
			return err
		}
		return c.release()
	case "NiBlendBoolInterpolator", "NiBlendFloatInterpolator":
		if s.version != 0x14000004 {
			return unsupportedCurrent("SOURCE Blend requires exact20.0.0.4 factory ABI")
		}
		b, err := newCurrentSourceBlend(kind)
		if err != nil {
			return err
		}
		if err = b.retain(); err != nil {
			return err
		}
		r.blend = b
		if err = b.retain(); err != nil {
			return err
		}
		return b.release()
	case "NiFloatInterpolator", "NiBoolInterpolator", "NiBoolTimelineInterpolator":
		p, err := newCurrentScalarInterpolator(kind)
		if err != nil {
			return err
		}
		p.record = record
		if err = p.retain(); err != nil {
			return err
		}
		r.scalar = p
		if err = p.retain(); err != nil {
			return err
		}
		return p.release()
	case "NiPoint3Interpolator":
		p := newCurrentPoint3Interpolator()
		p.record = record
		if err := p.retain(); err != nil {
			return err
		}
		r.point3 = p
		if err := p.retain(); err != nil {
			return err
		}
		return p.release()
	case "NiTransformInterpolator", "NiLookAtInterpolator", "NiPathInterpolator":
		var p *currentTransformInterpolator
		if kind == "NiLookAtInterpolator" {
			p = newCurrentLookAtInterpolator()
		} else if kind == "NiPathInterpolator" {
			p = newCurrentPathInterpolator()
		} else {
			p = newCurrentTransformInterpolator()
		}
		p.record = record
		if err := p.retain(); err != nil {
			return err
		}
		r.interpolator = p
		if err := p.retain(); err != nil {
			return err
		}
		return p.release()
	case "NiMorphData":
		d := newCurrentPhysicalMorphData()
		d.record = record
		if err := d.retain(); err != nil {
			return err
		}
		r.morphData = d
		if err := d.retain(); err != nil {
			return err
		}
		return d.release()
	case "NiUVData":
		d := newCurrentUVData()
		d.record = record
		if err := d.retain(); err != nil {
			return err
		}
		r.uvData = d
		if err := d.retain(); err != nil {
			return err
		}
		return d.release()
	case "NiTransformData", "NiKeyframeData":
		d := newCurrentTransformData()
		d.record = record
		if err := d.retain(); err != nil {
			return err
		}
		r.transformData = d
		if err := d.retain(); err != nil {
			return err
		}
		return d.release()
	}
	return errors.New("SOURCE animation factory kind is not qualified")
}
func (s *currentSourceStream) cleanupAnimation(record int) error {
	r := &s.records[record]
	if r.legacyEmitterLink != nil {
		return unsupportedCurrent("SOURCE controller cleanup cannot unwind a retained legacy Emitter Link frame")
	}
	if r.controller != nil {
		if err := r.controller.release(); err != nil {
			return err
		}
		r.controller = nil
	}
	if r.interpolator != nil {
		if err := r.interpolator.release(); err != nil {
			return err
		}
		r.interpolator = nil
	}
	if r.point3 != nil {
		if err := r.point3.release(); err != nil {
			return err
		}
		r.point3 = nil
	}
	if r.scalar != nil {
		if err := r.scalar.release(); err != nil {
			return err
		}
		r.scalar = nil
	}
	if r.blend != nil {
		if err := r.blend.release(); err != nil {
			return err
		}
		r.blend = nil
	}
	if r.morphData != nil {
		if err := r.morphData.release(); err != nil {
			return err
		}
		r.morphData = nil
	}
	if r.uvData != nil {
		if r.uvData.pending != nil {
			return unsupportedCurrent("SOURCE table cleanup cannot unwind a retained UVData Load frame")
		}
		if err := r.uvData.release(); err != nil {
			return err
		}
		r.uvData = nil
	}
	if r.transformData != nil {
		if err := r.transformData.release(); err != nil {
			return err
		}
		r.transformData = nil
	}
	if r.compactData != nil {
		if err := r.compactData.release(); err != nil {
			return err
		}
		r.compactData = nil
	}
	if r.compactBasis != nil {
		if err := r.compactBasis.release(); err != nil {
			return err
		}
		r.compactBasis = nil
	}
	return nil
}

func (r *nifRecordReader) readCurrentAnimationRecord(kind string) error {
	s := r.sourceStream
	if s == nil || r.sourceRecord < 0 || r.sourceRecord >= len(s.records) {
		return errors.New("SOURCE animation Load has no physical factory receiver")
	}
	entry := &s.records[r.sourceRecord]
	c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}, recordCount: r.recordCount, version: r.version}
	start := c.offset
	var v KFRecord
	v.Type, v.Version = kind, r.version
	var err error
	switch kind {
	case "NiParticleSystemController":
		v.Controller, r.legacyParticle, err = s.loadLegacyParticleController(&c, entry.controller)
	case "NiGeomMorpherController":
		v.Controller, v.Morpher, err = s.loadPhysicalMorphController(&c, entry.controller)
	case "NiMorphData":
		v.Morph, err = s.loadPhysicalMorphData(&c, entry.morphData)
	case "NiBoneLODController":
		v.Controller, v.BoneLOD, err = s.loadBoneLODController(&c, entry.controller)
	case "NiControllerManager":
		v.Controller, v.Manager, err = s.loadSourceManager(&c, entry.controller)
	case "NiUVController":
		v.Controller, v.Control, err = s.loadUVController(&c, entry.controller)
	case "NiFlipController":
		v.Controller, v.Control, err = s.loadFlipController(&c, entry.controller)
	case "NiLookAtController":
		v.Controller, v.Control, err = s.loadLegacyLookAtController(&c, r, entry.controller)
	case "NiPathController":
		v.Controller, v.Path, err = s.loadLegacyPathController(&c, r, entry.controller)
	case "NiMultiTargetTransformController", "NiTransformController", "NiKeyframeController", "NiPSysEmitterCtlr", "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr", "NiPSysModifierActiveCtlr", "NiPSysUpdateCtlr", "NiPSysResetOnLoopCtlr", "NiAlphaController", "NiVisController", "NiLightDimmerController", "NiLightColorController", "NiTextureTransformController", "NiMaterialColorController", "NiFloatExtraDataController":
		if entry.controller == nil {
			return errors.New("SOURCE TransformController lost factory pointer")
		}
		if kind == "NiFloatExtraDataController" && r.version < 0x0a020000 {
			return unsupportedCurrent("SOURCE FloatExtra requires its qualified modern named Load ABI")
		}
		legacyTexture := kind == "NiTextureTransformController" && r.version == 0x0a010000
		legacyEmitter := kind == "NiPSysEmitterCtlr" && r.version == 0x0a010000
		legacyNamedFloat := isCurrentLegacyNamedFloatSource(r.version, kind) || isCurrentLegacyNamedBoolSource(r.version, kind)
		legacyUpdate := kind == "NiPSysUpdateCtlr" && r.version == 0x0a010000
		legacyTransform := isCurrentLegacyTransformSourceVersion(r.version) && entry.controller.life.kind == "NiTransformController"
		legacyAlpha := kind == "NiAlphaController" && isCurrentLegacyAlphaSourceVersion(r.version)
		legacyMaterialColor := kind == "NiMaterialColorController" && isCurrentLegacyMaterialColorSourceVersion(r.version)
		legacyVis := kind == "NiVisController" && isCurrentLegacyVisSourceVersion(r.version)
		if r.version < 0x0a010068 && !legacyTexture && !legacyEmitter && !legacyNamedFloat && !legacyUpdate && !legacyTransform && !legacyAlpha && !legacyMaterialColor && !legacyVis {
			return unsupportedCurrent("SOURCE legacy TransformController requires its allocating Link/Collapse receiver")
		}
		if legacyMaterialColor {
			v.Controller, err = s.loadLegacyMaterialColor(&c, entry.controller)
			if err == nil {
				v.Control = &KFControlFields{ColorTarget: entry.controller.colorTarget}
			}
		} else if legacyTransform || legacyAlpha || legacyVis {
			v.Controller, err = s.loadLegacyDataController(&c, entry.controller)
		} else if legacyTexture || legacyEmitter || legacyNamedFloat {

			v.Controller, err = s.loadTimeControllerBase(&c, entry.controller)
			if err == nil {
				*entry.controller.state = newInlineState(entry.controller.clock)
			}
		} else if kind == "NiMultiTargetTransformController" {
			v.Controller, err = s.loadMultiTargetController(&c, entry.controller)
		} else if kind == "NiPSysUpdateCtlr" || kind == "NiPSysResetOnLoopCtlr" {
			v.Controller, err = s.loadTimeControllerBase(&c, entry.controller)
			if err == nil {
				*entry.controller.state = newInlineState(entry.controller.clock)
				entry.controller.loaded = true
			}
		} else {
			v.Controller, err = s.loadTimeController(&c, entry.controller)
		}
		if err == nil && kind == "NiFloatExtraDataController" {
			var name string
			name, err = loadPhysicalFloatExtraName(&c, entry.controller)
			if err == nil {
				v.Control = &KFControlFields{ExtraDataName: name, VisibilityInterpolator: -1}
			}
		}
		if err == nil && isCurrentPhysicalNamedController(kind) {
			var name string
			name, err = loadCurrentNamedModifierName(&c, r, entry.controller)
			if err == nil {
				v.Control = &KFControlFields{ExtraDataName: name, VisibilityInterpolator: -1}
			}
		}
		if err == nil && legacyEmitter {

			v.Controller.Data = c.refRole("particle-emitter-data")
			if c.err == nil {
				entry.controller.clock.Data = v.Controller.Data
			}
		} else if err == nil && legacyNamedFloat {

			v.Controller.Data = c.refRole("controller-data")
			if c.err == nil {
				entry.controller.clock.Data = v.Controller.Data
			}
		} else if err == nil && kind == "NiPSysEmitterCtlr" {
			id := c.refRole("particle-emitter-vis-interpolator")
			if c.err != nil {
				err = c.err
				break
			}
			entry.controller.visibilityRecord = id
			v.Control.VisibilityInterpolator = id
		}
		if err == nil && kind == "NiTextureTransformController" {

			shader := c.byte()
			if c.err != nil {
				break
			}
			entry.controller.texture.shader = shader != 0
			slot := c.word()
			if c.err != nil {
				break
			}
			entry.controller.texture.slot = uint16(slot)
			op := c.word()
			if c.err == nil {
				entry.controller.texture.operation = op
				v.Control = &KFControlFields{ShaderMap: shader != 0, TextureSlot: slot, Operation: op}
			}
			if c.err == nil && legacyTexture {
				v.Controller.Data = c.refRole("controller-data")
				if c.err == nil {
					entry.controller.clock.Data = v.Controller.Data
				}
			}
		}
		if err == nil && !legacyMaterialColor && (kind == "NiMaterialColorController" || kind == "NiLightColorController") {

			selector := c.half()
			if c.err == nil {
				entry.controller.colorTarget = selector
				v.Control = &KFControlFields{ColorTarget: selector}
			}
		}
	case "NiFloatInterpolator", "NiBoolInterpolator", "NiBoolTimelineInterpolator":
		if entry.scalar == nil {
			return errors.New("SOURCE scalar input lost factory pointer")
		}
		v.Interpolator, err = s.loadScalarInterpolator(&c, entry.scalar)
	case "NiBlendBoolInterpolator", "NiBlendFloatInterpolator":
		v.Blend, err = s.loadSourceBlend(&c, entry.blend)
		entry.loaded = err == nil && c.err == nil
	case "NiPoint3Interpolator":
		v.Interpolator, err = s.loadPoint3Interpolator(&c, r, entry.point3)
	case "NiLookAtInterpolator":
		v.LookAt, err = s.loadLookAtInterpolator(&c, r, entry.interpolator)
	case "NiPathInterpolator":
		v.Path, err = s.loadPathInterpolator(&c, r, entry.interpolator)
	case "NiTransformInterpolator":
		if entry.interpolator == nil {
			return errors.New("SOURCE TransformInterpolator lost factory pointer")
		}
		if r.version < 0x0a01006e {
			return unsupportedCurrent("SOURCE TransformInterpolator legacy validity Load is not qualified")
		}
		v.Interpolator, err = s.loadTransformInterpolator(&c, entry.interpolator)
	case "NiUVData":
		v.UV, err = loadCurrentUVData(&c, entry.uvData)
	case "NiTransformData", "NiKeyframeData":
		if entry.transformData == nil {
			return errors.New("SOURCE TransformData lost factory pointer")
		}
		if r.version < 0x0a010068 && !isCurrentLegacyTransformSourceVersion(r.version) {
			return unsupportedCurrent("SOURCE legacy TransformData Load is not qualified")
		}
		v.Transform, err = loadCurrentTransformData(&c, entry.transformData)
	case "NiBSplineCompTransformInterpolator":
		v.Compact, err = s.loadCompactTransform(&c, entry.interpolator)
	case "NiBSplineCompPoint3Interpolator":
		v.Interpolator, err = s.loadCompactPoint3(&c, r, entry.point3)
	case "NiBSplineCompFloatInterpolator":
		v.Interpolator, err = s.loadCompactFloat(&c, r, entry.scalar)
	case "NiBSplineData":
		err = loadCurrentCompactData(&c, entry.compactData)
		if entry.compactData != nil && entry.compactData.source != nil {
			v.FloatPoints, v.ShortPoints = entry.compactData.source.FloatPoints, entry.compactData.source.ShortPoints
		}
	case "NiBSplineBasisData":
		err = loadCurrentCompactBasis(&c, entry.compactBasis)
		if entry.compactBasis != nil {
			v.BasisCount = entry.compactBasis.words[0]
		}
	default:
		return errors.New("invalid physical animation loader")
	}
	if entry.controller != nil && entry.controller.legacyParticle == nil {
		entry.controller.loaded = err == nil && c.err == nil
	}

	r.cursor.offset = c.offset
	r.references = append(r.references, c.references...)
	if err != nil {
		return err
	}
	if c.err != nil {
		return c.err
	}
	v.Start, v.End = uint32(start), uint32(c.offset)
	v.References = c.references
	r.animation = &v
	r.clock = v.Controller
	if kind == "NiTransformInterpolator" {
		r.transformInterpolator = v.Interpolator
	}
	if kind == "NiFloatInterpolator" {
		r.floatInterpolator = v.Interpolator
	}
	if kind == "NiPoint3Interpolator" {
		r.pointInterpolator = v.Interpolator
	}
	if kind == "NiBoolInterpolator" || kind == "NiBoolTimelineInterpolator" {
		r.boolInput = v.Interpolator
	}
	if v.Control != nil {
		r.colorTarget = v.Control.ColorTarget
		r.extraDataName = v.Control.ExtraDataName
		if kind == "NiPSysEmitterCtlr" || isCurrentPhysicalEmitterFloatController(kind) {
			r.name = v.Control.ExtraDataName
		}
		if kind == "NiTextureTransformController" && v.Controller != nil {
			r.textureMotion = &NIFTextureMotion{KFController: *v.Controller, ShaderMap: v.Control.ShaderMap, Slot: v.Control.TextureSlot, Member: v.Control.Operation}
		}
	}
	if v.LookAt != nil {
		r.lookAt = &NIFLookAt{Flags: v.LookAt.Flags, TargetName: v.LookAt.TargetName}
	}
	r.transformData = v.Transform
	return nil
}
func (s *currentSourceStream) loadTimeControllerBase(r *kfReader, c *currentTimeController) (*KFController, error) {
	beforeLoadFlags := c.clock.Flags
	wire := KFController{Next: -1, Target: -1, Interpolator: -1, Data: -1}
	wire.Next = r.refRole("next")
	if r.err != nil {
		return nil, r.err
	}
	c.clock.Next = wire.Next
	wire.Flags = r.half()
	if r.err != nil {
		return nil, r.err
	}
	c.clock.Flags = wire.Flags
	for _, field := range []struct{ wire, physical *float32 }{
		{&wire.Frequency, &c.clock.Frequency}, {&wire.Phase, &c.clock.Phase},
		{&wire.Start, &c.clock.Start}, {&wire.Stop, &c.clock.Stop},
	} {
		value := r.f()
		if r.err != nil {
			return nil, r.err
		}
		*field.wire, *field.physical = value, value
	}
	wire.Target = r.refRole("target")
	if r.err != nil {
		return nil, r.err
	}
	c.clock.Target = wire.Target
	if r.version == 0x0a000101 {
		raw := r.byte()
		if r.err != nil {
			return nil, r.err
		}
		wire.Backwards = &raw
	}
	flags, err := currentControllerLoadFlags(r.version, wire.Flags, beforeLoadFlags, wire.Backwards)
	if err != nil {
		return nil, err
	}

	if flags.legacyWritten {
		s.legacyControllerFlags = flags.legacyFlags
		s.legacyControllerFlagsWritten = true
	}
	c.clock.Flags = flags.flags
	return &wire, nil
}
func (s *currentSourceStream) loadTimeController(r *kfReader, c *currentTimeController) (*KFController, error) {
	wire, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return nil, err
	}
	if r.version >= 0x0a010068 && r.version <= 0x0a01006c {
		raw := r.byte()
		if r.err != nil {
			return nil, r.err
		}
		value := raw != 0
		wire.ManagerControlled, wire.ManagerControlledByte = &value, &raw
		c.clock.Flags, err = currentInterpControllerLoadFlags(r.version, c.clock.Flags, &raw)
		if err != nil {
			return nil, err
		}
	}
	wire.Interpolator = r.refRole("interpolator")
	if r.err != nil {
		return nil, r.err
	}
	if c.life.kind == "NiTransformController" {
		var input *currentTransformInterpolator
		if wire.Interpolator >= 0 {
			input = s.records[wire.Interpolator].interpolator
			if input == nil {
				return nil, unsupportedCurrent("SOURCE TransformController input has no physical TransformInterpolator")
			}
		}
		if err := setCurrentControllerInput(c, input); err != nil {
			return nil, err
		}
	} else if c.life.kind == "NiMaterialColorController" || c.life.kind == "NiLightColorController" {
		var input *currentPoint3Interpolator
		if wire.Interpolator >= 0 {
			input = s.records[wire.Interpolator].point3
			if input == nil || !isCurrentPhysicalPoint3Kind(input.life.kind) {
				if c.life.kind == "NiMaterialColorController" {
					return nil, unsupportedCurrent("SOURCE MaterialColor input requires its physical Point3 owning receiver")
				}
				return nil, unsupportedCurrent("SOURCE LightColor input requires its physical Point3 owning receiver")
			}
		}

		if err := setCurrentPoint3Input(c, input); err != nil {
			return nil, err
		}
	} else if wire.Interpolator >= 0 && s.records[wire.Interpolator].blend != nil {
		blend := s.records[wire.Interpolator].blend
		want := currentPhysicalSingleBlendType(c.life.kind)
		if want == "" || blend.life == nil || blend.life.kind != want {
			return nil, unsupportedCurrent("SOURCE %s input requires its qualified typed Single Blend", c.life.kind)
		}

		if err := setCurrentSingleBlend(c, blend); err != nil {
			return nil, err
		}
	} else {
		var input *currentScalarInterpolator
		if wire.Interpolator >= 0 {
			input = s.records[wire.Interpolator].scalar
			want := "NiFloatInterpolator"
			if c.life.kind == "NiVisController" || c.life.kind == "NiPSysModifierActiveCtlr" {
				want = "NiBoolInterpolator"
			}
			timeline := c.life.kind == "NiPSysModifierActiveCtlr" && input != nil && input.life.kind == "NiBoolTimelineInterpolator"
			if input == nil || input.life.kind != want && !timeline {
				return nil, unsupportedCurrent("SOURCE %s input requires actual %s", c.life.kind, want)
			}
		}
		if c.singleBlend != nil {

			if err := setCurrentSingleBlend(c, nil); err != nil {
				return nil, err
			}
		}
		if err := setCurrentScalarInput(&c.scalar, input); err != nil {
			return nil, err
		}
	}
	c.clock.Interpolator = wire.Interpolator
	*c.state = newInlineState(c.clock)
	c.loaded = true
	return wire, nil
}
func (s *currentSourceStream) loadTransformInterpolator(r *kfReader, p *currentTransformInterpolator) (*KFInterpolator, error) {
	for j := range p.value.Pose.Translation {
		value := r.f()
		if r.err != nil {
			return nil, r.err
		}
		p.value.Pose.Translation[j] = value
	}
	for j := range p.value.Pose.Rotation {
		value := r.f()
		if r.err != nil {
			return nil, r.err
		}
		p.value.Pose.Rotation[j] = value
	}
	value := r.f()
	if r.err != nil {
		return nil, r.err
	}
	p.value.Pose.Scale = value
	id := r.refRole("reference[0]")
	if r.err != nil {
		return nil, r.err
	}
	var data *currentTransformData
	if id >= 0 {
		data = s.records[id].transformData
		if data == nil {
			return nil, unsupportedCurrent("SOURCE TransformInterpolator Data #%d has no physical TransformData", id)
		}
	}
	if err := setCurrentTransformData(p, data); err != nil {
		return nil, err
	}
	p.value.Data = id
	p.loaded = true
	wire := p.value
	return &wire, nil
}
func loadCurrentTransformData(r *kfReader, d *currentTransformData) (*KFCurve, error) {
	wire := new(KFCurve)
	legacy := isCurrentLegacyTransformSourceVersion(r.version)
	if legacy {

		d.prepared = &currentTransformDataSource{record: int32(d.record), source: wire, physical: d}
	}
	for slot, component := range []string{"rotation", "translation", "scale"} {
		start := r.offset
		count := r.word()
		if r.err != nil {
			return nil, r.err
		}
		if count == 0 {
			continue
		}
		mode := r.word()
		if r.err != nil {
			return nil, r.err
		}
		d.pending = &currentTransformKeyLoad{component: component, count: count, mode: mode}
		r.offset = start
		dim := 1
		if slot == 0 {
			dim = 4
		} else if slot == 1 {
			dim = 3
		}
		track := r.keys(dim, false)
		var axes [3]KFTrack
		var xyz *currentXYZSource
		if slot == 0 && track.Mode == 4 {
			if legacy {

				scratch := r.f()
				wire.EulerOrder = &scratch
				xyz = new(currentXYZSource)
			}
			for axis := range axes {
				axes[axis] = r.keys(1, false)
				if r.err != nil {
					return nil, r.err
				}
				if legacy && len(axes[axis].Keys) != 0 {
					var err error
					xyz.axes[axis], err = prepareCurrentFloat(int32(d.record), 0, &axes[axis])
					if err != nil {
						return nil, err
					}
				}
			}
		}
		if r.err != nil {
			return nil, r.err
		}

		switch slot {
		case 0:
			wire.Rotation, wire.Euler = track, axes
		case 1:
			wire.Translation = track
		case 2:
			wire.Scale = track
		}
		var rotation *currentQuaternionSource
		var translation *currentPoint3Source
		var scale *currentFloatSource
		if legacy {
			var err error
			switch slot {
			case 0:
				if track.Mode != 4 {
					track, err = loadCurrentQuaternionKeys(track)
					rotation = &currentQuaternionSource{}
				}
			case 1:
				translation, err = prepareCurrentPoint3(int32(d.record), [3]float32{currentBlendUnset, currentBlendUnset, currentBlendUnset}, &track)
			case 2:
				scale, err = prepareCurrentFloat(int32(d.record), currentBlendUnset, &track)
			}
			if err != nil {
				return nil, err
			}
		}

		switch slot {
		case 0:
			d.value.Rotation, d.value.Euler = track, axes
			if legacy {
				d.prepared.rotation, d.prepared.xyz = rotation, xyz
				if rotation != nil {
					rotation.keys = &d.value.Rotation
				}
				if xyz != nil {
					d.xyz = &currentXYZKey{source: xyz}
					for axis, source := range xyz.axes {
						if source != nil {
							source.keys = &d.value.Euler[axis]
						}
					}
				}
			}
		case 1:
			d.value.Translation = track
			if legacy {
				translation.keys = &d.value.Translation
				d.prepared.translation = translation
			}
		case 2:
			d.value.Scale = track
			if legacy {
				scale.keys = &d.value.Scale
				d.prepared.scale = scale
			}
		}
		d.present |= 1 << slot
		d.pending = nil
	}
	d.loaded = true
	return wire, nil
}

func (s *currentSourceStream) linkAVController(node *plotCurrentAV) error {
	id := recordLink(*node.record, "controller")
	if id < 0 {
		return nil
	}
	if int(id) >= len(s.records) {
		return errors.New("SOURCE ObjectNET controller outside table")
	}
	c := s.records[id].controller
	if c == nil {
		return nil
	}
	return setCurrentAVController(node, c)
}
func (s *currentSourceStream) linkAnimationRecord(i *CurrentImport, record int) error {
	if s.legacyParticleCall != nil {
		return s.legacyParticleCall
	}
	if s.legacyModifierLink != nil {
		return s.legacyModifierLink
	}
	if s.legacyVisLink != nil {
		return s.legacyVisLink
	}
	c := s.records[record].controller
	if c == nil {
		if i != nil && i.rig != nil && i.rig.geometry != nil && record < len(i.rig.geometry.Walk.Records) {
			wire := i.rig.geometry.Walk.Records[record].Clock
			if wire != nil && wire.Next >= 0 && int(wire.Next) < len(s.records) && s.records[wire.Next].controller != nil {
				return unsupportedCurrent("SOURCE controller Next reaches a physical controller without its own typed receiver")
			}
		}
		return nil
	}
	if c.linked {
		return nil
	}
	if !c.loaded {
		return errors.New("SOURCE controller Link precedes complete Load")
	}
	c.recordOwner = i.Identity()
	if c.legacyParticle != nil || c.life.kind == "NiParticleSystemController" {
		return s.linkLegacyParticleController(c)
	}
	if isCurrentLegacyVisSourceVersion(s.version) && c.life.kind == "NiVisController" {
		if c.legacyVisLinkStarted {
			return unsupportedCurrent("SOURCE legacy Vis Link prefix cannot replay its allocating call")
		}
		c.legacyVisLinkStarted = true
	}
	if c.boneLOD != nil {
		if c.boneLOD.linkStarted {
			return unsupportedCurrent("SOURCE BoneLOD Link prefix is cleanup-only; replay is not qualified")
		}
		c.boneLOD.linkStarted = true
	}
	legacyEmitter := s.version == 0x0a010000 && c.life.kind == "NiPSysEmitterCtlr"
	legacyNamedFloat := isCurrentLegacyNamedFloatSource(s.version, c.life.kind)
	var legacyFrame *currentLegacyEmitterLink
	if legacyEmitter {
		if s.records[record].legacyEmitterLink != nil {
			return unsupportedCurrent("SOURCE legacy Emitter Link has a retained frame; replay is not qualified")
		}
		legacyFrame = &currentLegacyEmitterLink{phase: "inherited-next"}
		s.records[record].legacyEmitterLink = legacyFrame
	}
	var next *currentTimeController
	if c.clock.Next >= 0 {
		next = s.records[c.clock.Next].controller
		if next == nil {
			return unsupportedCurrent("SOURCE controller Next requires its typed physical controller")
		}
	}
	if err := setCurrentController(&c.next, next); err != nil {
		return err
	}
	if legacyFrame != nil {
		legacyFrame.phase = "inherited-target"
	}

	if c.clock.Target >= 0 {
		target := &s.records[c.clock.Target]
		c.target, c.propertyTarget = target.av, target.property
		if c.target == nil && c.propertyTarget == nil {
			return unsupportedCurrent("SOURCE controller Target lacks its physical receiver")
		}
	}
	c.syncPhysicalTextureTarget()
	if c.legacyLookAt != nil {
		if err := s.linkLegacyLookAtController(c); err != nil {
			return err
		}
	}
	if c.legacyPath != nil {
		if err := s.linkLegacyPathController(c); err != nil {
			return err
		}
	}
	if isCurrentLegacyTransformSourceVersion(s.version) && c.life.kind == "NiTransformController" {
		if err := s.linkLegacyTransformController(c); err != nil {
			return err
		}
	}
	if c.life.kind == "NiUVController" {
		if err := s.linkUVController(c); err != nil {
			return err
		}
	}
	if c.flip != nil {
		if err := s.linkFlipController(c); err != nil {
			return err
		}
	}
	if s.version == 0x0a010000 && c.life.kind == "NiTextureTransformController" ||
		isCurrentLegacyAlphaSourceVersion(s.version) && c.life.kind == "NiAlphaController" {
		if err := s.linkLegacyFloatController(i, c); err != nil {
			return err
		}
	}
	if legacyNamedFloat {
		if err := s.linkLegacyNamedFloatController(c); err != nil {
			return err
		}
	}
	if isCurrentLegacyNamedBoolSource(s.version, c.life.kind) {
		if err := s.linkLegacyNamedBoolController(i, c); err != nil {
			return err
		}
	}
	if isCurrentLegacyMaterialColorSourceVersion(s.version) && c.life.kind == "NiMaterialColorController" {
		if err := s.linkLegacyMaterialColor(i, c); err != nil {
			return err
		}
	}
	if isCurrentLegacyVisSourceVersion(s.version) && c.life.kind == "NiVisController" {
		if err := s.linkLegacyVis(i, c); err != nil {
			return err
		}
	}
	if c.morph != nil {
		if err := s.linkPhysicalMorph(c); err != nil {
			return err
		}
	}
	if legacyEmitter {
		if err := s.linkLegacyEmitterController(c, legacyFrame); err != nil {
			return err
		}
		s.records[record].legacyEmitterLink = nil
	} else if c.life.kind == "NiPSysEmitterCtlr" {
		var input *currentScalarInterpolator
		if c.visibilityRecord >= 0 {
			input = s.records[c.visibilityRecord].scalar
			if input == nil || input.life.kind != "NiBoolInterpolator" {
				return unsupportedCurrent("SOURCE Emitter+40 requires physical BoolInterpolator")
			}
		}
		if err := setCurrentScalarInput(&c.visibility, input); err != nil {
			return err
		}
	}
	if c.boneLOD != nil {
		if err := s.linkBoneLOD(c.boneLOD); err != nil {
			return err
		}
	}
	c.linked = true

	if i != nil && i.controls != nil && (c.life.kind == "NiPSysEmitterCtlr" || legacyNamedFloat) &&
		c.particle != nil && c.particle.physical == c {
		if err := i.controls.aliasPhysicalParticleInputs(c, true); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) bindPhysicalControllers(p *InlinePlayback) error {
	if p == nil || p.source == nil {
		return errors.New("SOURCE animation controls lack playback")
	}

	rig := *p.source
	rig.channels = append([]inlineChannel(nil), p.source.channels...)
	p.source = &rig

	for j := range p.source.channels {
		ch := &p.source.channels[j]
		if ch.controller < 0 || int(ch.controller) >= len(s.records) {
			continue
		}
		c := s.records[ch.controller].controller
		if c == nil {
			if id := ch.clock.Interpolator; id >= 0 && int(id) < len(s.records) {
				if input := s.records[id].interpolator; input != nil && input.lookAt != nil {
					return unsupportedCurrent("SOURCE LookAt input has no actual owning controller receiver")
				}
				if s.records[id].scalar != nil {
					return unsupportedCurrent("SOURCE controller #%d has a physical scalar input but no actual owning controller receiver", ch.controller)
				}
				if s.records[id].point3 != nil {
					return unsupportedCurrent("SOURCE controller #%d has a physical Point3 input but no actual owning controller receiver", ch.controller)
				}
			}
			continue
		}
		if !c.loaded || c.life.terminal {
			return errors.New("SOURCE controls borrow an incomplete or terminal controller")
		}
		if c.scalar != nil {
			if err := c.scalar.bindPlayback(p); err != nil {
				return err
			}
			if ch.floatInput != nil || c.floatExtra != nil {
				ch.floatInput = c.scalar.floating.source
			}
			if ch.boolInput != nil {
				source := *ch.boolInput
				keys, err := c.scalar.data.Borrow().Track()
				if err != nil {
					return err
				}
				source.keys = keys
				source.value = c.scalar.boolean.value
				source.timeline = c.scalar.boolean.timeline
				ch.boolInput = &source
			}
		}
		if c.point3 != nil && ch.pointInput != nil {
			if err := c.point3.bindPoint3Playback(p); err != nil {
				return err
			}
			ch.pointInput = c.point3.sampled.source
		}
		if c.life.kind == "NiPSysModifierActiveCtlr" {
			if err := p.aliasPhysicalModifierActive(c, true); err != nil {
				return err
			}
		}
		if c.texture != nil {
			if p.textureControllers == nil {
				p.textureControllers = make(map[int32]*currentTextureController)
			}
			p.textureControllers[ch.controller] = c.texture
		}
		if c.morph != nil {
			c.morph.channel, c.morph.clock = j, c.clock
			p.morphs[ch.controller] = c.morph
			if c.morph.dataRef >= 0 {
				p.morphData[c.morph.dataRef] = s.records[c.morph.dataRef].morphData
			}
		}
		if c.legacyLookAt != nil {
			if err := p.aliasPhysicalLegacyLookAt(c, ch); err != nil {
				return err
			}
		}
		ch.physicalController = c
		ch.clock = c.clock
		p.states[j] = *c.state
		c.state = &p.states[j]
		if ch.physicalTransformTarget && c.input != nil && c.input.compact != nil {
			if c.life.kind != "NiTransformController" || c.clock.Flags&0x20 != 0 || c.input == nil ||
				c.input.life.kind != "NiBSplineCompTransformInterpolator" || !c.input.loaded || c.input.life.terminal ||
				c.input.life.snapshot || int32(c.input.record) != ch.clock.Interpolator {
				return unsupportedCurrent("SOURCE ordinary compact Transform lost its owning typed input")
			}
			if err := c.input.preparePhysicalCompactSampler(); err != nil {
				return err
			}
			c.input.rebindTransformPlayback(p, ch)
		} else if c.input != nil && c.input.compact != nil {
			return unsupportedCurrent("SOURCE inline compact controller requires its physical playback admission")
		}
		if ch.lookAtInput != nil {
			if err := c.input.bindLookAtPlayback(p, ch); err != nil {
				return err
			}
			if c.life.kind == "NiTransformController" && c.clock.Flags&0x20 == 0 {
				ch.physicalTransformTarget = true
			}
		}
		if ch.transformInput != nil {
			if err := c.input.bindTransformPlayback(p, ch); err != nil {
				return err
			}

			if c.life.kind == "NiTransformController" && c.clock.Flags&0x20 == 0 &&
				c.input.life.kind == "NiTransformInterpolator" && !ch.transformInput.constructed {
				ch.physicalTransformTarget = true
			}
		}
		if ch.transform != nil {
			if c.input == nil {
				return errors.New("SOURCE transform channel lacks its owned input")
			}
			binding := *ch.transform
			binding.pose = &c.input.value.Pose
			binding.curve = nil
			if c.input.data != nil {
				binding.curve = &c.input.data.value
			}
			if binding.curve != nil {
				if err := binding.prepareCurve(); err != nil {
					return fmt.Errorf("SOURCE transform curve: %w", err)
				}
			}
			ch.transform = &binding
		}
	}
	return nil
}

func (s *currentSourceStream) loadScalarInterpolator(r *kfReader, p *currentScalarInterpolator) (*KFInterpolator, error) {
	if p.floating != nil {
		value := r.f()
		if r.err != nil {
			return nil, r.err
		}
		p.floating.value = value
		p.wire.Scalar = value
	} else {
		value := r.byte()
		if r.err != nil {
			return nil, r.err
		}
		p.boolean.value = value
		p.wire.Scalar = float32(value)
	}
	id := r.refRole("reference[0]")
	if r.err != nil {
		return nil, r.err
	}
	data, err := s.keyDataForRecord(id)
	if err != nil {
		return nil, err
	}
	want := "NiFloatData"
	if p.boolean != nil {
		want = "NiBoolData"
	}
	if !data.IsNull() && data.Kind() != want {
		return nil, unsupportedCurrent("SOURCE %s requires physical %s", p.life.kind, want)
	}
	if err = p.data.Set(data); err != nil {
		return nil, err
	}
	p.wire.Data = id
	p.loaded = true
	wire := p.wire
	return &wire, nil
}

func (s *currentSourceStream) postLinkAnimationRecord(i *CurrentImport, record int) error {
	c := s.records[record].controller
	if c != nil && (c.legacyParticle != nil || c.life.kind == "NiParticleSystemController") {
		return s.postLinkLegacyParticleController(c)
	}
	if c != nil && c.floatExtra != nil {
		return c.bindPhysicalFloatExtra()
	}
	if c != nil && c.boneLOD != nil {
		if !s.linkComplete || !c.linked || c.life.terminal {
			return unsupportedCurrent("SOURCE BoneLOD PostLink precedes the complete live Link pass")
		}
		return c.boneLOD.postLink()
	}
	if c == nil || !isCurrentPhysicalNamedController(c.life.kind) {
		return nil
	}
	return c.named.postLink(func() (currentParticleModifierTarget, error) {
		if c.target == nil {
			return currentParticleModifierTarget{}, nil
		}
		owner, ok := i.runtime.(CurrentParticleModifierLookup)
		if !ok || c.target.origin != i {
			return currentParticleModifierTarget{}, unsupportedCurrent("SOURCE named controller PostLink lacks its actual System modifier map")
		}
		return currentParticleModifierTarget{owner: owner, occurrence: c.target.occurrence, present: true}, nil
	})
}
