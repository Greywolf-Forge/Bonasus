//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type UnitDrawSource struct {
	Present            bool
	DegradedPrefix     bool `json:",omitempty"`
	Segment            int
	SourceKey          int32
	Serial, Generation uint64
	Member, ViewIndex  int
	Parent             bool
	OrdinaryEffect     bool
	WorldFlag          bool
	FlagRoot           int
	EffectRoot         int
	EffectSource       string                                  `json:",omitempty"`
	GeneratedEffect    presentation.GeneratedModelRootIdentity `json:",omitzero"`
	ParentRole         presentation.UnitCurrentParentRole
}

type UnitPaletteSample struct {
	Incarnation               uint32
	Serial, Generation, Frame uint64
	MemberOrdinal             int
	Path                      int32
	Time, PoseTime            float32
	Source                    string
	ViewRoot                  int
	Shape                     uint32
	Partition                 int
	Shadow, BoneMatrix        bool
	BoneCount                 uint16
	Vertices, Triangles       uint16
	Bones                     []uint16
	GeometryWorld             lsystem.DefinitionTransform
	Words                     []uint32
}

type UnitGeometrySample struct {
	Draw                UnitDrawSource
	Source              string
	ViewRoot            int
	Shape               uint32
	Partition           int
	Rigid, Shadow       bool
	Vertices, Triangles int
	Path                int32
	Time, PoseTime      float32
	Palette             *UnitPaletteSample `json:",omitempty"`
}

type UnitProgramSelection struct {
	Selected, Initialized, DefaultRequested bool
	Implementation, AuthoredImplementation  uint32
	HasTechnique, HasDeclaration            bool
	ShapeBCRead, ShapeBCPresent             bool
	DescriptorRead, BaseDescriptor          bool
	Descriptor                              nap.CurrentShaderDescriptor
}

type UnitProgramMap struct {
	Enabled, HasTransform bool
	SourceTextureRaw      int32
	Clamp, Filter, UVSet  uint32
}

type UnitProgramFailure struct {
	Draw                            UnitDrawSource
	Source, Reason                  string
	View                            nap.CurrentView
	Object                          uint32
	Shadow                          bool
	RenderClass                     int
	Path                            int32
	TimeBits, PoseTimeBits          uint32
	BCPresent, B8Present            bool
	Selection                       UnitProgramSelection
	PartitionStatus, AssetRefStatus string
	AssetRef                        nap.AssetRef
	Name, Shader, SkinIssue         string
	ShaderImplementation            int32
	Coordinates                     nap.ShapeCoordinates
	Bones, Positions, Normals       int
	DataRecord                      uint32
	Vertices, Triangles             uint16
	DataFlags, ConsistencyType      uint16
	KeepFlags, CompressFlags        uint8
	UVSets                          int
	MaterialPresent                 bool

	MaterialWords                 [14]uint32
	VertexModePresent             bool
	VertexMode                    nap.VertexColorMode
	AlphaPresent, SpecularPresent bool
	AlphaFlags, SpecularFlags     uint16
	AlphaThreshold                uint8
	TexturingPresent              bool
	ApplyMode                     uint32
	ShaderTextures                int
	Maps                          []UnitProgramMap
}

