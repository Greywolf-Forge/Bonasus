// SPDX-License-Identifier: MIT

package nap

import "fmt"

type NIFObjectNETRaw struct {
	Name       string
	ExtraData  []int32
	Controller int32
}

type NIFZBufferPropertyRaw struct {
	Flags        uint16
	TestFunction uint32
}

type NIFVertexColorPropertyRaw struct {
	Flags        uint16
	VertexMode   uint32
	LightingMode uint32
}

type NIFSpecularPropertyRaw struct {
	Flags uint16
}

type NIFAlphaPropertyRaw struct {
	current   *currentPropertyLifetime
	Flags     uint16
	Threshold uint8
}

func (a *NIFAlphaPropertyRaw) deviceAlpha() *NIFAlphaPropertyRaw {
	if a == nil {
		return nil
	}
	flags := a.Flags
	for _, shift := range [2]uint{1, 5} {
		switch flags >> shift & 15 {
		case 8:
			flags &^= 15 << shift
		case 9:
			flags = flags&^(15<<shift) | 1<<shift
		}
	}
	if flags == a.Flags {
		return a
	}
	value := *a
	value.Flags = flags
	return &value
}

func (a *NIFAlphaPropertyRaw) withoutSorter() *NIFAlphaPropertyRaw {
	if a == nil || a.Flags&0x2000 != 0 {
		return a
	}
	value := *a
	value.Flags |= 0x2000
	return &value
}

type NIFMaterialPropertyRaw struct {
	current     *currentPropertyLifetime
	LegacyFlags uint16
	Ambient     NIFVec3
	Diffuse     NIFVec3
	Specular    NIFVec3
	Emissive    NIFVec3
	Glossiness  float32
	Alpha       float32
}

type NIFTextureTransformRaw struct {
	current  currentTextureTransformState
	Offset   NIFVec2
	Scale    NIFVec2
	Rotation float32
	Method   uint32
	Origin   NIFVec2
}

type NIFTextureDescriptorRaw struct {
	currentMap              *currentTextureMapLifetime
	mapFlags, mapFlagsKnown uint16
	mapFlagsObserved        bool
	LegacyUnknown           uint16
	LegacyPS2               [2]uint16
	Enabled                 bool
	SourceTexture           int32
	Clamp                   uint32
	Filter                  uint32
	UVSet                   uint32
	HasTransform            bool
	Transform               NIFTextureTransformRaw

	unitSource *UnitTextureSource

	currentSource          *CurrentTextureSlot
	sourceObservation      *CurrentSourceTextureObservation
	knownSourceObservation *CurrentSourceTextureKnownObservation
	renderedObservation    *CurrentRenderedTextureObservation
	directObservation      *CurrentDirect3DTextureObservation
	sourceObserved         bool

	sourcePublicationErr error
}

type NIFShaderTextureRaw struct {
	Texture  NIFTextureDescriptorRaw
	ShaderID uint32
}

type NIFTexturingPropertyRaw struct {
	current        *currentPropertyLifetime
	LegacyFlags    uint16
	ApplyMode      uint32
	Textures       []NIFTextureDescriptorRaw
	EnvMapLumaBias NIFVec2
	BumpMapMatrix  NIFVec4
	ShaderTextures []NIFShaderTextureRaw
}

type NIFStencilPropertyRaw struct {
	LegacyFlags  uint16
	Enabled      bool
	TestFunction uint32
	StencilRef   uint32
	StencilMask  uint32
	FailAction   uint32
	ZFailAction  uint32
	PassAction   uint32
	DrawMode     uint32
}

type NIFWireframePropertyRaw struct {
	RawEnable uint16
	Enabled   bool
}

type NIFPropertyRaw struct {
	RecordIndex uint32
	Type        string
	Object      NIFObjectNETRaw

	ZBuffer     *NIFZBufferPropertyRaw
	VertexColor *NIFVertexColorPropertyRaw
	Texturing   *NIFTexturingPropertyRaw
	Alpha       *NIFAlphaPropertyRaw
	Material    *NIFMaterialPropertyRaw
	Stencil     *NIFStencilPropertyRaw
	Wireframe   *NIFWireframePropertyRaw
	Specular    *NIFSpecularPropertyRaw
}

