package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/assets"
)

type KFBlock struct {
	Interpolator, Controller, Palette int32
	Offsets                           [5]uint32
	Names                             [5]string
	BlendInterpolator                 int32
	BlendIndex                        uint16
	Priority                          uint8
}
type KFSequence struct {
	Name, RootName                 string
	Blocks                         []KFBlock
	Weight, Frequency, Start, Stop float32
	Text, Manager, Palette         int32
	Cycle                          uint32
	ArrayGrowBy                    uint32
	Phase                          float32
	PlayBackwards                  bool
}
type KFTransform struct {
	Translation [3]float32
	Rotation    [4]float32
	Scale       float32
	Valid       *[3]bool
}
type KFKey struct {
	Time           float32
	Value, In, Out [4]float32
	TCB            [3]float32
}
type KFTrack struct {
	sequenceTail    *float32
	Mode            uint32
	ImplicitMode    bool
	boundedRotation bool
	Keys            []KFKey
}
type KFCurve struct {
	Rotation           KFTrack
	Euler              [3]KFTrack
	Translation, Scale KFTrack
	EulerOrder         *float32
}
type KFInterpolator struct {
	Spline *KFCompactChannel
	Point  [3]float32
	Pose   KFTransform
	Data   int32
	Scalar float32
}
type KFSplineSource struct {
	Start, Stop float32
	Data, Basis int32
}
type KFCompactChannel struct {
	KFSplineSource
	Handle           uint32
	Bias, Multiplier float32
}
type KFCompact struct {
	KFSplineSource
	Pose    KFTransform
	Handles [3]uint32
	Ranges  [6]float32
}
type KFController struct {
	Next, Target, Interpolator    int32
	Flags                         uint16
	Frequency, Phase, Start, Stop float32
	Data                          int32
	ManagerControlled             *bool
	Backwards                     *uint8
	ManagerControlledByte         *uint8
}
type NIFTextKey struct {
	Time  float32
	Value string
}

type KFRecord struct {
	Version         uint32
	Start, End      uint32
	References      []NIFRawReference
	Manager         *KFControllerManager
	LookAt          *KFLookAtInterpolator
	Path            *KFPathInterpolator
	ObjectPalette   *KFObjectPalette
	Blend           *KFBlendInterpolator
	MultiTargets    []int32
	Morpher         *KFGeomMorpherController
	Morph           *KFMorphData
	BoneLOD         *KFBoneLODController
	Control         *KFControlFields
	UV              *[4]KFTrack
	EmitterData     *KFEmitterControllerData
	SplineTransform *KFSplineTransform
	SplineValue     *KFSplineValue
	Object          *KFObjectNET
	ExtraNext       int32
	ExtraBytes      uint32
	Controller      *KFController
	Type, Name      string
	Sequence        *KFSequence
	Interpolator    *KFInterpolator
	Transform       *KFCurve
	Track           *KFTrack
	Compact         *KFCompact
	FloatPoints     []float32
	ShortPoints     []int16
	BasisCount      uint32
	Palette         string
	PaletteUsed     uint32
	Text            []NIFTextKey
}
type KFFile struct {
	AssetRef
	Version     string
	VersionCode uint32
	FooterEnd   uint32
	Records     []KFRecord
	Roots       []int32
}

type kfReader struct {
	kfmReader
	recordCount uint32
	version     uint32
	references  []NIFRawReference
	onReference func(string, int32) error
}

