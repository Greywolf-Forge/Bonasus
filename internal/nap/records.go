// SPDX-License-Identifier: MIT

package nap

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

const NIFRecordWalkSchema = "bonasus/nif-record-walk/v1"

type NIFRawReference struct {
	Role   string `json:"role"`
	Offset uint32 `json:"offset"`
	Value  int32  `json:"value"`
}

type NIFRecordRange struct {
	Animation      *KFRecord
	LegacyParticle *NIFLegacyParticle
	FxWidget       *NIFFxWidget
	Source         *NIFSourceRecord
	Raw            []byte `json:"-"`
	WireFields     []NIFWireField

	ParticleData          *NIFParticleData     `json:"-"`
	ParticleWorldSpace    *bool                `json:"particle_world_space,omitempty"`
	Modifier              *NIFParticleModifier `json:"modifier,omitempty"`
	PlanarCollider        *NIFPlanarCollider   `json:"planar_collider,omitempty"`
	VertexColor           *VertexColorMode
	BillboardMode         *uint16
	SortMode              *int32
	ColorTarget           uint16
	MaterialExtra         int32
	Clock                 *KFController
	PointInterpolator     *KFInterpolator
	Position              *KFTrack
	TransformData         *KFCurve
	TransformInterpolator *KFInterpolator
	LookAt                *NIFLookAt
	Camera                *NIFCameraLens
	TextKeys              []NIFTextKey
	TextureMotion         *NIFTextureMotion
	FloatInterpolator     *KFInterpolator
	BoolInput             *KFInterpolator
	BoolKeys              *KFTrack
	ColorKeys             *KFTrack
	FloatData             *KFTrack
	Environment           *NIFTextureEffect `json:"environment,omitempty"`
	Light                 *NIFLight         `json:"light,omitempty"`
	Local                 *NIFTransformRaw
	Flags                 uint16
	FloatExtra            *float32 `json:"float_extra,omitempty"`
	ExtraDataName         string   `json:"extra_data_name,omitempty"`
	ExtraString           string
	ExternalTexture       string
	Shader                string
	ShaderPresent         bool              `json:"shader_present,omitempty"`
	Index                 uint32            `json:"index"`
	Type                  string            `json:"type"`
	Name                  string            `json:"name,omitempty"`
	Start                 uint32            `json:"start"`
	End                   uint32            `json:"end"`
	Size                  uint32            `json:"size"`
	SHA256                string            `json:"sha256"`
	References            []NIFRawReference `json:"references,omitempty"`
}

func recordLink(r NIFRecordRange, role string) int32 {
	for _, v := range r.References {
		if v.Role == role {
			return v.Value
		}
	}
	return -1
}

type NIFRecordWalk struct {
	Schema       string            `json:"schema"`
	Version      string            `json:"version"`
	PayloadStart uint32            `json:"payload_start"`
	RecordsEnd   uint32            `json:"records_end"`
	FooterEnd    uint32            `json:"footer_end"`
	Records      []NIFRecordRange  `json:"records"`
	Roots        []NIFRawReference `json:"roots"`
}

type nifRecordReader struct {
	rangeGroupResolved     bool
	collisionGroupResolved bool

	sourceStream   *currentSourceStream
	sourceRecord   int
	animation      *KFRecord
	legacyParticle *NIFLegacyParticle
	fxWidget       *NIFFxWidget
	source         *NIFSourceRecord
	wireFields     []NIFWireField

	recordCount                          uint32
	particleData                         *NIFParticleData
	particleWorldSpace                   *bool
	modifier                             *NIFParticleModifier
	planarCollider                       *NIFPlanarCollider
	version                              uint32
	vertexColor                          *VertexColorMode
	billboardMode                        *uint16
	sortMode                             *int32
	colorTarget                          uint16
	materialExtra                        int32
	shaderPresent                        bool
	clock                                *KFController
	pointInterpolator                    *KFInterpolator
	position                             *KFTrack
	transformData                        *KFCurve
	transformInterpolator                *KFInterpolator
	lookAt                               *NIFLookAt
	camera                               *NIFCameraLens
	textKeys                             []NIFTextKey
	textureMotion                        *NIFTextureMotion
	floatInterpolator                    *KFInterpolator
	boolInput                            *KFInterpolator
	boolKeys                             *KFTrack
	colorKeys                            *KFTrack
	floatData                            *KFTrack
	environment                          *NIFTextureEffect
	light                                *NIFLight
	local                                *NIFTransformRaw
	flags                                uint16
	nodeStreamFlags                      uint16
	floatExtra                           *float32
	extraDataName                        string
	externalTexture, shader, extraString string
	cursor                               *nifPayload
	references                           []NIFRawReference
	name                                 string
}

func WalkNIFRecords(data []byte, header NIFContainerHeader) (NIFRecordWalk, error) {
	return walkNIFRecordsSource(data, header, nil)
}