func DecodeNIFPropertyRaw(
	data []byte,
	header NIFContainerHeader,
	record NIFRecordRange,
) (NIFPropertyRaw, error) {
	if _, ok := admittedNIFContainerProfiles[header.VersionCode]; !ok {
		return NIFPropertyRaw{}, fmt.Errorf("unsupported NIF version or record: %s", "M1C property profile "+header.Version)
	}
	switch record.Type {
	case "NiZBufferProperty",
		"NiVertexColorProperty",
		"NiSpecularProperty",
		"NiTexturingProperty",
		"NiAlphaProperty",
		"NiMaterialProperty",
		"NiStencilProperty",
		"NiWireframeProperty":
	default:
		return NIFPropertyRaw{}, fmt.Errorf(
			"record %d type %s is not an admitted M1C property",
			record.Index,
			record.Type,
		)
	}
	if record.End <= record.Start || uint64(record.End) > uint64(len(data)) {
		return NIFPropertyRaw{}, fmt.Errorf(
			"record %d has invalid range [%d,%d) for file size %d",
			record.Index,
			record.Start,
			record.End,
			len(data),
		)
	}

	cursor := nifPayload{data: data[record.Start:record.End]}
	object, err := decodeNIFObjectNETRaw(&cursor, header)
	if err != nil {
		return NIFPropertyRaw{}, err
	}
	raw := NIFPropertyRaw{
		RecordIndex: record.Index,
		Type:        record.Type,
		Object:      object,
	}

	switch record.Type {
	case "NiSpecularProperty":
		flags, e := cursor.u16()
		if e != nil {
			return NIFPropertyRaw{}, fmt.Errorf("specular flags: %w", e)
		}
		raw.Specular = &NIFSpecularPropertyRaw{Flags: flags}

	case "NiZBufferProperty":
		value := NIFZBufferPropertyRaw{}
		if value.Flags, err = cursor.u16(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("z-buffer flags: %w", err)
		}
		if header.VersionCode >= 0x04010005 {
			if value.TestFunction, err = cursor.u32(); err != nil {
				return NIFPropertyRaw{}, fmt.Errorf("z-buffer test function: %w", err)
			}
		}
		raw.ZBuffer = &value

	case "NiVertexColorProperty":
		value := NIFVertexColorPropertyRaw{}
		if value.Flags, err = cursor.u16(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("vertex-color flags: %w", err)
		}
		if value.VertexMode, err = cursor.u32(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("vertex mode: %w", err)
		}
		if value.LightingMode, err = cursor.u32(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("lighting mode: %w", err)
		}
		raw.VertexColor = &value

	case "NiAlphaProperty":
		value := NIFAlphaPropertyRaw{}
		if value.Flags, err = cursor.u16(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("alpha flags: %w", err)
		}
		if value.Threshold, err = cursor.u8(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("alpha threshold: %w", err)
		}
		raw.Alpha = &value

	case "NiMaterialProperty":
		value := NIFMaterialPropertyRaw{}
		if header.VersionCode < 0x0a000102 {
			if value.LegacyFlags, err = cursor.u16(); err != nil {
				return raw, err
			}
		}
		if value.Ambient, err = readNIFVec3(&cursor); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("material ambient: %w", err)
		}
		if value.Diffuse, err = readNIFVec3(&cursor); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("material diffuse: %w", err)
		}
		if value.Specular, err = readNIFVec3(&cursor); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("material specular: %w", err)
		}
		if value.Emissive, err = readNIFVec3(&cursor); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("material emissive: %w", err)
		}
		if value.Glossiness, err = readNIFFloat32(&cursor); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("material glossiness: %w", err)
		}
		if value.Alpha, err = readNIFFloat32(&cursor); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("material alpha: %w", err)
		}
		raw.Material = &value

	case "NiTexturingProperty":
		value, err := decodeNIFTexturingPropertyRaw(&cursor, header)
		if err != nil {
			return NIFPropertyRaw{}, err
		}
		raw.Texturing = &value

	case "NiStencilProperty":
		value := NIFStencilPropertyRaw{}
		if header.VersionCode < 0x0a000102 {
			if value.LegacyFlags, err = cursor.u16(); err != nil {
				return raw, err
			}
		}
		if value.Enabled, err = readNIFFlag(&cursor, "stencil enabled"); err != nil {
			return NIFPropertyRaw{}, err
		}
		if value.TestFunction, err = cursor.u32(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("stencil test function: %w", err)
		}
		if value.StencilRef, err = cursor.u32(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("stencil ref: %w", err)
		}
		if value.StencilMask, err = cursor.u32(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("stencil mask: %w", err)
		}
		if value.FailAction, err = cursor.u32(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("stencil fail action: %w", err)
		}
		if value.ZFailAction, err = cursor.u32(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("stencil z-fail action: %w", err)
		}
		if value.PassAction, err = cursor.u32(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("stencil pass action: %w", err)
		}
		if value.DrawMode, err = cursor.u32(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("stencil draw mode: %w", err)
		}
		raw.Stencil = &value

	case "NiWireframeProperty":
		value := NIFWireframePropertyRaw{}
		if value.RawEnable, err = cursor.u16(); err != nil {
			return NIFPropertyRaw{}, fmt.Errorf("wireframe enable: %w", err)
		}
		value.Enabled = value.RawEnable&1 != 0
		raw.Wireframe = &value
	}

	if cursor.remaining() != 0 {
		return NIFPropertyRaw{}, fmt.Errorf(
			"%s record %d left %d unconsumed bytes",
			record.Type,
			record.Index,
			cursor.remaining(),
		)
	}
	return raw, nil
}

