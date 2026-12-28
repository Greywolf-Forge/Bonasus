// SPDX-License-Identifier: MIT
package lsystem

import (
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/graphicscrt"
)

type CitySpecialPlot uint8

const (
	CitySpecialMissing CitySpecialPlot = iota
	CitySpecialLake
	CitySpecialOther
)

type CitySpecialSources struct {
	Origin [2]float32
	Plot   [2]int32

	Radius, Density, FilterSize, Noise, Closeness, WaterCloseness float32
	Classify                                                      func([2]float32) (CitySpecialPlot, error)
	CRT                                                           *graphicscrt.Stream
}

type citySpecialPoints struct {
	initialized  bool
	water, coast [][2]float32
}

func (s *citySpecialPoints) execute(c CityLayout, name string, g CityGoal, art ArtRefDefinition, owner *InstanceOwner, score InstanceScoreFunc, finalize func(*Instance) (bool, error)) (bool, error) {
	if !s.initialized {
		if e := s.prepare(c, owner); e != nil {
			return false, e
		}
		s.initialized = true
	}
	p := c.Definition.Geometry.Precision
	inv, err := InverseInstanceTransform(c.Pose.World, p)
	if err != nil {
		return false, err
	}
	if raw, ok := cityScalar(art.Attributes, "iArea"); ok {
		if _, e := scalarInteger(raw); e != nil {
			return false, e
		}
	}
	pt := c.Special.Origin
	switch {
	case strings.EqualFold(name, "Water"):
		if len(s.water) == 0 {
			return false, nil
		}
		pt, s.water = s.water[0], s.water[1:]
	case strings.EqualFold(name, "Coast"):
		if len(s.coast) == 0 {
			return false, nil
		}
		pt, s.coast = s.coast[0], s.coast[1:]
	case strings.EqualFold(name, "CityCenter"), strings.EqualFold(name, "CitySurround"), strings.EqualFold(name, "CityRiver"):
	default:
		return false, nil
	}
	local := cityModelFramePoint(pt, inv, p)
	pose := DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1, Translation: [3]float32{local[0], local[1], 0}}
	i, e := owner.newDetached(g.Node, pose, score)
	if e != nil {
		return false, e
	}
	accepted, e := finalize(i)
	if e != nil {
		return false, e
	}

	i.Application = [4]uint32{uint32(g.Node) + 1, uint32(g.Ordinal), uint32(g.Building), math.Float32bits(g.Priority)}
	i.Excluded, i.Applied = true, true
	return accepted, nil
}

