// SPDX-License-Identifier: MIT

package nap

import (
	"fmt"
	"io"
)

type KFControllerManager struct {
	Cumulative    bool
	Sequences     []int32
	ObjectPalette int32
}
type KFLookAtInterpolator struct {
	Flags                    uint16
	Target                   int32
	TargetName               string
	Pose                     KFTransform
	Translation, Roll, Scale int32
}
type KFPathInterpolator struct {
	Flags                   uint16
	BankDirection           int32
	MaxBankAngle, Smoothing float32
	FollowAxis              int16
	Path, Percent           int32
}
type KFObjectPaletteEntry struct {
	Name   string
	Object int32
}
type KFObjectPalette struct {
	Scene   int32
	Objects []KFObjectPaletteEntry
}
type KFBlendItem struct {
	Interpolator             int32
	Weight, NormalizedWeight float32
	Priority                 int32
	EaseSpinner              float32
}
type KFBlendInterpolator struct {
	Flags                                                           uint8
	ArraySize, ArrayGrowBy, InterpCount, SingleIndex                uint16
	WeightThreshold                                                 float32
	HighPriority, NextHighPriority                                  int32
	SingleTime, HighWeightsSum, NextHighWeightsSum, HighEaseSpinner float32
	SingleInterpolator                                              int32
	ManagerControlled, OnlyUseHighestWeight                         bool
	Items                                                           []KFBlendItem
	Value                                                           [4]float32
	Pose                                                            *KFTransform
}
type KFGeomMorpherController struct {
	Flags         uint16
	Data          int32
	AlwaysUpdate  uint8
	Interpolators []int32
}
type KFMorphTarget struct {
	Name    string
	Weight  float32
	Keys    KFTrack
	Vectors [][3]float32
}
type KFMorphData struct {
	VertexCount     uint32
	RelativeTargets uint8
	Targets         []KFMorphTarget
}
type KFBoneLODController struct {
	LOD, NumLODs, NodeGroupCount uint32
	NodeGroups                   [][]int32
	ShapeGroups                  [][][2]int32
	Shapes                       []int32
}
type KFControlFields struct {
	ColorTarget            uint16
	ShaderMap              bool
	TextureSlot, Operation uint32
	ExtraDataName          string
	ExtraBytes             []byte
	LookAtFlags            uint16
	LookAt                 int32
	TextureSet             uint16
	AccumTime, Delta       float32
	Sources                []int32
	VisibilityInterpolator int32
}
type KFObjectNET struct {
	Extra      []int32
	Controller int32
}
type KFEmitterControllerData struct{ BirthRate, Active KFTrack }
type KFSplineTransform struct {
	KFSplineSource
	Pose    KFTransform
	Handles [3]uint32
}
type KFSplineValue struct {
	KFSplineSource
	Value  [3]float32
	Handle uint32
}

func (r *kfReader) formatVersion() uint32 {
	if r.version == 0 {
		return 0x14000004
	}
	return r.version
}
func (r *kfReader) boolean() bool {
	var v uint32
	if r.formatVersion() < 0x04010001 {
		v = r.word()
	} else {
		v = uint32(r.byte())
	}
	if r.err == nil && v > 1 {
		r.err = fmt.Errorf("invalid NIF boolean %d", v)
	}
	return v != 0
}
func (r *kfReader) referenceList(role string) []int32 {
	n := r.count(4)
	list := make([]int32, n)
	for i := range list {
		list[i] = r.refRole(fmt.Sprintf("%s[%d]", role, i))
	}
	return list
}
func (r *kfReader) clock() *KFController {
	c := &KFController{Next: r.refRole("next"), Flags: r.half(), Frequency: r.f(), Phase: r.f(), Start: r.f(), Stop: r.f(), Target: r.refRole("target"), Interpolator: -1, Data: -1}
	if r.formatVersion() == 0x0a000101 {
		b := r.byte()
		c.Backwards = &b
	}
	return c
}
func (r *kfReader) interpClock() *KFController {
	c := r.clock()
	if v := r.formatVersion(); v >= 0x0a010068 && v <= 0x0a01006c {
		raw := r.byte()
		b := raw != 0
		c.ManagerControlled = &b
		c.ManagerControlledByte = &raw
	}
	return c
}
func (r *kfReader) singleController() *KFController {
	c := r.interpClock()
	if r.formatVersion() >= 0x0a010068 {
		c.Interpolator = r.refRole("interpolator")
	}
	return c
}
func (r *kfReader) oldData(c *KFController) {
	if r.formatVersion() <= 0x0a010067 {
		c.Data = r.refRole("controller-data")
	}
}
func (r *kfReader) extra(v *KFRecord) {
	v.ExtraNext = -1
	if r.formatVersion() >= 0x0a000100 {
		v.Name = r.str()
	} else {
		v.ExtraNext = r.refRole("extra-next")
		v.ExtraBytes = r.word()
	}
}