func (r *kfReader) splineSource() KFSplineSource {
	return KFSplineSource{Start: r.f(), Stop: r.f(), Data: r.ref(), Basis: r.ref()}
}
func (r *kfReader) f() float32 { return math.Float32frombits(r.word()) }
func (r *kfReader) byte() uint8 {
	if r.err != nil {
		return 0
	}
	var v uint8
	v, r.err = r.u8()
	return v
}
func (r *kfReader) half() uint16 {
	if r.err != nil {
		return 0
	}
	var v uint16
	v, r.err = r.u16()
	return v
}
func (r *kfReader) ref() int32 {
	return r.refRole(fmt.Sprintf("reference[%d]", len(r.references)))
}
func (r *kfReader) refRole(role string) int32 {
	offset := r.offset
	v := int32(r.word())
	if r.err == nil && (v < -1 || v >= 0 && uint32(v) >= r.recordCount) {
		r.err = fmt.Errorf("KF reference %d outside record table", v)
	}
	if r.err == nil {
		r.references = append(r.references, NIFRawReference{Role: role, Offset: uint32(offset), Value: v})
		if r.onReference != nil {
			r.err = r.onReference(role, v)
		}
	}
	return v
}
func (r *kfReader) floats(v []float32) {
	for i := range v {
		v[i] = r.f()
	}
}
func (r *kfReader) pose() (p KFTransform) {
	r.floats(p.Translation[:])
	r.floats(p.Rotation[:])
	p.Scale = r.f()
	if r.formatVersion() <= 0x0a01006d {
		p.Valid = new([3]bool)
		for i := range p.Valid {
			p.Valid[i] = r.boolean()
		}
	}
	return
}
func (r *kfReader) keys(dim int, boolean bool) (t KFTrack) {
	return r.componentKeys(dim, boolean, dim == 4)
}
func (r *kfReader) componentKeys(dim int, boolean, quaternion bool) (t KFTrack) {
	n := int(r.word())
	if n == 0 {
		return
	}
	t.Mode = r.word()
	if t.Mode == 4 {
		if !quaternion || n != 1 {
			r.err = errors.New("unsupported KF XYZ rotation layout")
		}
		return
	}
	width := dim * 4
	if boolean {
		width = 1
	}
	stride := 4 + width
	switch t.Mode {
	case 1, 5:
	case 2:
		if !quaternion {
			stride += 2 * width
		}
	case 3:
		stride += 12
	default:
		r.err = fmt.Errorf("unsupported KF interpolation %d", t.Mode)
		return
	}
	if n > r.remaining()/stride {
		r.err = errors.New("KF keys exceed remaining bytes")
		return
	}
	value := func(v *[4]float32) {
		if boolean {
			v[0] = float32(r.byte())
			return
		}
		r.floats(v[:dim])
	}
	t.Keys = make([]KFKey, n)
	for i := range t.Keys {
		k := &t.Keys[i]
		k.Time = r.f()
		value(&k.Value)
		if t.Mode == 2 && !quaternion {
			value(&k.In)
			value(&k.Out)
		} else if t.Mode == 3 {
			r.floats(k.TCB[:])

			if !boolean && dim != 1 && dim != 3 {
				k.TCB[1], k.TCB[2] = k.TCB[2], k.TCB[1]
			}
		}
	}
	return
}
func (r *kfReader) record(kind string) (v KFRecord) {
	v.Type = kind
	v.Version = r.formatVersion()
	switch kind {
	case "NiControllerSequence", "NiSequence":
		v.Sequence = r.sequence(kind)
	case "NiStringPalette":

		v.Palette = r.str()
		v.PaletteUsed = r.word()
		if r.err == nil && uint64(v.PaletteUsed) > uint64(len(v.Palette)) {
			r.err = errors.New("KF string palette cursor outside allocation")
		}
	case "NiBoolInterpolator", "NiBoolTimelineInterpolator":
		v.Interpolator = &KFInterpolator{Scalar: float32(r.byte()), Data: r.ref()}
	case "NiPoint3Interpolator":
		v.Interpolator = new(KFInterpolator)
		r.floats(v.Interpolator.Point[:])
		v.Interpolator.Data = r.ref()
	case "NiFloatInterpolator":
		v.Interpolator = &KFInterpolator{Scalar: r.f(), Data: r.ref()}
	case "NiTransformInterpolator":
		v.Interpolator = &KFInterpolator{Pose: r.pose(), Data: r.ref()}
	case "NiTransformData", "NiKeyframeData":
		t := &KFCurve{Rotation: r.keys(4, false)}
		if t.Rotation.Mode == 4 {

			if r.formatVersion() < 0x0a010068 {
				v := r.f()
				t.EulerOrder = &v
			}
			for i := range t.Euler {
				t.Euler[i] = r.keys(1, false)
			}
		}
		t.Translation = r.keys(3, false)
		t.Scale = r.keys(1, false)
		v.Transform = t
	case "NiTextKeyExtraData":
		r.extra(&v)
		n := r.count(8)
		v.Text = make([]NIFTextKey, n)
		for i := range v.Text {
			v.Text[i].Time = r.f()
			v.Text[i].Value = r.str()
		}
	case "NiPosData":
		t := r.keys(3, false)
		v.Track = &t
	case "NiFloatData", "NiBoolData":
		t := r.keys(1, kind == "NiBoolData")
		v.Track = &t
	case "NiBSplineData":
		n := r.count(4)
		v.FloatPoints = make([]float32, n)
		r.floats(v.FloatPoints)
		n = r.count(2)
		v.ShortPoints = make([]int16, n)
		for i := range v.ShortPoints {
			v.ShortPoints[i] = int16(r.half())
		}
	case "NiBSplineBasisData":
		v.BasisCount = r.word()
	case "NiBSplineCompPoint3Interpolator", "NiBSplineCompFloatInterpolator":
		source := r.splineSource()
		it := &KFInterpolator{Data: -1}
		if kind == "NiBSplineCompPoint3Interpolator" {
			r.floats(it.Point[:])
		} else {
			it.Scalar = r.f()
		}
		it.Spline = &KFCompactChannel{KFSplineSource: source, Handle: r.word(), Bias: r.f(), Multiplier: r.f()}
		v.Interpolator = it
	case "NiBSplineCompTransformInterpolator":
		s := &KFCompact{KFSplineSource: r.splineSource(), Pose: r.pose()}
		for i := range s.Handles {
			s.Handles[i] = r.word()
		}
		r.floats(s.Ranges[:])
		v.Compact = s
	default:
		r.additionalRecord(kind, &v)
	}
	return
}