func walkNIFRecordsSource(data []byte, header NIFContainerHeader, stream *currentSourceStream) (NIFRecordWalk, error) {
	profile, ok := admittedNIFContainerProfiles[header.VersionCode]
	if !ok || profile.version != header.Version {
		return NIFRecordWalk{}, fmt.Errorf("unsupported NIF record version %s", header.Version)
	}
	if header.HasRecordSeparators != profile.hasRecordSeparators || header.HasInlineRecordTypes == profile.hasRecordTypeListing {
		return NIFRecordWalk{}, errors.New("NIF stream/header record layout mismatch")
	}
	if !header.HasInlineRecordTypes && len(header.RecordTypeIndices) != int(header.RecordCount) {
		return NIFRecordWalk{}, fmt.Errorf("record index count %d != header record count %d", len(header.RecordTypeIndices), header.RecordCount)
	}
	if !(stream != nil && header.HasInlineRecordTypes) && uint64(header.RecordCount) > uint64(len(data)) {
		return NIFRecordWalk{}, io.ErrUnexpectedEOF
	}
	var err error
	if uint64(header.PayloadOffset) > uint64(len(data)) {
		return NIFRecordWalk{}, fmt.Errorf(
			"payload offset %d beyond file size %d",
			header.PayloadOffset,
			len(data),
		)
	}

	cursor := nifPayload{data: data, offset: int(header.PayloadOffset)}
	walk := NIFRecordWalk{
		Schema:       NIFRecordWalkSchema,
		Version:      header.Version,
		PayloadStart: header.PayloadOffset,
	}

	for index := 0; index < int(header.RecordCount); index++ {
		var recordType string
		if !header.HasInlineRecordTypes {
			idx := header.RecordTypeIndices[index]
			if int(idx) >= len(header.RecordTypeTable) {
				return NIFRecordWalk{}, fmt.Errorf("record %d type index outside table", index)
			}
			recordType = header.RecordTypeTable[idx]
		}
		if header.HasInlineRecordTypes {
			if stream != nil {
				recordType, err = stream.constructInlineRecord(index, &cursor)
			} else {
				recordType, err = cursor.sizedString()
			}
			if err != nil {
				return NIFRecordWalk{}, fmt.Errorf("record %d type: %w", index, err)
			}
			if stream == nil && recordType == "" {
				return NIFRecordWalk{}, fmt.Errorf("empty record %d type", index)
			}
		}
		rangeGroupResolved := false
		collisionGroupResolved := false
		if header.HasRecordSeparators {
			separator, err := cursor.i32()
			if err != nil {
				return NIFRecordWalk{}, err
			}
			if separator != 0 {
				return NIFRecordWalk{}, fmt.Errorf("record %d has nonzero separator", index)
			}
			if stream != nil && currentGeometryHasInheritedGroup(header.VersionCode) {

				if err := stream.loadLegacyGeometryGroup(index, uint32(separator), len(header.Groups)); err != nil {
					return NIFRecordWalk{}, err
				}
				if recordType == "NiCollisionData" {
					if err := resolveCurrentLegacyNullGroup(uint32(separator), len(header.Groups), "NiCollisionData"); err != nil {
						return NIFRecordWalk{}, err
					}
					collisionGroupResolved = true
				}
				if stream.records[index].rangeLOD != nil {
					if err := resolveCurrentLegacyNullGroup(uint32(separator), len(header.Groups), "RangeLODData"); err != nil {
						return NIFRecordWalk{}, err
					}

					rangeGroupResolved = true
				}
			}
		}
		start := cursor.offset
		reader := nifRecordReader{cursor: &cursor, version: header.VersionCode, recordCount: header.RecordCount, sourceStream: stream, sourceRecord: index, rangeGroupResolved: rangeGroupResolved, collisionGroupResolved: collisionGroupResolved}
		if stream != nil {
			stream.loadIndex = index
		}
		if err := reader.readRecord(recordType); err != nil {
			return NIFRecordWalk{}, fmt.Errorf(
				"record %d %s at offset %d: %w",
				index,
				recordType,
				start,
				err,
			)
		}
		if stream != nil && stream.inline {

			stream.loadIndex = index + 1
		}
		end := cursor.offset
		if end <= start {
			return NIFRecordWalk{}, fmt.Errorf(
				"record %d %s consumed invalid byte range [%d,%d)",
				index,
				recordType,
				start,
				end,
			)
		}
		if start > int(^uint32(0)) || end > int(^uint32(0)) {
			return NIFRecordWalk{}, errors.New("record offset exceeds uint32")
		}
		sum := sha256.Sum256(data[start:end])
		for _, link := range reader.references {
			if link.Value >= 0 && uint32(link.Value) >= header.RecordCount {
				return NIFRecordWalk{}, fmt.Errorf("record %d reference %s outside %d records", index, link.Role, header.RecordCount)
			}
		}
		walk.Records = append(walk.Records, NIFRecordRange{
			Index: uint32(index), Animation: reader.animation, LegacyParticle: reader.legacyParticle, FxWidget: reader.fxWidget, Source: reader.source, Raw: data[start:end], WireFields: reader.wireFields, VertexColor: reader.vertexColor, BillboardMode: reader.billboardMode, SortMode: reader.sortMode, Camera: reader.camera, Clock: reader.clock, ColorTarget: reader.colorTarget, MaterialExtra: reader.materialExtra, Position: reader.position, PointInterpolator: reader.pointInterpolator, TransformData: reader.transformData, TransformInterpolator: reader.transformInterpolator, LookAt: reader.lookAt, TextKeys: reader.textKeys, TextureMotion: reader.textureMotion, FloatInterpolator: reader.floatInterpolator, FloatData: reader.floatData, BoolInput: reader.boolInput, BoolKeys: reader.boolKeys, ColorKeys: reader.colorKeys,
			ParticleData: reader.particleData, ParticleWorldSpace: reader.particleWorldSpace, Modifier: reader.modifier, PlanarCollider: reader.planarCollider, Light: reader.light, Environment: reader.environment, Local: reader.local, Flags: reader.flags, ExtraString: reader.extraString, FloatExtra: reader.floatExtra, ExtraDataName: reader.extraDataName, ExternalTexture: reader.externalTexture, Shader: reader.shader, ShaderPresent: reader.shaderPresent,
			Type:       recordType,
			Name:       reader.name,
			Start:      uint32(start),
			End:        uint32(end),
			Size:       uint32(end - start),
			SHA256:     hex.EncodeToString(sum[:]),
			References: reader.references,
		})
		if err := retainDecodedSource(data, header, &walk.Records[len(walk.Records)-1]); err != nil {
			return NIFRecordWalk{}, fmt.Errorf("record %d %s source: %w", index, recordType, err)
		}
	}
	if cursor.offset > int(^uint32(0)) {
		return NIFRecordWalk{}, errors.New("records end offset exceeds uint32")
	}
	walk.RecordsEnd = uint32(cursor.offset)

	rootCount, err := cursor.u32()
	if err != nil {
		return NIFRecordWalk{}, fmt.Errorf("footer root count at offset %d: %w", cursor.offset, err)
	}
	if stream == nil && uint64(rootCount)*4 > uint64(cursor.remaining()) {
		return NIFRecordWalk{}, io.ErrUnexpectedEOF
	}
	rootCapacity := int(rootCount)
	if stream != nil {
		if rootCount > 65535 {
			return NIFRecordWalk{}, unsupportedCurrent("SOURCE footer exceeds its physical WORD root array")
		}

		if rootCapacity > cursor.remaining()/4 {
			rootCapacity = cursor.remaining() / 4
		}
	}
	walk.Roots = make([]NIFRawReference, 0, rootCapacity)
	for index := uint32(0); index < rootCount; index++ {
		offset := cursor.offset
		value, err := cursor.i32()
		if err != nil {
			return NIFRecordWalk{}, fmt.Errorf("footer root %d: %w", index, err)
		}
		if value < -1 || value >= 0 && uint32(value) >= header.RecordCount {
			return NIFRecordWalk{}, fmt.Errorf(
				"footer root %d has invalid record index %d for %d records",
				index,
				value,
				header.RecordCount,
			)
		}
		if stream != nil {
			if err := stream.loadSourceRootAt(int(index), value); err != nil {
				return NIFRecordWalk{}, err
			}
		}
		walk.Roots = append(walk.Roots, NIFRawReference{
			Role:   fmt.Sprintf("root[%d]", index),
			Offset: uint32(offset),
			Value:  value,
		})
	}
	if stream != nil {
		stream.avRootsRead = true
	}
	if cursor.remaining() != 0 {
		return NIFRecordWalk{}, fmt.Errorf(
			"record walk left %d trailing bytes after footer at offset %d",
			cursor.remaining(),
			cursor.offset,
		)
	}
	if cursor.offset > int(^uint32(0)) {
		return NIFRecordWalk{}, errors.New("footer end offset exceeds uint32")
	}
	walk.FooterEnd = uint32(cursor.offset)

	if stream == nil || !stream.kfSource {
		if err := ValidateNIFAnimationLinks(walk.Records); err != nil {
			return NIFRecordWalk{}, err
		}
	}
	return walk, nil
}