func (a *UnitDrawAttempt) recordProgramFailure(view presentation.UnitCurrentView, member presentation.UnitCurrentMember, shape *nap.RestShape, bcPresent, b8Present bool, selection UnitProgramSelection, err error) {
	if a == nil || a.ProgramFailure != nil || err == nil {
		return
	}
	v := &UnitProgramFailure{
		Draw: a.FailureSource, Source: view.Source, Reason: err.Error(),
		View: view.View, Object: shape.Object, Shadow: view.Shadow,
		RenderClass: member.RenderClass, Path: member.Path,
		TimeBits: math.Float32bits(member.Time), PoseTimeBits: math.Float32bits(member.PoseTime),
		BCPresent: bcPresent, B8Present: b8Present, Selection: selection,
		PartitionStatus: "NOT_REACHED", AssetRefStatus: "NOT_PUBLISHED", AssetRef: view.AssetRef,
		Name: shape.Name, Shader: shape.Shader, SkinIssue: shape.SkinIssue,
		ShaderImplementation: shape.ShaderImplementation, Coordinates: shape.Coordinates,
		Bones: shape.Bones, Positions: len(shape.Positions), Normals: len(shape.Normals),
		DataRecord: shape.Data.RecordIndex, Vertices: shape.Data.VertexCount, Triangles: shape.Data.TriangleCount,
		DataFlags: shape.Data.DataFlags, ConsistencyType: shape.Data.ConsistencyType,
		KeepFlags: shape.Data.KeepFlags, CompressFlags: shape.Data.CompressFlags, UVSets: len(shape.Data.UVSets),
	}
	if view.AssetRef != (nap.AssetRef{}) {
		v.AssetRefStatus = "CARRIED_FROM_ACQUIRE"
	}
	if m := shape.Material; m != nil {
		v.MaterialPresent = true
		for i, word := range [14]float32{m.Ambient.X, m.Ambient.Y, m.Ambient.Z, m.Diffuse.X, m.Diffuse.Y, m.Diffuse.Z, m.Specular.X, m.Specular.Y, m.Specular.Z, m.Emissive.X, m.Emissive.Y, m.Emissive.Z, m.Glossiness, m.Alpha} {
			v.MaterialWords[i] = math.Float32bits(word)
		}
	}
	if mode := shape.Raster.Vertex; mode != nil {
		v.VertexModePresent, v.VertexMode = true, *mode
	}
	if alpha := shape.Alpha; alpha != nil {
		v.AlphaPresent, v.AlphaFlags, v.AlphaThreshold = true, alpha.Flags, alpha.Threshold
	}
	if specular := shape.Specular; specular != nil {
		v.SpecularPresent, v.SpecularFlags = true, specular.Flags
	}
	if texturing := shape.Texturing; texturing != nil {
		v.TexturingPresent, v.ApplyMode, v.ShaderTextures = true, texturing.ApplyMode, len(texturing.ShaderTextures)
		v.Maps = make([]UnitProgramMap, len(texturing.Textures))
		for i, m := range texturing.Textures {
			v.Maps[i] = UnitProgramMap{
				Enabled: m.Enabled, HasTransform: m.HasTransform, SourceTextureRaw: m.SourceTexture,
				Clamp: m.Clamp, Filter: m.Filter, UVSet: m.UVSet,
			}
		}
	}
	a.ProgramFailure = v
}

type UnitDrawAttempt struct {
	HiddenUnitFigures    int `json:",omitempty"`
	ReturningUnitFigures int `json:",omitempty"`
	ReusedUnitFigures    int `json:",omitempty"`
	PoseFigures          int `json:",omitempty"`
	PosePalettes         int `json:",omitempty"`
	PoseStreamPalettes   int `json:",omitempty"`
	SkinStreamUploads    int `json:",omitempty"`
	SkinStreamBytes      int `json:",omitempty"`
	PoseGPURigids        int `json:",omitempty"`
	PoseRigids           int `json:",omitempty"`
	GlossInstances       int `json:",omitempty"`
	SkinBatches          int `json:",omitempty"`
	SkinInstances        int `json:",omitempty"`
	SkinBatchBuilds      int `json:",omitempty"`
	SkinBatchResizes     int `json:",omitempty"`
	HiddenSkinBatches    int `json:",omitempty"`
	ReturningSkinBatches int `json:",omitempty"`

	TextureErrors                                []UnitTextureError `json:",omitempty"`
	Incarnation                                  uint32
	Ordinal                                      uint64
	Applied, Complete, Stopped, Timed            bool
	Segments, ReachedSegments, CompletedSegments int
	Figures, Shapes, Triangles, PartialMessages  int
	UnitPacketShapes                             int    `json:",omitempty"`
	UnitCPUSkinShapes                            int    `json:",omitempty"`
	FirstPartial                                 string `json:",omitempty"`
	Degraded, DegradedPrefixSegments             int
	SkippedDegradedSegments                      int
	Refusals                                     []UnitDrawRefusal `json:",omitempty"`
	FirstRefusal                                 *UnitDrawRefusal  `json:",omitempty"`
	FailureSource                                UnitDrawSource
	FailureViewSource                            string                       `json:",omitempty"`
	ProgramFailure                               *UnitProgramFailure          `json:",omitempty"`
	FailureReason, Error                         string                       `json:",omitempty"`
	Palettes                                     []UnitPaletteSample          `json:",omitempty"`
	Geometry                                     []UnitGeometrySample         `json:",omitempty"`
	GeometryTruncated                            bool                         `json:",omitempty"`
	OrdinaryTextureBindings                      []UnitOrdinaryTextureBinding `json:",omitempty"`
	captureOrdinaryTextures                      bool
	ordinaryTextureSegmentStart                  int
	capturePalettes                              bool
	geometryBodies                               [][2]uint64
}

