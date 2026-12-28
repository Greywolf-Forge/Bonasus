// SPDX-License-Identifier: MIT

package nap

import (
	"fmt"
	"io"
	"math"
)

type NIFWireField struct {
	Name   string
	Offset uint32
	Data   []byte
}
type NIFSourceRecord struct {
	Velocity      *NIFVec3
	Bounds        *NIFBoundingVolume
	Collision     *NIFCollisionData
	PixelData     *NIFPixelData
	Palette       *NIFPixelPalette
	Texture       *NIFSourceTexture
	Extra         *NIFExtraData
	LOD           *NIFLODSource
	Geometry      *NIFGeometryDataRaw
	Property      *NIFPropertyRaw
	TriShape      *NIFTriShapeDataRaw
	TriStrips     *NIFTriStripsDataRaw
	SkinInstance  *NIFSkinInstanceRaw
	SkinData      *NIFSkinDataRaw
	SkinPartition *NIFSkinPartitionRaw
	PropertyFlags *uint16
	FogDepth      *float32
	FogColor      *NIFVec3
}
type NIFBoundingVolume struct {
	Type                  uint32
	Center, Axis, Extents NIFVec3
	Axes                  NIFMatrix3Raw
	Radius, Extent        float32
	Plane                 NIFVec4
	Children              []*NIFBoundingVolume
}
type NIFCollisionData struct {
	Target                         int32
	PropagationMode, CollisionMode uint32
	HasCollisionMode               bool
	HasBounds                      bool
	Bounds                         *NIFBoundingVolume
}
type NIFPixelChannel struct {
	Type, Convention uint32
	Bits             uint8
	Signed           bool
}
type NIFMipMap struct{ Width, Height, Offset uint32 }
type NIFPixelData struct {
	Format                             uint32
	Masks                              [4]uint32
	BitsPerPixel                       uint32
	FastCompare                        [8]byte
	RendererHint, ExtraData, Tiling    uint32
	Flags                              uint8
	Channels                           [4]NIFPixelChannel
	Palette                            int32
	BytesPerPixel, BytesPerFace, Faces uint32
	MipMaps                            []NIFMipMap
	Pixels                             []byte
}
type NIFPixelPalette struct {
	HasAlpha uint8
	Entries  [][4]byte
}
type NIFSourceTexture struct {
	External                               bool
	File                                   string
	PixelData                              int32
	LegacyInternal                         uint8
	PixelLayout, MipMapFormat, AlphaFormat uint32
	Static                                 uint8
	DirectRender                           bool
}
type NIFExtraData struct {
	Name        string
	Next        int32
	LegacyBytes uint32
	Integer     uint32
	Boolean     uint8
	Color       NIFVec4
	Float       float32
	Floats      []float32
	Integers    []uint32
	Text        string
	Strings     []string
	Binary      []byte
}
type NIFLODRange struct{ Near, Far float32 }
type NIFLODSource struct {
	Flags               uint16
	ActiveChild         uint32
	Data                int32
	Center, WorldCenter NIFVec3
	Radius, WorldRadius float32
	Ranges              []NIFLODRange
	ScreenProportions   []float32
}

func (r *nifRecordReader) sourceInfo() *NIFSourceRecord {
	if r.source == nil {
		r.source = new(NIFSourceRecord)
	}
	return r.source
}

type nifFields struct {
	r   *nifRecordReader
	err error
}

func (f *nifFields) byte() (v uint8) {
	if f.err == nil {
		v, f.err = f.r.cursor.u8()
	}
	return
}
func (f *nifFields) half() (v uint16) {
	if f.err == nil {
		v, f.err = f.r.cursor.u16()
	}
	return
}
func (f *nifFields) word() (v uint32) {
	if f.err == nil {
		v, f.err = f.r.cursor.u32()
	}
	return
}
func (f *nifFields) float() float32 { return math.Float32frombits(f.word()) }
func (f *nifFields) vec3() NIFVec3  { return NIFVec3{f.float(), f.float(), f.float()} }
func (f *nifFields) vec4() NIFVec4  { return NIFVec4{f.float(), f.float(), f.float(), f.float()} }
func (f *nifFields) flag() (v bool) {
	if f.err == nil {
		v, f.err = f.r.readBool("source flag")
	}
	return
}
func (f *nifFields) text() (v string) {
	if f.err == nil {
		v, f.err = f.r.cursor.sizedString()
	}
	return
}
func (f *nifFields) ref(role string) (v int32) {
	v = -1
	if f.err == nil {
		v, f.err = f.r.referenceValue(role)
	}
	return
}
func (f *nifFields) fits(n uint64, width uint64) bool {
	if f.err != nil {
		return false
	}
	if width != 0 && n > uint64(f.r.cursor.remaining())/width {
		f.err = io.ErrUnexpectedEOF
		return false
	}
	return true
}
func (f *nifFields) bytes(n uint64) (v []byte) {
	if f.fits(n, 1) {
		v, f.err = f.r.cursor.take(int(n))
		if f.err == nil {
			v = append([]byte(nil), v...)
		}
	}
	return
}