func (reader *nifRecordReader) readRecord(recordType string) error {
	if reader.sourceStream != nil && recordType == "NiCollisionData" {
		return reader.readCurrentCollisionData()
	}
	if reader.sourceStream != nil && recordType == "NiDefaultAVObjectPalette" {
		return reader.readCurrentAVPaletteRecord()
	}
	if reader.sourceStream != nil && isCurrentPhysicalSequenceKind(recordType, reader.version) {
		return reader.readCurrentSequenceRecord(recordType)
	}
	if reader.sourceStream != nil && isCurrentSkinKind(recordType) {
		return reader.readCurrentSkinRecord(recordType)
	}
	if reader.sourceStream != nil && recordType == "NiPSysEmitterCtlrData" {
		return reader.readCurrentLegacyEmitterData()
	}
	if reader.sourceStream != nil && isCurrentPhysicalKeyDataKind(currentSourceKeyDataKind(recordType, reader.version)) {
		return reader.readCurrentKeyData(recordType)
	}
	if reader.sourceStream != nil && isCurrentPhysicalAnimationKind(recordType) {
		return reader.readCurrentAnimationRecord(recordType)
	}
	if reader.sourceStream != nil && isCurrentLegacyParticleModifierKind(recordType) {
		return reader.readCurrentLegacyParticleModifier(recordType)
	}
	if handled, err := reader.readParticleCoverageRecord(recordType); handled {
		return err
	}
	switch recordType {
	case "FxWidget", "FxButton", "FxRadioButton":
		var err error
		reader.fxWidget, err = reader.readFxWidget(recordType)
		return err
	case "NiCollisionObject", "NiCollisionData", "NiPixelData", "NiPalette", "NiSourceTexture", "NiSwitchNode", "NiLODNode", "NiRangeLODData", "NiScreenLODData":
		return reader.readSourceRecord(recordType)
	case "NiWireframeProperty", "NiDitherProperty", "NiSpecularProperty", "NiFogProperty", "NiShadeProperty":
		return reader.readFlagProperty(recordType)
	case "NiExtraData", "NiIntegerExtraData", "NiBooleanExtraData", "NiColorExtraData", "NiBinaryExtraData", "NiFloatExtraData", "NiFloatsExtraData", "NiIntegersExtraData", "NiStringExtraData", "NiStringsExtraData":
		return reader.readExtraRecord(recordType)
	case "NiAlphaController", "NiTransformController", "NiVisController", "NiMaterialColorController", "NiLightColorController", "NiLightDimmerController", "NiTextureTransformController", "NiFloatExtraDataController", "NiLookAtInterpolator", "NiPathInterpolator", "NiControllerManager", "NiDefaultAVObjectPalette", "NiControllerSequence", "NiSequence", "NiStringPalette", "NiMultiTargetTransformController", "NiKeyframeController", "NiKeyframeData", "NiVisData", "NiBlendFloatInterpolator", "NiBlendBoolInterpolator", "NiBlendPoint3Interpolator", "NiBlendTransformInterpolator", "NiGeomMorpherController", "NiMorphData", "NiBoneLODController", "NiLookAtController", "NiPathController", "NiUVController", "NiUVData", "NiFlipController", "NiBSplineData", "NiBSplineBasisData", "NiBSplineCompTransformInterpolator", "NiBSplineTransformInterpolator", "NiBSplineCompFloatInterpolator", "NiBSplineFloatInterpolator", "NiBSplineCompPoint3Interpolator", "NiBSplinePoint3Interpolator", "NiTextKeyExtraData":
		return reader.readAnimationRecord(recordType)
	}
	switch recordType {
	case "NiNode":
		return reader.readNiNode()
	case "NiSortAdjustNode":
		return reader.readCurrentSortAdjustNode()
	case "NiBillboardNode":
		return reader.readCurrentBillboardNode()
	case "NiZBufferProperty":
		return reader.readNiZBufferProperty()
	case "NiStencilProperty":
		return reader.readCurrentStencilProperty()
	case "NiVertexColorProperty":
		return reader.readNiVertexColorProperty()
	case "NiTextKeyExtraData":
		c := kfReader{kfmReader: kfmReader{nifPayload: *reader.cursor}}
		row := c.record(recordType)
		if c.err != nil {
			return c.err
		}
		reader.name, reader.textKeys = row.Name, row.Text
		reader.cursor.offset = c.offset
		return nil
	case "NiStringExtraData":
		return reader.readNiStringExtraData()
	case "NiMultiTargetTransformController":
		return reader.readNiMultiTargetTransformController()
	case "NiTextureTransformController", "NiFloatInterpolator", "NiFloatData":
		return reader.readTextureMotionRecord(recordType)
	case "NiVisController":
		return reader.readNiSingleInterpController()
	case "NiFloatExtraData":
		name, err := reader.cursor.sizedString()
		if err != nil {
			return err
		}
		value, err := readNIFFloat32(reader.cursor)
		if err != nil {
			return err
		}
		reader.name, reader.floatExtra = name, &value
		return nil
	case "NiFloatExtraDataController":
		if err := reader.readTrackedController(); err != nil {
			return err
		}
		var err error
		reader.extraDataName, err = reader.cursor.sizedString()
		return err
	case "NiIntegerExtraData":
		name, err := reader.cursor.sizedString()
		if err != nil {
			return err
		}
		reader.name = name
		if reader.sourceStream != nil {
			if p := reader.sourceStream.records[reader.sourceRecord].texturing; p != nil {
				p.current.name = name
				p.current.namePresent = name != ""
			}
		}
		return reader.skip(4, "extra integer")
	case "NiTransformController":
		return reader.readTrackedController()
	case "NiTriShape", "NiTriStrips":
		return reader.readNiTriShape()
	case "NiDirectionalLight", "NiAmbientLight":
		return reader.readLight()
	case "NiTextureEffect":
		return reader.readTextureEffect()
	case "NiTexturingProperty":
		return reader.readNiTexturingProperty()
	case "NiSourceTexture":
		return reader.readNiSourceTexture()
	case "NiAlphaProperty":
		return reader.readNiAlphaProperty()
	case "NiMaterialProperty":
		return reader.readNiMaterialProperty()
	case "NiAlphaController":
		return reader.readNiAlphaController()
	case "NiTriShapeData", "NiTriStripsData":
		return reader.readNiTriShapeData(recordType == "NiTriStripsData")
	case "NiSkinInstance":
		return reader.readNiSkinInstance()
	case "NiSkinData":
		return reader.readNiSkinData()
	case "NiSkinPartition":
		return reader.readNiSkinPartition()
	default:
		return reader.readEffectRecord(recordType)
	}
}

