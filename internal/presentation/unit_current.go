// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

type UnitCurrentBody struct {
	Issue                     string `json:",omitempty"`
	Camera                    *WorldFrame
	PlotSize                  float32
	UnitLight                 *nap.CurrentLightCapture `json:"-"`
	MechLight                 *nap.CurrentLightCapture `json:"-"`
	Incarnation               uint32
	Serial, Generation, Frame uint64
	Members                   []UnitCurrentMember
}
type UnitCurrentMember struct {
	RestingOnLand      bool `json:",omitempty"`
	Ordinal, MeshGroup int
	RenderClass        int
	Visible, Cold      bool
	Spatial            UnitSpatialDescriptor
	Flags              uint32
	Path               int32
	Time, PoseTime     float32
	Views              []UnitCurrentView
	PrimaryColor       nap.UnitPrimaryColor
	ModelLight         nap.CurrentEffectProvenance `json:"-"`
	Issue              string                      `json:",omitempty"`
}
type UnitCurrentView struct {
	Cull             nap.CurrentCullProjection              `json:"-"`
	ShaderParameters *nap.CurrentShaderParameterObservation `json:"-"`
	ShaderGlobals    *nap.CurrentShaderGlobalObservation    `json:"-"`
	Tree             *nap.CurrentTree                       `json:"-"`
	Packet           *OrdinaryRenderPacket                  `json:"-"`
	View             nap.CurrentView
	Generated        *UnitCurrentGeneratedView
	Source           string
	AssetRef         nap.AssetRef
	Shadow           bool
}

type UnitCurrentGeneratedView struct {
	Root, Object int
	Packet       *UnitGeneratedTexturedRenderPacket `json:"-"`

	CanonicalSun nap.CurrentEffectProvenance `json:"-"`
}