func (r *nifRecordReader) readBoundingVolume() (*NIFBoundingVolume, error) {

	root := new(NIFBoundingVolume)
	pending := []*NIFBoundingVolume{root}
	f := nifFields{r: r}
	for len(pending) > 0 && f.err == nil {
		b := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		b.Type = f.word()
		switch b.Type {
		case 0:
			b.Center = f.vec3()
			b.Radius = f.float()
		case 1:
			b.Center = f.vec3()
			for i := range b.Axes {
				b.Axes[i] = f.float()
			}
			b.Extents = f.vec3()
		case 2:
			b.Center = f.vec3()
			b.Axis = f.vec3()
			b.Extent = f.float()
			b.Radius = f.float()
		case 4:
			n := f.word()
			if !f.fits(uint64(n)+uint64(len(pending)), 4) {
				break
			}
			b.Children = make([]*NIFBoundingVolume, int(n))
			for i := range b.Children {
				b.Children[i] = new(NIFBoundingVolume)
			}
			for i := len(b.Children) - 1; i >= 0; i-- {
				pending = append(pending, b.Children[i])
			}
		case 5:
			b.Plane = f.vec4()
			b.Center = f.vec3()
		case 0xffffffff:
		default:
			f.err = fmt.Errorf("unsupported bounding volume type %d", b.Type)
		}
	}
	return root, f.err
}