func (reader *nifRecordReader) readNiObjectNET() error {
	f := nifFields{r: reader}
	reader.name = f.extraString(true, func(value string, present, pending bool) {
		if reader.sourceStream == nil {
			return
		}
		entry := &reader.sourceStream.records[reader.sourceRecord]
		m := reader.sourceStream.issuer.currentNames()
		var dst *currentNameOwner
		if entry.av != nil {
			dst = &entry.av.nameOwner
		} else if entry.property != nil {
			dst = &entry.property.nameOwner
		} else if entry.texture != nil {
			dst = &entry.texture.nameOwner
		}
		if dst == nil {
			f.err = unsupportedCurrent("SOURCE ObjectNET name has no physical owning location")
			return
		}
		if f.err = m.load(dst, currentNameLiteral(value, present)); f.err != nil {
			return
		}
		value, present, f.err = dst.value()
		if f.err != nil {
			return
		}
		if entry.av != nil {
			entry.av.namePresent = present
			metadata := *entry.av.record
			metadata.Name = value
			entry.av.record = &metadata
		} else if entry.property != nil {
			entry.property.name, entry.property.namePresent = value, present
		}
	})
	if f.err != nil {
		return fmt.Errorf("name: %w", f.err)
	}
	if reader.version < 0x0a000100 {
		if err := reader.readRef("extra-next"); err != nil {
			return err
		}
	} else if err := reader.readRefList32("extra"); err != nil {
		return err
	}
	return reader.readRef("controller")
}

