// SPDX-License-Identifier: MIT
package presentation

import "image"

type WaterSelection struct {
	Role         string
	Incarnation  uint32
	Ordinal      uint64
	Viewer, Team int32
	View         WaterView
	Images       []WaterSelectionImage
}

type WaterSelectionImage struct {
	Slot    image.Point
	Camera  WorldFrame
	Casters []WaterCaster
	Draws   []WaterCasterDraw
}

type WaterCasterDraw struct {
	SourceKey      int32
	SourceKeyKnown bool
	Caster         int
	Unit           []UnitCurrentDrawSegment
	Plot           *WaterPlotDraw
}

type WaterCasterKind uint8

const (
	WaterUnitSub WaterCasterKind = iota + 1
	WaterPlotParent
)

type WaterCaster struct {
	Kind               WaterCasterKind
	Serial, Generation uint64
	MemberOrdinal      int
}