func (r *kfReader) sequence(kind string) *KFSequence {
	s := &KFSequence{Name: r.str(), Text: -1, Manager: -1, Palette: -1}
	v := r.formatVersion()
	if v <= 0x0a010067 {
		s.RootName = r.str()
		s.Text = r.refRole("text-keys")
	}
	width := 8
	if v >= 0x0a020000 {
		width = 32
	}
	n := r.count(width)
	if v >= 0x0a01006a {
		s.ArrayGrowBy = r.word()
	}
	s.Blocks = make([]KFBlock, n)
	for i := range s.Blocks {
		b := &s.Blocks[i]
		b.Interpolator, b.Controller, b.Palette, b.BlendInterpolator = -1, -1, -1, -1
		if v <= 0x0a010067 {
			b.Names[0] = r.str()
		}
		if v >= 0x0a01006a {
			b.Interpolator = r.refRole(fmt.Sprintf("block[%d].interpolator", i))
		}
		b.Controller = r.refRole(fmt.Sprintf("block[%d].controller", i))
		if v >= 0x0a010068 && v <= 0x0a01006e {
			b.BlendInterpolator = r.refRole(fmt.Sprintf("block[%d].blend", i))
			b.BlendIndex = r.half()
		}
		if v >= 0x0a010068 && v <= 0x0a010071 {
			for j := range b.Names {
				b.Names[j] = r.str()
			}
		}
		if v >= 0x0a020000 {
			b.Palette = r.refRole(fmt.Sprintf("block[%d].palette", i))
			for j := range b.Offsets {
				b.Offsets[j] = r.word()
			}
		}
	}
	if kind == "NiControllerSequence" && v >= 0x0a01006a {
		s.Weight = r.f()
		s.Text = r.refRole("text-keys")
		s.Cycle = r.word()
		s.Frequency = r.f()
		if v <= 0x0a040001 {
			s.Phase = r.f()
		}
		s.Start = r.f()
		s.Stop = r.f()
		if v == 0x0a01006a {
			s.PlayBackwards = r.boolean()
		}
		s.Manager = r.refRole("manager")
		s.RootName = r.str()
		if v >= 0x0a010071 {
			s.Palette = r.refRole("string-palette")
		}
	}
	return s
}