func (reader *nifRecordReader) readNiAVObject() error {
	if err := reader.readNiObjectNET(); err != nil {
		return err
	}
	word, err := reader.cursor.u16()
	if err != nil {
		reader.flags = word
		return err
	}
	reader.flags, reader.nodeStreamFlags = currentAVLoadFlags(reader.version, word)
	t := new(NIFTransformRaw)
	if t.Translation, err = readNIFVec3(reader.cursor); err != nil {
		return err
	}
	for i := range t.Rotation {
		if t.Rotation[i], err = readNIFFloat32(reader.cursor); err != nil {
			return err
		}
	}
	if t.Scale, err = readNIFFloat32(reader.cursor); err != nil {
		return err
	}
	reader.local = t
	if reader.version < 0x0a000100 {
		v, err := readNIFVec3(reader.cursor)
		if err != nil {
			return err
		}
		reader.sourceInfo().Velocity = &v
	}
	if err := reader.readRefList32("property"); err != nil {
		return err
	}
	if reader.version < 0x0a000100 {
		has, err := reader.readBool("bounding volume present")
		if err != nil {
			return err
		}
		if has {
			v, err := reader.readBoundingVolume()
			if err != nil {
				return err
			}
			reader.sourceInfo().Bounds = v
		}
		return nil
	}
	return reader.readRef("collision")
}

func (reader *nifRecordReader) readNiNode() error {
	if err := reader.readNiAVObject(); err != nil {
		return err
	}
	if err := reader.readRefList32("child"); err != nil {
		return err
	}
	return reader.readRefList32("effect")
}

func (reader *nifRecordReader) readNiProperty() error {
	if err := reader.readNiObjectNET(); err != nil {
		return err
	}
	if reader.sourceStream != nil {
		entry := &reader.sourceStream.records[reader.sourceRecord]
		if p := entry.property; p != nil {
			entry.baseRead = true
			p.extraRefs = nil
			for _, ref := range reader.references {
				if strings.HasPrefix(ref.Role, "extra[") || ref.Role == "extra-next" {
					p.extraRefs = append(p.extraRefs, ref.Value)
				} else if ref.Role == "controller" {
					p.controllerRef = ref.Value
				}
			}
		}
	}
	return nil
}

func (reader *nifRecordReader) readNiZBufferProperty() error {
	if err := reader.readNiProperty(); err != nil {
		return err
	}
	p, err := reader.passivePropertyReceiver("NiZBufferProperty")
	if err != nil {
		return err
	}
	if _, err := reader.readPassivePropertyFlags(p, 3); err != nil {
		return err
	}
	if reader.version < 0x04010005 {
		return nil
	}
	function, err := reader.cursor.u32()
	if err != nil {
		return err
	}
	if p != nil {

		p.flags = p.flags&0xffe3 | uint16(function<<2)
	}
	return nil
}

type VertexColorMode struct {
	Flags         uint16
	Vertex, Light uint32
}

func (reader *nifRecordReader) readNiVertexColorProperty() error {
	if err := reader.readNiProperty(); err != nil {
		return err
	}
	p, err := reader.passivePropertyReceiver("NiVertexColorProperty")
	if err != nil {
		return err
	}
	var v VertexColorMode
	if v.Flags, err = reader.readPassivePropertyFlags(p, 7); err != nil {
		return err
	}
	if v.Vertex, err = reader.cursor.u32(); err != nil {
		return err
	}
	if v.Light, err = reader.cursor.u32(); err != nil {
		return err
	}
	if p != nil {

		p.flags = (p.flags&0xffc7|uint16(v.Vertex<<3))&0xfff8 | uint16(v.Light)
	}
	reader.vertexColor = &v
	return nil
}

func (reader *nifRecordReader) readNiStringExtraData() error {
	name, err := reader.cursor.sizedString()
	if err != nil {
		return fmt.Errorf("extra name: %w", err)
	}
	reader.name = name
	if reader.sourceStream != nil {
		if p := reader.sourceStream.records[reader.sourceRecord].texturing; p != nil {
			p.current.name = name
			p.current.namePresent = name != ""
		}
	}
	reader.extraString, err = reader.cursor.sizedString()
	if err != nil {
		return fmt.Errorf("extra string: %w", err)
	}
	return nil
}