func (r *nifRecordReader) readSourceRecord(kind string) error {
	f := nifFields{r: r}
	switch kind {
	case "NiCollisionObject", "NiCollisionData":
		v := &NIFCollisionData{Target: f.ref("collision-target")}
		r.sourceInfo().Collision = v
		if kind == "NiCollisionObject" {
			return f.err
		}
		v.PropagationMode = f.word()
		if r.version >= 0x0a010000 {
			v.HasCollisionMode = true
			v.CollisionMode = f.word()
		}
		v.HasBounds = f.flag()
		if f.err == nil && v.HasBounds {
			v.Bounds, f.err = r.readBoundingVolume()
		}
	case "NiSourceTexture":
		if e := r.readNiObjectNET(); e != nil {
			return e
		}
		t, err := r.beginTextureLoad()
		if err != nil {
			return err
		}
		v := &NIFSourceTexture{PixelData: -1}
		r.sourceInfo().Texture = v

		v.External = f.byte() != 0
		legacyExternal := v.External && r.version < 0x0a000104
		if r.version >= 0x0a000104 || v.External {
			v.File = f.sourceTextureName(t)
			if v.External {
				r.externalTexture = v.File
			}
		} else {
			f.sourceStep(func() error { return r.textureLoadNullName(t) })
			v.LegacyInternal = f.byte()
		}
		count := uint32(0)
		if r.version >= 0x0a000104 || !v.External && v.LegacyInternal != 0 {
			count = 1
		}
		if legacyExternal {
			f.sourceStep(func() error {
				if t != nil {
					return t.dropPixels()
				}
				return nil
			})
		}
		f.sourceStep(func() error { return r.textureLoadMarker(t, count) })
		if count != 0 {
			v.PixelData = f.ref("pixel-data")
			f.sourceStep(func() error { return r.textureLoadPixelRef(t, v.PixelData) })
		}
		f.sourceStep(func() error { return r.textureLoadLookup(t, v.External) })
		v.PixelLayout = f.word()
		f.sourceStep(func() error {
			if t != nil {
				t.preferences.PixelLayout = v.PixelLayout
				if r.version < 0x0303000c && v.PixelLayout == 4 || r.version < 0x05000001 && v.PixelLayout == 5 {
					t.preferences.PixelLayout = 6
				}
			}
			return nil
		})
		v.MipMapFormat = f.word()
		f.sourceStep(func() error {
			if t != nil {
				t.preferences.MipMapFormat = v.MipMapFormat
			}
			return nil
		})
		v.AlphaFormat = f.word()
		f.sourceStep(func() error {
			if t != nil {
				t.preferences.AlphaFormat = v.AlphaFormat
			}
			return nil
		})
		v.Static = f.byte()
		f.sourceStep(func() error {
			if t != nil {
				t.static = v.Static != 0
			}
			return nil
		})
		if r.version >= 0x0a010067 {
			v.DirectRender = f.byte() != 0
			f.sourceStep(func() error {
				if t != nil {
					t.direct = v.DirectRender
				}
				return nil
			})
		}
		f.sourceStep(func() error { return r.finishTextureLoad(t) })
	case "NiPalette":
		var p *CurrentPixelPalette
		if r.sourceStream != nil {
			p = r.sourceStream.records[r.sourceRecord].palette
		}
		v := &NIFPixelPalette{HasAlpha: f.byte()}
		r.sourceInfo().Palette = v
		f.sourceStep(func() error {
			if p != nil {
				return p.loadSourceAlpha(v.HasAlpha)
			}
			return nil
		})
		n := f.word()
		f.sourceStep(func() error {
			if p != nil {
				return p.loadSourceCount(n)
			}
			return nil
		})
		raw := f.sourceBytes(uint64(n)*4, func(raw []byte) error {
			if p != nil {
				return p.loadSourceEntries(raw)
			}
			return nil
		})
		if f.err == nil {
			v.Entries = make([][4]byte, int(n))
			for i := range v.Entries {
				copy(v.Entries[i][:], raw[i*4:i*4+4])
			}
		}
		f.sourceStep(func() error {
			if p != nil {
				return p.finishSourceLoad()
			}
			return nil
		})
	case "NiPixelData":
		var p *CurrentPixelData
		if r.sourceStream != nil {
			p = r.sourceStream.records[r.sourceRecord].pixels
		}
		store := func(update func(*NIFPixelData)) {
			f.sourceStep(func() error {
				if p != nil {
					return p.loadSourceField(update)
				}
				return nil
			})
		}
		v := &NIFPixelData{Format: f.word()}
		r.sourceInfo().PixelData = v
		store(func(dst *NIFPixelData) { dst.Format = v.Format })
		if r.version < 0x0a030003 {
			for i := range v.Masks {
				v.Masks[i] = f.word()
			}
			v.BitsPerPixel = f.word()
			store(func(dst *NIFPixelData) { dst.BitsPerPixel = uint32(uint8(v.BitsPerPixel)) })
			for i := range v.FastCompare {
				v.FastCompare[i] = f.byte()
			}
			if r.version >= 0x0a00010b {
				v.Tiling = f.word()
			}
			f.sourceStep(func() error {
				if p != nil {
					return p.loadSourceLegacyFormat(*v)
				}
				return nil
			})
		} else {
			v.BitsPerPixel = uint32(f.byte())
			store(func(dst *NIFPixelData) { dst.BitsPerPixel = v.BitsPerPixel })
			v.RendererHint = f.word()
			store(func(dst *NIFPixelData) { dst.RendererHint = v.RendererHint })
			v.ExtraData = f.word()
			store(func(dst *NIFPixelData) { dst.ExtraData = v.ExtraData })
			v.Flags = f.byte()
			store(func(dst *NIFPixelData) { dst.Flags = v.Flags })
			v.Tiling = f.word()
			store(func(dst *NIFPixelData) { dst.Tiling = v.Tiling })
			for i := range v.Channels {
				v.Channels[i].Type = f.word()
				store(func(dst *NIFPixelData) { dst.Channels[i].Type = v.Channels[i].Type })
				v.Channels[i].Convention = f.word()
				store(func(dst *NIFPixelData) { dst.Channels[i].Convention = v.Channels[i].Convention })
				v.Channels[i].Bits = f.byte()
				store(func(dst *NIFPixelData) { dst.Channels[i].Bits = v.Channels[i].Bits })
				v.Channels[i].Signed = f.byte() != 0
				store(func(dst *NIFPixelData) { dst.Channels[i].Signed = v.Channels[i].Signed })
			}
		}
		v.Palette = f.ref("pixel-palette")
		f.sourceStep(func() error {
			if r.sourceStream != nil {
				e := &r.sourceStream.records[r.sourceRecord]
				e.paletteRef, e.paletteRefRead = v.Palette, true
			}
			return nil
		})
		n := f.word()
		f.sourceStep(func() error {
			if p != nil {
				return p.loadSourceMipCount(n)
			}
			return nil
		})
		v.BytesPerPixel = f.word()
		store(func(dst *NIFPixelData) { dst.BytesPerPixel = v.BytesPerPixel })
		if !f.fits(uint64(n), 12) {
			break
		}
		v.MipMaps = make([]NIFMipMap, int(n))
		for i := range v.MipMaps {
			v.MipMaps[i] = NIFMipMap{f.word(), f.word(), f.word()}
		}
		v.BytesPerFace = f.word()
		v.Faces = 1
		if r.version >= 0x0a030006 {
			v.Faces = f.word()
		}
		store(func(dst *NIFPixelData) { dst.Faces = v.Faces })
		f.sourceStep(func() error {
			if p != nil {
				return p.allocateSourceStorage(v.MipMaps, v.BytesPerFace)
			}
			return nil
		})
		v.Pixels = f.sourceBytes(uint64(v.BytesPerFace)*uint64(v.Faces), func(raw []byte) error {
			if p != nil {
				return p.loadSourcePixels(raw)
			}
			return nil
		})
		for i, m := range v.MipMaps {
			if f.err == nil && m.Offset > v.BytesPerFace {
				f.err = fmt.Errorf("mipmap %d offset %d beyond %d bytes per face", i, m.Offset, v.BytesPerFace)
			}
		}
	case "NiSwitchNode", "NiLODNode", "NiRangeLODData", "NiScreenLODData":
		v := &NIFLODSource{Data: -1}
		r.sourceInfo().LOD = v
		if kind == "NiSwitchNode" || kind == "NiLODNode" {
			if e := r.readNiNode(); e != nil {
				return e
			}
			if err := r.readCurrentSwitchFields(&f, v, kind); err != nil {
				return err
			}
			if kind == "NiSwitchNode" || r.version >= 0x0a00010c || r.sourceStream != nil {
				return f.err
			}
		}
		if kind == "NiRangeLODData" && r.sourceStream != nil {
			return r.readCurrentRangeLOD(&f, v)
		}
		v.Center = f.vec3()
		if kind == "NiScreenLODData" {
			v.Radius = f.float()
			v.WorldCenter = f.vec3()
			v.WorldRadius = f.float()
			n := f.word()
			if !f.fits(uint64(n), 4) {
				break
			}
			v.ScreenProportions = make([]float32, int(n))
			for i := range v.ScreenProportions {
				v.ScreenProportions[i] = f.float()
			}
		} else {
			n := f.word()
			if !f.fits(uint64(n), 8) {
				break
			}
			v.Ranges = make([]NIFLODRange, int(n))
			for i := range v.Ranges {
				v.Ranges[i] = NIFLODRange{f.float(), f.float()}
			}
		}
	default:
		return fmt.Errorf("unsupported source record %s", kind)
	}
	return f.err
}

