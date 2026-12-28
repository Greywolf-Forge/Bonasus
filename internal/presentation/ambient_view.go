// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type AmbientLevels struct {
	Ambient, City, Goody, Soundtrack, Cloud float32
}

func (z OrdinaryZoom) AmbientLevels() (AmbientLevels, bool) {
	return ambientLevels(z.lens.cloudStart, z.lens.cloudThreshold, z.current.Zoom)
}

func AppliedAmbientLevels(zoom, maximum, start, sky float32, minimum func() (float32, error)) (AmbientLevels, bool, error) {
	if minimum == nil {
		return AmbientLevels{}, false, errors.New("missing SDK camera minimum")
	}
	s, err := cameraSourceInverse(start, &maximum, minimum)
	if err != nil {
		return AmbientLevels{}, false, err
	}
	h, err := cameraSourceInverse(sky*float32(1.1), &maximum, minimum)
	if err != nil {
		return AmbientLevels{}, false, err
	}
	levels, ok := ambientLevels(float32(s), float32(h), zoom)
	return levels, ok, nil
}

func ambientLevels(start, high, zoom float32) (AmbientLevels, bool) {
	s, h, v := float64(start), float64(high), float64(zoom)
	if !(s > 0 && s < h && h < 1 && v >= 0 && v <= 1) {
		return AmbientLevels{}, false
	}
	if v < s {
		r := (s - v) / s
		return AmbientLevels{Ambient: float32(.75 + .25*r), City: float32(.75 * r), Goody: .75, Soundtrack: float32(max(0, .75*(1-4*r)))}, true
	}
	if v > h {
		return AmbientLevels{Cloud: float32(max(.5, .75-(v-h)/(1-h)))}, true
	}
	f := (v - s) / (h - s)
	a := float32(.75 * (1 - f))
	w := float32(.75 * max(0, 2*f-1))
	return AmbientLevels{Ambient: a, Goody: a, Soundtrack: float32(.75 * (1 - max(0, 2*f-1))), Cloud: w}, true
}

type AmbientView struct {
	Zoom, Maximum  float32
	Focus          [3]float32
	PlotSize       float32
	Rivers, Cities *AmbientField
}

type AmbientSource struct {
	X, Y   int
	Serial uint64
	Origin [3]float32
	Bound  UnitSpatialDescriptor
}

type AmbientField struct {
	Sources []AmbientSource
}

func CityAmbientField(previous *AmbientField, cities []WorldCity) *AmbientField {
	if len(cities) == 0 {
		return nil
	}
	source := func(row *WorldCity) AmbientSource {
		return AmbientSource{Serial: row.Serial, X: row.X, Y: row.Y, Origin: row.Origin, Bound: UnitSpatialDescriptor{Center: row.Origin, Radius: row.ProxyRadius}}
	}
	if previous != nil && len(cities) == len(previous.Sources) {
		unchanged := true
		for i := range cities {
			if previous.Sources[i] != source(&cities[i]) {
				unchanged = false
				break
			}
		}
		if unchanged {
			return previous
		}
	}
	f := &AmbientField{Sources: make([]AmbientSource, len(cities))}
	for i := range cities {
		f.Sources[i] = source(&cities[i])
	}
	return f
}

func SoundDistance(a, b [3]float32) (float64, error) {
	var sum float64
	for i := 2; i >= 0; i-- {
		x := pc24.Sub(float64(a[i]), float64(b[i]))
		sum = pc24.Add(sum, pc24.Mul(x, x))
	}
	if math.IsInf(sum, 0) || math.IsNaN(sum) {
		return 0, errors.New("nonfinite sound position")
	}
	return pc24.Sqrt(sum), nil
}

func SoundRatio(origin, focus [3]float32, radius float32) (float32, error) {
	if radius <= 0 || !entitySpatialFinite(radius) {
		return 0, errors.New("invalid spatial sound radius")
	}
	d, err := SoundDistance(origin, focus)
	if err != nil {
		return 0, err
	}
	return float32(pc24.Div(min(d, float64(radius)), float64(radius))), nil
}

type AmbientQuery struct {
	field   *AmbientField
	tree    *EntitySpatialOwner
	sources map[*EntitySpatialEntry]*AmbientSource
	scratch []*EntitySpatialEntry
}

func (o *EntitySpatialOwner) AmbientQuery(field *AmbientField, defaultSize func() (float32, error)) (*AmbientQuery, error) {
	if o == nil || o.root == nil {
		return nil, errors.New("ambient query needs a live spatial map")
	}
	tree, err := NewEntitySpatialOwner(o.config)
	if err != nil {
		return nil, err
	}
	q := &AmbientQuery{field: field, tree: tree}
	if field == nil {
		return q, nil
	}
	q.sources = make(map[*EntitySpatialEntry]*AmbientSource, len(field.Sources))
	for i := range field.Sources {
		src := &field.Sources[i]
		d := src.Bound
		if !entitySpatialFinite(d.Radius) || d.Radius < 0 || !entitySpatialFinite(d.Center[2]) {
			return nil, errors.New("invalid ambient bound")
		}
		if d.Radius < 1 {
			if defaultSize == nil {
				return nil, errors.New("missing EFFECT_DEFAULT_SIZE")
			}
			d.Center = src.Origin
			d.Radius, err = defaultSize()
			if err != nil {
				return nil, err
			}
		}
		e := &EntitySpatialEntry{descriptor: &d}
		if err := tree.RegisterSpatial(e); err != nil {
			return nil, err
		}
		q.sources[e] = src
	}
	return q, nil
}

func (q *AmbientQuery) Matches(field *AmbientField) bool { return q != nil && q.field == field }

func (q *AmbientQuery) Nearest(focus [3]float32, radius float32, visible func(*AmbientSource) (bool, error)) (*AmbientSource, error) {
	if q == nil || visible == nil {
		return nil, errors.New("ambient query missing its tree or predicate")
	}
	q.scratch = q.scratch[:0]
	err := q.tree.QueryAppend([2]float32(focus[:2]), radius, func(e *EntitySpatialEntry) (bool, error) { return visible(q.sources[e]) }, &q.scratch)
	if err != nil {
		return nil, err
	}
	best, err := NearestSpatial(q.scratch, focus)
	if err != nil {
		return nil, err
	}
	return q.sources[best], nil
}

func NearestSpatial(entries []*EntitySpatialEntry, focus [3]float32) (*EntitySpatialEntry, error) {
	var first *EntitySpatialEntry
	var distance float64
	for _, e := range entries {
		if e == nil || e.descriptor == nil {
			return nil, errors.New("missing spatial sound descriptor")
		}
		d, err := SoundDistance(e.descriptor.Center, focus)
		if err != nil {
			return nil, err
		}
		if first == nil || d < distance {
			first, distance = e, d
		}
	}
	return first, nil
}
