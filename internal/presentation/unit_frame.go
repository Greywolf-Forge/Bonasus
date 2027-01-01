// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

type UnitFrame struct {
	Incarnation         uint32
	Ordinal             uint64
	Delta               float32
	PlotSize            float32
	Camera              WorldFrame
	RenderInterfaceOnly bool
	CaptureWorld        bool

	ResidentTravel ViewTravel
}

type UnitFramePublication struct {
	Detail               MapDetail
	Clouds               *nap.GlobeClouds `json:",omitempty"`
	Launch               *WorldLaunch     `json:",omitempty"`
	Frame                UnitFrame
	TerrainPlanesVisible bool
	EngineTime           float32
	Water                *WaterUVObservation `json:",omitempty"`
	WaterSunDiffuse      *[3]float32         `json:",omitempty"`
	Reflection           *WaterSelection     `json:",omitempty"`
	Refraction           *WaterSelection     `json:",omitempty"`
	Bodies               []*UnitCurrentBody
	OrdinaryEffects      OrdinaryEffectLifetimes
	WorldFlags           WorldFlagLifetimes
	Views                []WorldFrame
	Exclusions           *SpatialExclusions `json:"-"`
	Draws                []UnitCurrentDrawSegment
	FogEffect            *nap.CurrentEffectObservation `json:"-"`
	Partial              []string                      `json:",omitempty"`
}

type UnitCurrentDrawSegment struct {
	SourceKey          int32
	Serial, Generation uint64
	Member             UnitCurrentMember
	Parent             *UnitCurrentParentDraw
	Effect             *OrdinaryEffectDraw
	Flag               *WorldFlagCurrentDraw
	ViewIndex          int
}