func (r *kfReader) blend(kind string) *KFBlendInterpolator {
	b := &KFBlendInterpolator{SingleInterpolator: -1}
	v := r.formatVersion()
	if v >= 0x0a010070 {
		b.Flags = r.byte()
	}
	if v <= 0x0a01006d {
		b.ArraySize = r.half()
		b.ArrayGrowBy = r.half()
	} else {
		b.ArraySize = uint16(r.byte())
	}
	if v >= 0x0a010070 {
		b.WeightThreshold = r.f()
		b.ManagerControlled = b.Flags&1 != 0
		b.OnlyUseHighestWeight = b.Flags&2 != 0
		if !b.ManagerControlled {
			b.InterpCount = uint16(r.byte())
			b.SingleIndex = uint16(r.byte())
			b.HighPriority = int32(int8(r.byte()))
			b.NextHighPriority = int32(int8(r.byte()))
			b.SingleTime = r.f()
			b.HighWeightsSum = r.f()
			b.NextHighWeightsSum = r.f()
			b.HighEaseSpinner = r.f()
		}
	}
	if v <= 0x0a01006f || !b.ManagerControlled {
		stride := 17
		if v <= 0x0a01006d {
			stride = 20
		}
		if int(b.ArraySize) > r.remaining()/stride {
			r.err = io.ErrUnexpectedEOF
			return b
		}
		b.Items = make([]KFBlendItem, int(b.ArraySize))
		for i := range b.Items {
			x := &b.Items[i]
			x.Interpolator = r.refRole(fmt.Sprintf("blend[%d]", i))
			x.Weight = r.f()
			x.NormalizedWeight = r.f()
			if v <= 0x0a01006d {
				x.Priority = int32(r.word())
			} else {
				x.Priority = int32(r.byte())
			}
			x.EaseSpinner = r.f()
		}
	}
	if v <= 0x0a01006f {
		b.ManagerControlled = r.boolean()
		b.WeightThreshold = r.f()
		b.OnlyUseHighestWeight = r.boolean()
		if v <= 0x0a01006d {
			b.InterpCount = r.half()
			b.SingleIndex = r.half()
		} else {
			b.InterpCount = uint16(r.byte())
			b.SingleIndex = uint16(r.byte())
		}
		if v >= 0x0a01006c {
			b.SingleInterpolator = r.refRole("single-interpolator")
			b.SingleTime = r.f()
		}
		if v <= 0x0a01006d {
			b.HighPriority = int32(r.word())
			b.NextHighPriority = int32(r.word())
		} else {
			b.HighPriority = int32(int8(r.byte()))
			b.NextHighPriority = int32(int8(r.byte()))
		}
	}
	switch kind {
	case "NiBlendBoolInterpolator":
		b.Value[0] = float32(r.byte())
	case "NiBlendFloatInterpolator":
		b.Value[0] = r.f()
	case "NiBlendPoint3Interpolator":
		r.floats(b.Value[:3])
	case "NiBlendTransformInterpolator":
		if v <= 0x0a01006d {
			p := r.pose()
			b.Pose = &p
		}
	}
	return b
}