func (reader *nifRecordReader) readNiTimeController() error {
	if err := reader.readRef("next"); err != nil {
		return err
	}
	if err := reader.skip(2+4+4+4+4, "time-controller scalar fields"); err != nil {
		return err
	}
	return reader.readRef("target")
}

func (reader *nifRecordReader) readNiInterpController() error {
	return reader.readNiTimeController()
}

func (reader *nifRecordReader) readNiSingleInterpController() error {
	if err := reader.readNiInterpController(); err != nil {
		return err
	}
	return reader.readRef("interpolator")
}

func (reader *nifRecordReader) readNiMultiTargetTransformController() error {
	if err := reader.readNiInterpController(); err != nil {
		return err
	}
	count, err := reader.cursor.u16()
	if err != nil {
		return fmt.Errorf("extra target count: %w", err)
	}
	for index := uint16(0); index < count; index++ {
		if err := reader.readRef(fmt.Sprintf("extra-target[%d]", index)); err != nil {
			return err
		}
	}
	return nil
}

func (reader *nifRecordReader) readTrackedController() error {
	if e := reader.readTrackedClock(); e != nil {
		return e
	}
	if e := reader.readRef("interpolator"); e != nil {
		return e
	}
	reader.clock.Interpolator = reader.references[len(reader.references)-1].Value
	return nil
}
func (reader *nifRecordReader) readTrackedClock() error {
	v := KFController{Interpolator: -1}
	reference := func(name string, dst *int32) error {
		if err := reader.readRef(name); err != nil {
			return err
		}
		*dst = reader.references[len(reader.references)-1].Value
		return nil
	}
	if err := reference("next", &v.Next); err != nil {
		return err
	}
	var err error
	if v.Flags, err = reader.cursor.u16(); err != nil {
		return err
	}
	for _, dst := range []*float32{&v.Frequency, &v.Phase, &v.Start, &v.Stop} {
		if *dst, err = readNIFFloat32(reader.cursor); err != nil {
			return err
		}
	}
	if err = reference("target", &v.Target); err != nil {
		return err
	}
	reader.clock = &v
	return nil
}

func (reader *nifRecordReader) readNiAlphaController() error {
	return reader.readTrackedController()
}

func (reader *nifRecordReader) readNiTriShape() error {
	if err := reader.readNiAVObject(); err != nil {
		return err
	}
	if err := reader.readRef("geometry-data"); err != nil {
		return err
	}
	if err := reader.readRef("skin-instance"); err != nil {
		return err
	}
	if reader.version < 0x0a000100 {
		return nil
	}
	hasMaterialName, err := reader.cursor.u8()
	if err != nil {
		return fmt.Errorf("material-name presence: %w", err)
	}
	if hasMaterialName > 1 {
		return fmt.Errorf("material-name presence bool = %d", hasMaterialName)
	}
	reader.shaderPresent = hasMaterialName != 0
	if hasMaterialName != 0 {
		if reader.sourceStream != nil {
			return reader.readCurrentGeometryShader()
		}
		reader.shader, err = reader.cursor.sizedString()
		if err != nil {
			return fmt.Errorf("material name: %w", err)
		}
		if reader.materialExtra, err = reader.cursor.i32(); err != nil {
			return err
		}
	}
	return nil
}

func (reader *nifRecordReader) readNiTexturingProperty() error {
	if err := reader.readNiObjectNET(); err != nil {
		return err
	}
	var p *NIFTexturingPropertyRaw
	if reader.sourceStream != nil {
		p = reader.sourceStream.records[reader.sourceRecord].texturing
		if p == nil {
			return fmt.Errorf("SOURCE TexturingProperty has no factory receiver")
		}
		p.current.extraRefs = nil
		for _, ref := range reader.references {
			if strings.HasPrefix(ref.Role, "extra[") || ref.Role == "extra-next" {
				p.current.extraRefs = append(p.current.extraRefs, ref.Value)
			}
			if ref.Role == "controller" {
				p.current.controllerRef = ref.Value
			}
		}
	}
	raw, err := reader.readTexturingPayload(p)
	reader.sourceInfo().Property = &NIFPropertyRaw{Texturing: &raw}
	return err
}

func (reader *nifRecordReader) readNiSourceTexture() error {
	if err := reader.readNiObjectNET(); err != nil {
		return err
	}
	external, err := reader.cursor.u8()
	if err != nil {
		return fmt.Errorf("external texture flag: %w", err)
	}
	if external > 1 {
		return fmt.Errorf("external texture flag = %d", external)
	}
	file, err := reader.cursor.sizedString()
	if err != nil {
		return fmt.Errorf("texture file: %w", err)
	}
	if external != 0 {
		reader.externalTexture = file
	}
	if err := reader.readRef("pixel-data"); err != nil {
		return err
	}
	if err := reader.skip(4+4+4, "texture format preferences"); err != nil {
		return err
	}
	if err := reader.skip(1, "texture static flag"); err != nil {
		return err
	}
	if reader.version < 0x0a01006a {
		return nil
	}
	return reader.skip(1, "texture direct-rendering flag")
}

func (reader *nifRecordReader) readNiAlphaProperty() error {
	return reader.readCurrentAlphaProperty()
}

func (reader *nifRecordReader) readNiMaterialProperty() error {
	return reader.readCurrentMaterialProperty()
}

