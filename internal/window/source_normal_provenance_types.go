//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

type SourceWindowRID uint64
type SourceViewportRID uint64
type SourceRenderTargetRID uint64
type SourceImageRID uint64
type SourceGroupRID uint64
type SourceRSMaterialRID uint64
type SourceRDTextureRID uint64
type SourceRDUniformSetRID uint64
type SourceRDShaderRID uint64
type SourceRDPipelineRID uint64

const sourceNormalProvenanceBackend = "forward-clustered-rd"
const sourceNormalFormatNamespace = "RD_DATA_FORMAT"

type SourceNormalProducerWrite struct {
	Known           bool
	Backend         string
	Context         uint64
	Owner           uint64
	Generation      int64
	ScopeToken      int64
	CommandOwner    uint64
	CommandFrame    int64
	CommandIndex    int64
	Texture         uint64
	View            uint64
	RDTexture       SourceRDTextureRID
	Tracker         uint64
	Mip             uint32
	Layer           uint32
	WindowViewport  SourceWindowRID
	Format          uint32
	FormatNamespace string
}

type SourceNormalDependencyEdge struct {
	FromCommandIndex int64
	ToCommandIndex   int64
	NodeIndex        int64
}

type SourceNormalSampleDependency struct {
	Known                bool
	DependencyAdded      bool
	CommandOwner         uint64
	CommandFrame         int64
	CommandIndex         int64
	ProducerCommandIndex int64
	DependencyNodeIndex  int64
	CommandStages        uint64
	Texture              uint64
	View                 uint64
	RDTexture            SourceRDTextureRID
	Tracker              uint64
	DependencyTracker    uint64
	WindowViewport       SourceWindowRID
	ConsumerViewport     SourceViewportRID
	ConsumerRenderTarget SourceRenderTargetRID
	UniformSet           SourceRDUniformSetRID
	UniformSetDriver     uint64
	Shader               SourceRDShaderRID
	ShaderDriver         uint64
	Pipeline             SourceRDPipelineRID
	PipelineDriver       uint64
	DrawIndex            int64
	Indirect             bool
	SetIndex             uint32
	Binding              uint32
	ArrayIndex           uint32
	Mip                  uint32
	Layer                uint32
	MipCount             uint32
	LayerCount           uint32
	Format               uint32
	Fallback             bool
	SameImage            bool
	FormatNamespace      string

	DependencyPathPresent  bool
	DependencyPathComplete bool
	DependencyPath         []SourceNormalDependencyEdge
}

type SourceNormalMaterialBindingEntry struct {
	Known           bool
	Binding         uint32
	ArrayIndex      uint32
	RDTexture       SourceRDTextureRID
	Texture         uint64
	View            uint64
	Tracker         uint64
	RootTracker     uint64
	Mip             uint32
	Layer           uint32
	MipCount        uint32
	LayerCount      uint32
	Format          uint32
	FormatNamespace string
	Fallback        bool
	ParameterName   string
}

type SourceNormalProvenance struct {
	Called, Known  bool
	Token          int64
	WindowViewport SourceWindowRID
	Group          SourceGroupRID
	Image          SourceImageRID
	Producer       SourceNormalProducerWrite
	Samples        []SourceNormalSampleDependency
}

type SourceNormalMaterialBinding struct {
	Called, Known, ExpectationOnly bool
	Material                       SourceRSMaterialRID
	Context, Owner                 uint64
	Generation, ScopeToken         int64
	CommandOwner                   uint64
	CommandFrame                   int64
	WindowViewport                 SourceWindowRID
	UniformSet                     SourceRDUniformSetRID
	UniformSetDriver               uint64
	LayoutFormat                   uint32
	LayoutShader                   SourceRDShaderRID
	SetIndex                       uint32
	Bindings                       []SourceNormalMaterialBindingEntry
}