func (r *kfReader) additionalRecord(kind string, out *KFRecord) {
	v := r.formatVersion()
	switch kind {
	case "NiLookAtInterpolator":
		out.LookAt = &KFLookAtInterpolator{Flags: r.half(), Target: r.refRole("look-at-node"), TargetName: r.str(), Pose: r.pose(), Translation: r.refRole("look-at-translation"), Roll: r.refRole("look-at-roll"), Scale: r.refRole("look-at-scale")}
	case "NiPathInterpolator", "NiPathController":
		p := new(KFPathInterpolator)
		if kind == "NiPathController" {
			out.Controller = r.clock()
		}
		if kind == "NiPathInterpolator" || v >= 0x0a010000 {
			p.Flags = r.half()
		}
		p.BankDirection = int32(r.word())
		p.MaxBankAngle = r.f()
		p.Smoothing = r.f()
		p.FollowAxis = int16(r.half())
		p.Path = r.refRole("path-data")
		p.Percent = r.refRole("percent-data")
		out.Path = p
	case "NiControllerManager":
		out.Controller = r.clock()
		out.Manager = &KFControllerManager{Cumulative: r.boolean(), Sequences: r.referenceList("sequence"), ObjectPalette: r.refRole("object-palette")}
	case "NiMultiTargetTransformController":
		out.Controller = r.interpClock()
		n := int(r.half())
		if n > r.remaining()/4 {
			r.err = io.ErrUnexpectedEOF
			return
		}
		out.MultiTargets = make([]int32, n)
		for i := range out.MultiTargets {
			out.MultiTargets[i] = r.refRole(fmt.Sprintf("extra-target[%d]", i))
		}
	case "NiDefaultAVObjectPalette":
		p := &KFObjectPalette{Scene: r.refRole("scene")}
		p.Objects = make([]KFObjectPaletteEntry, r.count(8))
		for i := range p.Objects {
			p.Objects[i] = KFObjectPaletteEntry{Name: r.str(), Object: r.refRole(fmt.Sprintf("object[%d]", i))}
		}
		out.ObjectPalette = p
	case "NiBlendBoolInterpolator", "NiBlendFloatInterpolator", "NiBlendPoint3Interpolator", "NiBlendTransformInterpolator":
		out.Blend = r.blend(kind)
	case "NiAlphaController", "NiTransformController", "NiKeyframeController", "NiVisController":
		out.Controller = r.singleController()
		r.oldData(out.Controller)
	case "NiLightDimmerController", "NiPSysModifierActiveCtlr", "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysInitialRotSpeedCtlr", "NiPSysInitialRotSpeedVarCtlr", "NiPSysInitialRotAngleCtlr", "NiPSysInitialRotAngleVarCtlr":
		out.Controller = r.singleController()
		if kind != "NiLightDimmerController" {
			out.Control = &KFControlFields{ExtraDataName: r.str()}
			r.oldData(out.Controller)
		}
	case "NiPSysEmitterCtlr":
		out.Controller = r.singleController()
		out.Control = &KFControlFields{ExtraDataName: r.str(), VisibilityInterpolator: -1}
		if v <= 0x0a010067 {
			out.Controller.Data = r.refRole("particle-emitter-data")
		} else {
			out.Control.VisibilityInterpolator = r.refRole("particle-emitter-vis-interpolator")
		}
	case "NiPSysEmitterCtlrData":
		d := &KFEmitterControllerData{BirthRate: r.keys(1, false)}
		d.Active = KFTrack{Mode: 1, ImplicitMode: true, Keys: make([]KFKey, r.count(5))}
		for i := range d.Active.Keys {
			d.Active.Keys[i].Time = r.f()
			d.Active.Keys[i].Value[0] = float32(r.byte())
		}
		out.EmitterData = d
	case "NiPSysUpdateCtlr", "NiPSysResetOnLoopCtlr":
		out.Controller = r.clock()
	case "NiFloatExtraDataController":
		out.Controller = r.singleController()
		c := new(KFControlFields)
		if v >= 0x0a020000 {
			c.ExtraDataName = r.str()
		}
		if v <= 0x0a010000 {
			n := int(r.byte()) + 7
			if n > r.remaining() {
				r.err = io.ErrUnexpectedEOF
				return
			}
			c.ExtraBytes = make([]byte, n)
			for i := range c.ExtraBytes {
				c.ExtraBytes[i] = r.byte()
			}
		}
		r.oldData(out.Controller)
		out.Control = c
	case "NiMaterialColorController", "NiLightColorController":
		out.Controller = r.singleController()
		c := new(KFControlFields)
		if kind == "NiMaterialColorController" && v >= 0x0a000102 || kind == "NiLightColorController" && v >= 0x0a010000 {
			c.ColorTarget = r.half()
		}
		r.oldData(out.Controller)
		out.Control = c
	case "NiTextureTransformController":
		out.Controller = r.singleController()

		out.Control = &KFControlFields{ShaderMap: r.byte() != 0, TextureSlot: r.word(), Operation: r.word()}
		r.oldData(out.Controller)
	case "NiRollController":
		out.Controller = r.singleController()
		out.Controller.Data = r.refRole("controller-data")
	case "NiLookAtController":
		out.Controller = r.clock()
		c := new(KFControlFields)
		if v >= 0x0a010000 {
			c.LookAtFlags = r.half()
		}
		c.LookAt = r.refRole("look-at-node")
		out.Control = c
	case "NiUVController":
		out.Controller = r.clock()
		out.Control = &KFControlFields{TextureSet: r.half()}
		out.Controller.Data = r.refRole("uv-data")
	case "NiUVData":
		out.UV = new([4]KFTrack)
		for i := range out.UV {
			out.UV[i] = r.keys(1, false)
		}
	case "NiFlipController":
		out.Controller = r.singleController()
		c := &KFControlFields{TextureSlot: r.word()}
		if v <= 0x0a010067 {
			c.AccumTime = r.f()
			c.Delta = r.f()
		}
		c.Sources = r.referenceList("source")
		out.Control = c
	case "NiGeomMorpherController":
		out.Controller = r.interpClock()
		m := new(KFGeomMorpherController)
		if v >= 0x0a000102 {
			m.Flags = r.half()
		}
		m.Data = r.refRole("morph-data")
		if v >= 0x04000002 {
			m.AlwaysUpdate = r.byte()
		}
		if v >= 0x0a010068 {
			m.Interpolators = r.referenceList("morph-interpolator")
		}
		out.Morpher = m
	case "NiMorphData":
		n := r.word()
		m := &KFMorphData{VertexCount: r.word(), RelativeTargets: r.byte()}
		min := uint64(m.VertexCount)*12 + 8
		if uint64(n) > uint64(r.remaining())/min {
			r.err = io.ErrUnexpectedEOF
			return
		}
		m.Targets = make([]KFMorphTarget, int(n))
		for i := range m.Targets {
			x := &m.Targets[i]
			if v >= 0x0a010068 {
				x.Name = r.str()
			}
			if v < 0x0a010068 {
				x.Keys = r.morphKeys()
			}
			if v >= 0x0a010068 {
				x.Weight = r.f()
			}
			if uint64(m.VertexCount) > uint64(r.remaining()/12) {
				r.err = io.ErrUnexpectedEOF
				return
			}
			x.Vectors = make([][3]float32, int(m.VertexCount))
			for j := range x.Vectors {
				r.floats(x.Vectors[j][:])
			}
		}
		out.Morph = m
	case "NiBoneLODController":
		out.Controller = r.clock()

		l := &KFBoneLODController{LOD: r.word(), NumLODs: r.word()}
		n := r.count(4)
		l.NodeGroupCount = uint32(n)
		l.NodeGroups = make([][]int32, n)
		for i := range l.NodeGroups {
			l.NodeGroups[i] = r.referenceList(fmt.Sprintf("bone-group[%d]", i))
		}
		if v >= 0x04020200 {
			l.ShapeGroups = make([][][2]int32, r.count(4))
			for i := range l.ShapeGroups {
				l.ShapeGroups[i] = make([][2]int32, r.count(8))
				for j := range l.ShapeGroups[i] {
					l.ShapeGroups[i][j] = [2]int32{r.refRole(fmt.Sprintf("shape-group[%d][%d].shape", i, j)), r.refRole(fmt.Sprintf("shape-group[%d][%d].skin", i, j))}
				}
			}
			l.Shapes = r.referenceList("shape")
		}
		out.BoneLOD = l
	case "NiVisData":
		t := &KFTrack{Mode: 1, ImplicitMode: true, Keys: make([]KFKey, r.count(5))}
		for i := range t.Keys {
			t.Keys[i].Time = r.f()
			t.Keys[i].Value[0] = float32(r.byte())
		}
		out.Track = t
	case "NiColorData":
		t := r.componentKeys(4, false, false)
		out.Track = &t
	case "NiSequenceStreamHelper":
		out.Name = r.str()
		o := &KFObjectNET{Controller: -1}
		if v >= 0x0a000100 {
			o.Extra = r.referenceList("extra")
		} else {
			o.Extra = []int32{r.refRole("extra-next")}
		}
		o.Controller = r.refRole("controller")
		out.Object = o
	case "NiStringExtraData":
		r.extra(out)
		out.Palette = r.str()
	case "NiBSplineTransformInterpolator":
		s := &KFSplineTransform{KFSplineSource: r.splineSource(), Pose: r.pose()}
		for i := range s.Handles {
			s.Handles[i] = r.word()
		}
		out.SplineTransform = s
	case "NiBSplineFloatInterpolator", "NiBSplinePoint3Interpolator":
		s := &KFSplineValue{KFSplineSource: r.splineSource()}
		if kind == "NiBSplineFloatInterpolator" {
			s.Value[0] = r.f()
		} else {
			r.floats(s.Value[:])
		}
		s.Handle = r.word()
		out.SplineValue = s
	default:
		r.err = fmt.Errorf("unsupported KF object %q", kind)
	}
}