func (r *nifRecordReader) readFlagProperty(kind string) error {
	if kind == "NiFogProperty" && r.sourceStream != nil {
		return r.readCurrentFogProperty()
	}
	if kind == "NiSpecularProperty" || kind == "NiDitherProperty" || kind == "NiWireframeProperty" || kind == "NiShadeProperty" {
		return r.readCurrentWordProperty(kind)
	}
	if e := r.readNiObjectNET(); e != nil {
		return e
	}
	f := nifFields{r: r}
	v := f.half()
	r.sourceInfo().PropertyFlags = &v
	if kind == "NiFogProperty" {
		depth := f.float()
		color := f.vec3()
		r.sourceInfo().FogDepth = &depth
		r.sourceInfo().FogColor = &color
	}
	return f.err
}

func retainDecodedSource(data []byte, h NIFContainerHeader, row *NIFRecordRange) error {
	info := func() *NIFSourceRecord {
		if row.Source == nil {
			row.Source = new(NIFSourceRecord)
		}
		return row.Source
	}
	switch row.Type {
	case "NiZBufferProperty", "NiVertexColorProperty", "NiSpecularProperty", "NiTexturingProperty", "NiAlphaProperty", "NiMaterialProperty", "NiStencilProperty", "NiWireframeProperty":
		v, e := DecodeNIFPropertyRaw(data, h, *row)
		if e != nil {
			return e
		}
		info().Property = &v
	case "NiTriShapeData":
		v, e := DecodeNIFTriShapeDataRaw(data, h, *row)
		if e != nil {
			return e
		}
		info().TriShape = &v
		info().Geometry = &v.NIFGeometryDataRaw
	case "NiTriStripsData":
		v, e := DecodeNIFTriStripsDataRaw(data, h, *row)
		if e != nil {
			return e
		}
		info().TriStrips = &v
		info().Geometry = &v.NIFGeometryDataRaw
	case "NiSkinInstance":
		v, e := DecodeNIFSkinInstanceRaw(data, h, *row)
		if e != nil {
			return e
		}
		info().SkinInstance = &v
	case "NiSkinData":
		v, e := DecodeNIFSkinDataRaw(data, h, *row)
		if e != nil {
			return e
		}
		info().SkinData = &v
	case "NiSkinPartition":
		v, e := DecodeNIFSkinPartitionRaw(data, h, *row)
		if e != nil {
			return e
		}
		info().SkinPartition = &v
	}
	return nil
}