func decodeNIFObjectNETRaw(
	cursor *nifPayload,
	header NIFContainerHeader,
) (NIFObjectNETRaw, error) {
	name, err := cursor.sizedString()
	if err != nil {
		return NIFObjectNETRaw{}, fmt.Errorf("object name: %w", err)
	}
	if header.VersionCode < 0x0a000100 {
		first, err := readNIFRecordReference(cursor, header, "extra-next")
		if err != nil {
			return NIFObjectNETRaw{}, err
		}
		controller, err := readNIFRecordReference(cursor, header, "controller")
		if err != nil {
			return NIFObjectNETRaw{}, err
		}
		v := NIFObjectNETRaw{Name: name, Controller: controller}
		if first >= 0 {
			v.ExtraData = []int32{first}
		}
		return v, nil
	}
	count, err := cursor.u32()
	if err != nil {
		return NIFObjectNETRaw{}, fmt.Errorf("extra-data count: %w", err)
	}
	if uint64(count)*4 > uint64(cursor.remaining()) {
		return NIFObjectNETRaw{}, fmt.Errorf("NIF count %d exceeds remaining bytes", count)
	}
	raw := NIFObjectNETRaw{
		Name:       name,
		ExtraData:  make([]int32, int(count)),
		Controller: -1,
	}
	for index := range raw.ExtraData {
		raw.ExtraData[index], err = readNIFRecordReference(cursor, header, fmt.Sprintf("extra-data[%d]", index))
		if err != nil {
			return NIFObjectNETRaw{}, err
		}
	}
	raw.Controller, err = readNIFRecordReference(cursor, header, "controller")
	if err != nil {
		return NIFObjectNETRaw{}, err
	}
	return raw, nil
}

func decodeNIFTexturingPropertyRaw(cursor *nifPayload, header NIFContainerHeader) (NIFTexturingPropertyRaw, error) {
	reader := nifRecordReader{cursor: cursor, version: header.VersionCode, recordCount: header.RecordCount}
	return reader.readTexturingPayload(nil)
}

func readNIFRecordReference(
	cursor *nifPayload,
	header NIFContainerHeader,
	label string,
) (int32, error) {
	value, err := cursor.i32()
	if err != nil {
		return 0, fmt.Errorf("%s ref: %w", label, err)
	}
	if value < -1 || value >= 0 && uint32(value) >= header.RecordCount {
		return 0, fmt.Errorf(
			"%s ref %d outside record count %d",
			label,
			value,
			header.RecordCount,
		)
	}
	return value, nil
}