func DecodeKF(b []byte) (*KFFile, error) {
	h, e := DecodeNIFContainerHeader(b)
	if e != nil {
		return nil, e
	}
	if h.VersionCode < 0x04000002 || h.VersionCode > 0x14000004 {
		return nil, fmt.Errorf("unsupported KF version %s", h.Version)
	}
	types, e := h.OrderedRecordTypes()
	if e != nil {
		return nil, e
	}
	if h.HasInlineRecordTypes {
		types = make([]string, int(h.RecordCount))
	}
	r := kfReader{kfmReader: kfmReader{nifPayload: nifPayload{data: b, offset: int(h.PayloadOffset)}}, recordCount: h.RecordCount, version: h.VersionCode}
	v := &KFFile{Version: h.Version, VersionCode: h.VersionCode, Records: make([]KFRecord, len(types))}
	for i, kind := range types {
		if h.HasInlineRecordTypes {
			kind = r.str()
		}
		if h.HasRecordSeparators {
			if sep := r.word(); r.err == nil && sep != 0 {
				return nil, fmt.Errorf("KF record %d has nonzero separator", i)
			}
		}
		start := r.offset
		r.references = nil
		v.Records[i] = r.record(kind)
		if r.err != nil {
			return nil, fmt.Errorf("KF record %d %s: %w", i, kind, r.err)
		}
		v.Records[i].Start, v.Records[i].End = uint32(start), uint32(r.offset)
		v.Records[i].References = r.references
	}
	n := r.count(4)
	v.Roots = make([]int32, n)
	for i := range v.Roots {
		v.Roots[i] = r.ref()
	}
	if r.err != nil {
		return nil, r.err
	}
	if r.remaining() != 0 {
		return nil, errors.New("trailing KF bytes")
	}
	v.FooterEnd = uint32(r.offset)
	if e := v.ValidateSourceLinks(); e != nil {
		return nil, e
	}
	return v, nil
}

func (f *KFFile) Sequence(root uint32) (*KFSequence, error) {
	if uint64(root) >= uint64(len(f.Roots)) {
		return nil, fmt.Errorf("KF root %d outside footer", root)
	}
	i := f.Roots[root]
	if i < 0 || int(i) >= len(f.Records) || f.Records[i].Sequence == nil {
		return nil, errors.New("KF footer does not select a sequence")
	}
	return f.Records[i].Sequence, nil
}
func (f *KFFile) BlockNames(b KFBlock) ([5]string, error) {
	var names [5]string
	if f.VersionCode != 0 && f.VersionCode < 0x0a020000 {
		return b.Names, nil
	}

	if b.Palette == -1 {
		absent := true
		for _, offset := range b.Offsets {
			if offset != 0xffff && offset != 0xffffffff {
				absent = false
				break
			}
		}
		if absent {
			return names, nil
		}
	}
	if b.Palette < 0 || int(b.Palette) >= len(f.Records) || f.Records[b.Palette].Type != "NiStringPalette" {
		return names, errors.New("KF block lacks a string palette")
	}
	p := f.Records[b.Palette].Palette
	for i, n := range b.Offsets {
		if n == 0xffff || n == 0xffffffff {
			continue
		}
		if uint64(n) >= uint64(len(p)) {
			return names, errors.New("KF binding offset outside palette")
		}
		names[i], _, _ = strings.Cut(p[n:], "\x00")
	}
	return names, nil
}
func LoadKF(c *assets.Catalog, kfmPath string, seq KFMSequence) (*KFFile, *KFSequence, error) {
	name := RelativeResource(kfmPath, seq.File)
	b, src, e := sourceBytes(c, name)
	if e != nil {
		return nil, nil, e
	}
	f, e := DecodeKF(b)
	if e != nil {
		return nil, nil, fmt.Errorf("%s: %w", name, e)
	}
	f.AssetRef = src
	s, e := f.Sequence(seq.Root)
	return f, s, e
}