func (reader *nifRecordReader) readNiGeometryData() error {
	h := NIFContainerHeader{VersionCode: reader.version, RecordCount: reader.recordCount}
	var physical *CurrentGeometryData
	if reader.sourceStream != nil {
		physical = reader.sourceStream.records[reader.sourceRecord].geometryData
		if physical == nil {
			return errors.New("SOURCE GeometryData Load lacks its factory pointer")
		}
	}
	v, err := decodeNIFGeometryDataRaw(reader.cursor, h, physical)
	if err != nil {
		return err
	}
	reader.sourceInfo().Geometry = &v
	if reader.version >= 0x14000004 {
		reader.references = append(reader.references, NIFRawReference{Role: "additional-geometry-data", Offset: uint32(reader.cursor.offset - 4), Value: v.AdditionalGeometryData})
	}
	return nil
}

func (reader *nifRecordReader) readNiTriShapeData(strips bool) error {
	if err := reader.readNiGeometryData(); err != nil {
		return err
	}
	if reader.sourceStream != nil {
		return reader.readCurrentGeometryTopology(strips)
	}

	triangles, err := reader.cursor.u16()
	if err != nil {
		return err
	}
	if strips {
		n, err := reader.cursor.u16()
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		for range int(n) {
			_, err := reader.cursor.u16()
			if err != nil {
				return err
			}
		}
		enabled, err := true, error(nil)
		if reader.version >= 0x0a000111 {
			enabled, err = reader.readBool("strip indices present")
		}
		if err != nil {
			return err
		}
		if enabled {
			return reader.skipMul(uint64(uint16(triangles+n*2)), 2, "strip indices")
		}
		return nil
	}
	numIndices, err := reader.cursor.u32()
	if err != nil {
		return fmt.Errorf("triangle index count: %w", err)
	}
	hasTriangles, err := true, error(nil)
	if reader.version >= 0x0a010000 {
		hasTriangles, err = reader.readBool("triangle index data present")
	}
	if err != nil {
		return err
	}
	if !hasTriangles {
		numIndices = 0
	}
	if err := reader.skipMul(uint64(numIndices), 2, "triangle indices"); err != nil {
		return err
	}
	matchGroupCount, err := reader.cursor.u16()
	if err != nil {
		return fmt.Errorf("match group count: %w", err)
	}
	for index := uint16(0); index < matchGroupCount; index++ {
		count, err := reader.cursor.u16()
		if err != nil {
			return fmt.Errorf("match group %d size: %w", index, err)
		}
		if err := reader.skipMul(uint64(count), 2, fmt.Sprintf("match group %d", index)); err != nil {
			return err
		}
	}
	return nil
}

func (reader *nifRecordReader) readNiSkinInstance() error {
	if err := reader.readRef("skin-data"); err != nil {
		return err
	}
	if reader.version >= 0x0a010065 {
		if err := reader.readRef("skin-partition"); err != nil {
			return err
		}
	}
	if err := reader.readRef("skeleton-root"); err != nil {
		return err
	}
	return reader.readRefList32("bone")
}

