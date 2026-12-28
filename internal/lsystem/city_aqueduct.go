// SPDX-License-Identifier: MIT
package lsystem

import "slices"

type CityAqueductSources struct {
	AqueductDetails
	Tangent, Normal [][2]float32
	Candidates      []AqueductPlot
}

type AqueductDetails struct {
	Segment, Endpiece, Well                                        string
	MainScale, HeightScale                                         float32
	SearchDistance, MinLength, HeightCutoff, CutDensity, CutRadius float32
	SourceMin, SourceMax, SinkMin, SinkMax, Twist                  float32
}

type AqueductPlot struct {
	Tile   [2]int32
	Point  [2]float32
	Weight float32
}

func (a *CityAqueductSources) Equal(b *CityAqueductSources) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.AqueductDetails == b.AqueductDetails && slices.Equal(a.Tangent, b.Tangent) && slices.Equal(a.Normal, b.Normal) && slices.Equal(a.Candidates, b.Candidates)
}
