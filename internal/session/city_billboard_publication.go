package session

import (
	"slices"

	"bonasusx5/internal/presentation"
)

type cityBillboardPublication struct {
	source, snapshot *presentation.CityBillboard
}

func (p *cityBillboardPublication) capture(source *presentation.CityBillboard) *presentation.CityBillboard {
	if source == nil {
		*p = cityBillboardPublication{}
		return nil
	}
	if p.source == source && p.snapshot != nil &&
		slices.Equal(source.AngleScale, p.snapshot.AngleScale) &&
		slices.Equal(source.DistanceScale, p.snapshot.DistanceScale) {
		return p.snapshot
	}
	p.source, p.snapshot = source, source.Clone()
	return p.snapshot
}