func (reader *nifRecordReader) readNiSkinData() error {
	if err := reader.skip(52, "skin transform"); err != nil {
		return err
	}
	numBones, err := reader.cursor.u32()
	if err != nil {
		return fmt.Errorf("skin bone count: %w", err)
	}
	if uint64(numBones)*70 > uint64(reader.cursor.remaining()) {
		return io.ErrUnexpectedEOF
	}
	if reader.version <= 0x0a010000 {
		if err := reader.readRef("skin-partition"); err != nil {
			return err
		}
	}
	hasWeights, err := reader.readBool("skin vertex weights present")
	if err != nil {
		return err
	}
	for boneIndex := uint32(0); boneIndex < numBones; boneIndex++ {
		if err := reader.skip(52+16, fmt.Sprintf("skin bone %d transform/bounds", boneIndex)); err != nil {
			return err
		}
		vertexCount, err := reader.cursor.u16()
		if err != nil {
			return fmt.Errorf("skin bone %d vertex-weight count: %w", boneIndex, err)
		}
		if hasWeights {
			if err := reader.skipMul(uint64(vertexCount), 2+4, fmt.Sprintf("skin bone %d weights", boneIndex)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (reader *nifRecordReader) readNiSkinPartition() error {
	partitionCount, err := reader.cursor.u32()
	if err != nil {
		return fmt.Errorf("skin partition count: %w", err)
	}
	if uint64(partitionCount)*10 > uint64(reader.cursor.remaining()) {
		return io.ErrUnexpectedEOF
	}
	for partitionIndex := uint32(0); partitionIndex < partitionCount; partitionIndex++ {
		numVertices, err := reader.cursor.u16()
		if err != nil {
			return fmt.Errorf("partition %d vertex count: %w", partitionIndex, err)
		}
		numTriangles, err := reader.cursor.u16()
		if err != nil {
			return fmt.Errorf("partition %d triangle count: %w", partitionIndex, err)
		}
		numBones, err := reader.cursor.u16()
		if err != nil {
			return fmt.Errorf("partition %d bone count: %w", partitionIndex, err)
		}
		numStrips, err := reader.cursor.u16()
		if err != nil {
			return fmt.Errorf("partition %d strip count: %w", partitionIndex, err)
		}
		bonesPerVertex, err := reader.cursor.u16()
		if err != nil {
			return fmt.Errorf("partition %d bones-per-vertex: %w", partitionIndex, err)
		}
		if err := reader.skipMul(uint64(numBones), 2, fmt.Sprintf("partition %d bones", partitionIndex)); err != nil {
			return err
		}
		hasVertexMap, err := reader.readOptionalPartitionBool(fmt.Sprintf("partition %d vertex-map present", partitionIndex))
		if err != nil {
			return err
		}
		if hasVertexMap {
			if err := reader.skipMul(uint64(numVertices), 2, fmt.Sprintf("partition %d vertex map", partitionIndex)); err != nil {
				return err
			}
		}
		hasWeights, err := reader.readOptionalPartitionBool(fmt.Sprintf("partition %d weights present", partitionIndex))
		if err != nil {
			return err
		}
		if hasWeights {
			if err := reader.skipMul(
				uint64(numVertices)*uint64(bonesPerVertex),
				4,
				fmt.Sprintf("partition %d weights", partitionIndex),
			); err != nil {
				return err
			}
		}
		if uint64(numStrips)*2 > uint64(reader.cursor.remaining()) {
			return io.ErrUnexpectedEOF
		}
		stripLengths := make([]uint16, int(numStrips))
		for stripIndex := range stripLengths {
			stripLengths[stripIndex], err = reader.cursor.u16()
			if err != nil {
				return fmt.Errorf("partition %d strip %d length: %w", partitionIndex, stripIndex, err)
			}
		}
		hasTriangles, err := reader.readOptionalPartitionBool(fmt.Sprintf("partition %d triangle/strip data present", partitionIndex))
		if err != nil {
			return err
		}
		if hasTriangles {
			if numStrips != 0 {
				for stripIndex, length := range stripLengths {
					if err := reader.skipMul(
						uint64(length),
						2,
						fmt.Sprintf("partition %d strip %d", partitionIndex, stripIndex),
					); err != nil {
						return err
					}
				}
			} else if err := reader.skipMul(
				uint64(numTriangles)*3,
				2,
				fmt.Sprintf("partition %d triangles", partitionIndex),
			); err != nil {
				return err
			}
		}
		hasBoneIndices, err := reader.readBool(fmt.Sprintf("partition %d bone indices present", partitionIndex))
		if err != nil {
			return err
		}
		if hasBoneIndices {
			if err := reader.skipMul(
				uint64(numVertices)*uint64(bonesPerVertex),
				1,
				fmt.Sprintf("partition %d bone indices", partitionIndex),
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func (reader *nifRecordReader) readRef(role string) error {
	offset := reader.cursor.offset
	value, err := reader.cursor.i32()
	if err != nil {
		return fmt.Errorf("%s ref: %w", role, err)
	}
	if value < -1 {
		return fmt.Errorf("%s ref has invalid raw index %d", role, value)
	}
	if offset > int(^uint32(0)) {
		return errors.New("reference offset exceeds uint32")
	}
	reader.references = append(reader.references, NIFRawReference{
		Role:   role,
		Offset: uint32(offset),
		Value:  value,
	})
	return nil
}

func (r *nifRecordReader) referenceValue(role string) (int32, error) {
	if err := r.readRef(role); err != nil {
		return -1, err
	}
	return r.references[len(r.references)-1].Value, nil
}

func (reader *nifRecordReader) readRefList32(role string) error {
	count, err := reader.cursor.u32()
	if err != nil {
		return fmt.Errorf("%s ref count: %w", role, err)
	}
	if uint64(count)*4 > uint64(reader.cursor.remaining()) {
		return io.ErrUnexpectedEOF
	}
	for index := uint32(0); index < count; index++ {
		if err := reader.readRef(fmt.Sprintf("%s[%d]", role, index)); err != nil {
			return err
		}
	}
	return nil
}

func (reader *nifRecordReader) readBool(label string) (bool, error) {
	value, err := reader.cursor.u8()
	if err != nil {
		return false, fmt.Errorf("%s: %w", label, err)
	}
	if value > 1 {
		return false, fmt.Errorf("%s bool = %d", label, value)
	}
	return value != 0, nil
}

func (reader *nifRecordReader) skip(size int, label string) error {
	start := reader.cursor.offset
	bytes, err := reader.cursor.take(size)
	if err != nil {
		return fmt.Errorf("%s (%d bytes): %w", label, size, err)
	}
	reader.wireFields = append(reader.wireFields, NIFWireField{Name: label, Offset: uint32(start), Data: bytes})
	return nil
}

func (reader *nifRecordReader) skipMul(count uint64, width uint64, label string) error {
	if count == 0 || width == 0 {
		return nil
	}
	size := count * width
	if size/width != count || size > uint64(^uint(0)>>1) {
		return fmt.Errorf("%s byte size overflow: count=%d width=%d", label, count, width)
	}
	if uint64(reader.cursor.remaining()) < size {
		return fmt.Errorf("%s needs %d bytes, only %d remain: %w", label, size, reader.cursor.remaining(), io.ErrUnexpectedEOF)
	}
	return reader.skip(int(size), label)
}

func (reader *nifRecordReader) readOptionalPartitionBool(label string) (bool, error) {
	if reader.version < 0x0a010000 {
		return true, nil
	}
	return reader.readBool(label)
}