func (r *kfReader) morphKeys() KFTrack {
	start := r.offset
	n := r.word()
	if n == 0 {
		return KFTrack{Mode: r.word()}
	}
	r.offset = start
	return r.keys(1, false)
}

func (r *nifRecordReader) readAnimationRecord(kind string) error {
	if r.sourceStream != nil && isCurrentPhysicalAnimationKind(kind) {
		return r.readCurrentAnimationRecord(kind)
	}
	if kind == "NiTextKeyExtraData" && r.sourceStream != nil {
		return r.readCurrentTextKeyExtra()
	}
	c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}, recordCount: r.recordCount, version: r.version}
	if r.sourceStream != nil {

		c.onReference = func(role string, id int32) error {
			if id < 0 {
				return nil
			}
			value := &r.sourceStream.records[id]
			if value.scalar != nil || value.keyData != nil || value.interpolator != nil || value.transformData != nil {
				return unsupportedCurrent("SOURCE %s %s needs its actual owning input/Data receiver", kind, role)
			}
			return nil
		}
	}
	start := c.offset
	v := c.record(kind)
	if c.err != nil {
		if r.sourceStream != nil {
			r.cursor.offset = c.offset
			r.references = append(r.references, c.references...)
		}
		return c.err
	}
	v.Start, v.End = uint32(start), uint32(c.offset)
	v.References = c.references
	r.cursor.offset = c.offset
	r.references = append(r.references, c.references...)
	r.animation = &v
	if v.Name != "" {
		r.name = v.Name
	}
	if v.Sequence != nil {
		r.name = v.Sequence.Name
	}
	if v.Controller != nil {
		r.clock = v.Controller
	}
	if v.Control != nil {
		r.colorTarget = v.Control.ColorTarget
		r.extraDataName = v.Control.ExtraDataName
		if len(kind) > 6 && kind[:6] == "NiPSys" {
			r.name = v.Control.ExtraDataName
		}
		if kind == "NiTextureTransformController" && v.Controller != nil {
			r.textureMotion = &NIFTextureMotion{KFController: *v.Controller, ShaderMap: v.Control.ShaderMap, Slot: v.Control.TextureSlot, Member: v.Control.Operation}
		}
	}
	if v.LookAt != nil {
		r.lookAt = &NIFLookAt{Flags: v.LookAt.Flags, TargetName: v.LookAt.TargetName}
	}
	if v.Transform != nil {
		r.transformData = v.Transform
	}
	if kind == "NiTextKeyExtraData" {
		r.textKeys = v.Text
	}
	if kind == "NiFloatData" {
		r.floatData = v.Track
	}
	if kind == "NiColorData" {
		r.colorKeys = v.Track
	}
	if kind == "NiBoolData" {
		r.boolKeys = v.Track
	}
	if kind == "NiPosData" {
		r.position = v.Track
	}
	if kind == "NiFloatInterpolator" {
		r.floatInterpolator = v.Interpolator
	}
	if kind == "NiPoint3Interpolator" {
		r.pointInterpolator = v.Interpolator
	}
	if kind == "NiTransformInterpolator" {
		r.transformInterpolator = v.Interpolator
	}
	if kind == "NiBoolInterpolator" || kind == "NiBoolTimelineInterpolator" {
		r.boolInput = v.Interpolator
	}
	if kind == "NiVisData" {
		r.boolKeys = v.Track
	}
	return nil
}

func (r *nifRecordReader) readVersionedTrackedController() error {
	c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}, recordCount: r.recordCount, version: r.version}
	r.clock = c.singleController()
	if c.err != nil {
		return c.err
	}
	r.cursor.offset = c.offset
	r.references = append(r.references, c.references...)
	return nil
}
