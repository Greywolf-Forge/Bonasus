// SPDX-License-Identifier: MIT
package lsystem

import "slices"

type CityWallSources struct {
	ActiveEra, SegmentMask, PostMask string
	Override                         bool
	Points                           [][2]float32
	Tweak                            [2]float32
	Offset                           float32
	Outline                          *CityWallOutline
	Roads                            []CityWallRoad
	HasGateWonder                    bool
}

func (a *CityWallSources) Equal(b *CityWallSources) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.ActiveEra == b.ActiveEra && a.SegmentMask == b.SegmentMask && a.PostMask == b.PostMask &&
		a.Outline == b.Outline && a.HasGateWonder == b.HasGateWonder && slices.Equal(a.Roads, b.Roads) &&
		a.Override == b.Override && a.Tweak == b.Tweak && a.Offset == b.Offset && slices.Equal(a.Points, b.Points)
}

type CityWallOutline struct {
	LargeLeafMinSize, LargeLeafMargin                                 int
	Cell, Tolerance, MinAngle, MinEdge                                float32
	MinIndentAngle, MaxIndentDepth, MaxDip, MinCornerAngle            float32
	GateWidth, Outset, MaxOutset, RiverClearance, MaxSkew, OffsetComp float32
	GateArt, EmptyArt                                                 string
	Wonder                                                            int32
	WonderRotation                                                    float32
	Routes                                                            map[string][][4]float32
}

type CityWallRoad struct {
	Home    bool
	Point   [2]float32
	File    string
	Quarter int
}