func (a *UnitDrawAttempt) recordPalette(sample UnitPaletteSample, words []uint32, bones []uint16) {
	if len(a.Palettes) >= 4 {
		return
	}
	for _, prior := range a.Palettes {
		if prior.Incarnation == sample.Incarnation && prior.Serial == sample.Serial && prior.Generation == sample.Generation {
			return
		}
	}
	sample.Words = append([]uint32(nil), words...)
	sample.Bones = append([]uint16(nil), bones...)
	a.Palettes = append(a.Palettes, sample)
}

func (a *UnitDrawAttempt) recordGeometry(sample UnitGeometrySample) {
	if a == nil || !a.capturePalettes {
		return
	}
	sample.Draw = a.FailureSource
	body := [2]uint64{sample.Draw.Serial, sample.Draw.Generation}
	found := false
	for _, prior := range a.geometryBodies {
		if prior == body {
			found = true
			break
		}
	}
	if !found {
		if len(a.geometryBodies) == 4 {
			a.GeometryTruncated = true
			return
		}
		a.geometryBodies = append(a.geometryBodies, body)
	}
	if sample.Palette != nil {
		palette := *sample.Palette
		palette.Words = append([]uint32(nil), palette.Words...)
		palette.Bones = append([]uint16(nil), palette.Bones...)
		sample.Palette = &palette
	}
	a.Geometry = append(a.Geometry, sample)
}

func (a *UnitDrawAttempt) reach(index int, segment presentation.UnitCurrentDrawSegment) {
	if a.captureOrdinaryTextures {
		a.ordinaryTextureSegmentStart = len(a.OrdinaryTextureBindings)
	}
	a.ReachedSegments++
	if a.Degraded != 0 {
		a.DegradedPrefixSegments++
	}
	a.FailureViewSource = ""
	a.FailureSource = UnitDrawSource{
		DegradedPrefix: a.Degraded != 0,
		Present:        true, Segment: index, SourceKey: segment.SourceKey,
		Serial: segment.Serial, Generation: segment.Generation,
		Member: segment.Member.Ordinal, ViewIndex: segment.ViewIndex,
	}
	if segment.Flag != nil {
		a.FailureSource.WorldFlag = true
		if current := segment.Flag.State.Current; current != nil {
			a.FailureSource.FlagRoot = current.Outer
		} else if packet := segment.Flag.Packet; packet != nil {
			if header, err := packet.Header(); err == nil {
				a.FailureSource.FlagRoot = header.Outer
			}
		}
	}
	if segment.Parent != nil {
		a.FailureSource.Parent, a.FailureSource.ParentRole = true, segment.Parent.Role
	}
	if segment.Effect != nil {
		a.FailureSource.OrdinaryEffect = true
		a.FailureSource.EffectRoot = segment.Effect.RootView().Root
		a.FailureSource.EffectSource = segment.Effect.Source()
		a.FailureSource.GeneratedEffect = segment.Effect.GeneratedRoot
	}
}

func (a *UnitDrawAttempt) completeSegment() {

	if a.captureOrdinaryTextures && a.FailureSource.Present {
		for index := a.ordinaryTextureSegmentStart; index < len(a.OrdinaryTextureBindings); index++ {
			sample := &a.OrdinaryTextureBindings[index]
			if sample.Draw == a.FailureSource {
				sample.SegmentComplete = true
			}
		}
	}
	a.CompletedSegments++
	a.FailureViewSource = ""
	a.FailureSource = UnitDrawSource{}
}

func (a *UnitDrawAttempt) addFigure(row UnitFigureReport) {
	a.Figures++
	a.Shapes += row.Shapes
	a.Triangles += row.Triangles
	a.PartialMessages += len(row.Partial)
	if a.FirstPartial == "" && len(row.Partial) != 0 {
		a.FirstPartial = row.Partial[0]
	}
}

func (a *UnitDrawAttempt) finish(applied bool, err error) {
	a.Applied = applied
	if err != nil {
		a.Stopped, a.Error = true, err.Error()
		if a.FailureReason == "" {
			a.FailureReason = a.Error
		}
	}
	a.Complete = applied && err == nil && !a.Stopped && a.Degraded == 0 && a.PartialMessages == 0 && a.CompletedSegments == a.Segments
}

func (w *Window) UnitDrawSnapshot() UnitDrawWork { return w.unitDrawWork }
