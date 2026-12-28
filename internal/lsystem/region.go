package lsystem

import (
	"errors"
	"math"
)

type Circle struct {
	Center [2]float32
	Radius float32
	Kind   uint32
}

func (c Circle) Intersects(center [2]float32, radius float32, mask uint32, cutTrees bool) bool {
	if !cutTrees {
		mask &^= 1
	}
	if int32(c.Kind&mask) <= 0 {
		return false
	}
	dx, dy := float64(center[0]-c.Center[0]), float64(center[1]-c.Center[1])
	return dx*dx+dy*dy <= float64(c.Radius)*float64(c.Radius)+float64(radius)*float64(radius)
}

type regionCircle struct {
	center        [2]float32
	radiusSquared float32
}

type Region struct {
	precision      DefinitionPrecision
	margin         float32
	origin, offset [2]float32
	size           [2]int
	circles        []regionCircle
	input          []Circle
}

func finiteRegion(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }

func NewRegion(circles []Circle, margin float32) (*Region, error) {
	return NewRegionAt(circles, margin, DefinitionPrecision53)
}

func NewRegionAt(circles []Circle, margin float32, p DefinitionPrecision) (*Region, error) {
	r := &Region{precision: p}
	if err := r.RebuildAt(circles, margin, p); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Region) Clear() {
	if r == nil {
		return
	}
	r.size = [2]int{}
	r.circles = nil
	r.input = nil
}

func (r *Region) AppendInput(center [2]float32, radius float32) error {
	if r == nil {
		return errors.New("region input lacks its physical owner")
	}
	r.input = append(r.input, Circle{Center: center, Radius: radius})
	return nil
}

func (r *Region) RebuildInputAt(margin float32, p DefinitionPrecision) error {
	if r == nil {
		return errors.New("region rebuild lacks its physical owner")
	}
	return r.RebuildAt(r.input, margin, p)
}

func (r *Region) RebuildAt(circles []Circle, margin float32, p DefinitionPrecision) error {
	if r == nil {
		return errors.New("region rebuild lacks its physical owner")
	}
	if margin == math.MaxFloat32 {
		margin = r.margin
	}
	r.margin = margin
	if len(circles) == 0 {
		return nil
	}
	if !p.valid() {
		return errors.New("unsupported native region precision")
	}

	if !finiteRegion(margin) {
		return errors.New("invalid expanded region radius")
	}
	var lo = [2]float32{math.MaxFloat32, math.MaxFloat32}
	var hi = [2]float32{-math.MaxFloat32, -math.MaxFloat32}
	for _, c := range circles {
		if !finiteRegion(c.Radius) {
			return errors.New("invalid expanded region radius")
		}
		radius := p.add(float64(c.Radius), float64(margin))
		stored := float32(radius)
		if !finiteRegion(stored) || c.Radius < 0 || radius < 0 {
			return errors.New("invalid expanded region radius")
		}
		for a, v := range c.Center {
			if !finiteRegion(v) {
				return errors.New("invalid region center")
			}
			upper := float32(p.add(float64(v), float64(stored)))
			if a == 0 {
				upper = float32(p.add(float64(v), radius))
			}
			lower := v - stored

			if !finiteRegion(lower) || !finiteRegion(upper) {
				return errors.New("region bounds exceed finite mapping domain")
			}
			lo[a] = min(lo[a], lower)
			hi[a] = max(hi[a], upper)
		}
	}

	var halves, extents [2]float64
	for a := range 2 {
		halves[a] = p.mul(p.sub(float64(hi[a]), float64(lo[a])), .5)
		r.origin[a] = float32(p.add(halves[a], float64(lo[a])))
	}
	for a := range 2 {
		extents[a] = math.Ceil(float64(float32(halves[a])))
		if extents[a] < 0 || extents[a] >= math.MaxUint16 || math.IsInf(extents[a], 0) {
			return errors.New("region extent exceeds retail 16-bit dimensions")
		}
		r.size[a] = int(extents[a]) + 1
	}

	r.circles = nil
	r.precision = p
	for a := range 2 {
		r.offset[a] = float32(extents[a] * .5)
	}
	for _, c := range circles {
		v := regionCircle{center: r.mapPoint(c.Center)}
		scaled := float32(p.mul(p.add(float64(c.Radius), float64(margin)), .5))
		radius := scaled + float32(.25)
		v.radiusSquared = radius * radius
		r.circles = append(r.circles, v)
	}
	return nil
}
func (r *Region) mapPoint(p [2]float32) (q [2]float32) {
	for a := range 2 {
		d := p[a] - r.origin[a]
		q[a] = float32(r.precision.add(r.precision.mul(float64(d), .5), float64(r.offset[a])))
	}
	return q
}

func (r *Region) Allows(p [2]float32) bool {
	if r == nil || len(r.circles) == 0 {
		return true
	}
	q := r.mapPoint(p)
	if q[0] <= -1 || q[1] <= -1 || q[0] >= float32(r.size[0]) || q[1] >= float32(r.size[1]) || !finiteRegion(q[0]) || !finiteRegion(q[1]) {
		return true
	}
	return r.allowsCell(int(q[0]), int(q[1]))
}

func (r *Region) allowsCell(x, y int) bool {
	for _, c := range r.circles {
		dy := r.precision.sub(float64(y), float64(c.center[1]))
		slice := r.precision.sub(float64(c.radiusSquared), r.precision.mul(dy, dy))
		if slice < 0 {
			continue
		}
		span := float32(r.precision.sqrt(slice))
		left := max(0, min(r.size[0]-1, int(math.Ceil(r.precision.sub(float64(c.center[0]), float64(span))))))
		right := max(0, min(r.size[0]-1, int(math.Floor(r.precision.add(float64(c.center[0]), float64(span))))))
		if x >= left && x <= right {
			return false
		}
	}
	return true
}