func (s *citySpecialPoints) prepare(c CityLayout, owner *InstanceOwner) error {
	src := c.Special
	p := c.Definition.Geometry.Precision
	if src == nil || src.Classify == nil || src.CRT == nil || owner.Root == nil {
		return fmt.Errorf("City coast finder requires map, CRT and existing root")
	}
	for _, v := range []float32{src.Origin[0], src.Origin[1], src.Radius, src.Density, src.FilterSize, src.Noise, src.Closeness, src.WaterCloseness} {
		if !finiteRegion(v) {
			return fmt.Errorf("nonfinite City coast finder detail")
		}
	}
	dim := c.Definition.Geometry.Nodes[owner.Root.Definition].Dimensions
	corners, e := InstanceFootprintCorners(InstanceFootprintInput{dim, owner.Root.Transform}, p)
	if e != nil {
		return e
	}
	v := cityModelFramePoint(corners[0], c.Pose.RelativeToBody, p)
	sq := func(v float32) float64 { return p.mul(float64(v), float64(v)) }
	radius := float32(p.mul(p.sqrt(p.add(p.add(sq(v[2]), sq(v[1])), sq(v[0]))), float64(src.Radius)))
	if !finiteRegion(radius) {
		return fmt.Errorf("invalid City coast finder radius, density or filter size")
	}
	divide := func(denom float32) float32 {
		if denom == 0 {
			return radius / denom
		}
		return float32(p.div(float64(radius), float64(denom)))
	}
	step := divide(src.Density)
	filter := divide(src.FilterSize)
	seed := graphicscrt.Coordinate(int(src.Plot[0]), int(src.Plot[1]))
	state := uint32(src.CRT.First(seed) % 32767)
	word := func() float64 {
		state = state*214013 + 2531011
		signed := int32(state)
		if signed < 0 {
			return p.add(float64(signed), 4294967296.0)
		}
		return float64(signed)
	}
	negNoise := -src.Noise
	scale := p.sub(float64(src.Noise), float64(negNoise))
	jitter := func(amp float64) float64 { return p.add(p.mul(p.mul(amp, word()), 0x1p-32), float64(negNoise)) }
	advance := func(cur float32) (float32, bool, error) {
		wide := float64(cur) + float64(step)
		if finiteRegion(step) {
			wide = p.add(float64(cur), float64(step))
		}
		if !(wide <= float64(radius)) {
			return 0, false, nil
		}
		next := float32(wide)
		if next <= cur || !finiteRegion(next) {
			return 0, false, fmt.Errorf("City coast finder step %g cannot advance from %g", step, cur)
		}
		return next, true, nil
	}
	for row, more := -radius, -radius <= radius; more; {
		baseY := float32(p.add(float64(src.Origin[1]), float64(row)))
		for col, more := -radius, true; more; {
			x := float32(p.add(p.add(float64(src.Origin[0]), jitter(scale)), float64(col)))
			y := float32(p.add(float64(baseY), jitter(float64(float32(scale)))))
			pt := [2]float32{x, y}
			kind, err := src.Classify(pt)
			if err != nil {
				return err
			}
			switch kind {
			case CitySpecialOther:
				if !finiteRegion(filter) {
					return fmt.Errorf("nonfinite reached City coast finder filter")
				}
				var submerged int
				for _, dir := range [4][2]float64{{-1, 0}, {1, 0}, {0, 1}, {0, -1}} {
					at := [2]float32{float32(p.add(p.mul(float64(filter), dir[0]), float64(x))), float32(p.add(p.mul(float64(filter), dir[1]), float64(y)))}
					if c.Placement.RegionAllows == nil {
						return fmt.Errorf("missing City placement region")
					}
					ok, e := c.Placement.RegionAllows(at)
					if e != nil {
						return e
					}
					if !ok {
						continue
					}
					if c.Placement.TerrainHeight == nil {
						return fmt.Errorf("missing City terrain sampler")
					}
					h, e := c.Placement.TerrainHeight([3]float32{at[0], at[1], 0})
					if e != nil {
						return e
					}
					if !finiteRegion(h) || !finiteRegion(c.Placement.WaterLevel) {
						return fmt.Errorf("nonfinite City coast finder elevation")
					}
					if h < c.Placement.WaterLevel {
						submerged++
					}
				}
				if submerged == 4 {
					s.water = append(s.water, pt)
				} else if submerged >= 2 {
					s.coast = append(s.coast, pt)
				}
			case CitySpecialMissing, CitySpecialLake:
			default:
				return fmt.Errorf("invalid source plot classification %d", kind)
			}
			col, more, e = advance(col)
			if e != nil {
				return e
			}
		}
		row, more, e = advance(row)
		if e != nil {
			return e
		}
	}
	distance := func(a, b [2]float32) float64 {
		x := float32(p.sub(float64(a[0]), float64(b[0])))
		y := float32(p.sub(float64(a[1]), float64(b[1])))
		return p.add(sq(y), sq(x))
	}
	order := func(points [][2]float32) [][2]float32 {
		keys := make([]float32, len(points))
		for i, pt := range points {
			keys[i] = float32(distance(pt, src.Origin))
		}
		ranked := rankNativeFloatKeys(keys, len(keys), false)
		out := make([][2]float32, 0, len(points))
		for _, i := range ranked {
			out = append(out, points[i])
		}
		return out
	}
	near := func(points [][2]float32, at [2]float32, threshold float32) bool {
		for _, pt := range points {
			if sq(threshold) >= distance(pt, at) {
				return true
			}
		}
		return false
	}
	coast, water := order(s.coast), order(s.water)
	s.water, s.coast = s.water[:0], s.coast[:0]
	for _, at := range coast {
		if !near(s.coast, at, src.Closeness) {
			s.coast = append(s.coast, at)
		}
	}
	for _, at := range water {
		if !near(s.coast, at, src.WaterCloseness) && !near(s.water, at, src.WaterCloseness) {
			s.water = append(s.water, at)
		}
	}
	return nil
}
