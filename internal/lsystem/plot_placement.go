// SPDX-License-Identifier: MIT
package lsystem

import (
	"fmt"
	"math"
)

type PlotGoalPlacement struct {
	Reference Reference
	Instance  DefinitionTransform
	Generic   bool `json:",omitempty"`
}
type PlotPlacement struct {
	Models                     []PlotGoalPlacement
	PartBonus, PartImprovement bool
	Remaining                  int32 `json:",omitempty"`
	LastWord                   uint32
}
type PlotDetail struct {
	Size, RegionSwell, NodeWater, ProductionWater, DistanceFactor float32
}
type PlotGoalContext struct {
	Facts                           PlotFacts
	Ground                          CityNodePlacementContext
	DistanceFactor, ProductionWater float32
	CropArea                        int32
	Seed                            uint32
}

func plotFraction(word *uint32, p DefinitionPrecision) float64 {
	return p.mul(plotRandomValue(word, p), 0x1p-32)
}

func plotRandomValue(word *uint32, p DefinitionPrecision) float64 {
	*word = *word*0x343fd + 0x269ec3
	v := float64(int32(*word))
	if v < 0 {
		v = p.add(v, 4294967296)
	}
	return v
}

func (growth PlotGrowth) instancePriority(input InstanceFootprintInput, attrs []AttributePayload, word *uint32, factor float32, p DefinitionPrecision) (float32, error) {
	corners, e := InstanceFootprintCorners(input, p)
	if e != nil {
		return 0, e
	}
	amplitude := growth.PriorityJitter
	if amplitude == 0 {
		amplitude = math.Float32frombits(0x38d1b717)
	}

	jitter := float32(p.mul(plotFraction(word, p), float64(amplitude)))
	radius := func(x, y float32) float32 {
		return float32(p.sqrt(p.add(p.mul(float64(x), float64(x)), p.mul(float64(y), float64(y)))))
	}
	nearest := float32(math.MaxFloat32)
	epsilon := math.Float32frombits(0x3a83126f)
	for _, xy := range corners {
		nearest = min(nearest, max(epsilon, radius(xy[0], xy[1])))
	}
	center := float64(radius(input.Transform.Translation[0], input.Transform.Translation[1]))
	denom := p.add(p.mul(p.sub(float64(nearest), center), float64(factor)), center)
	if denom == 0 {
		return 0, fmt.Errorf("zero Plot priority denominator")
	}
	score := float32(p.add(p.div(1, denom), float64(jitter)))
	boost, e := CityScalarNumber(attrs, "fPriorityBoost", 0)
	if e != nil {
		return 0, e
	}
	score = float32(p.add(float64(score), float64(boost)))
	if !finiteRegion(score) {
		return 0, fmt.Errorf("nonfinite Plot priority")
	}
	return score, nil
}

func plotGoalFits(i InstanceFootprintInput, goal DefinitionDimensions, p DefinitionPrecision) (bool, error) {
	a, e := InstanceFootprintDimensions(i, p)
	if e != nil {
		return false, e
	}
	return goal.Width <= a.Width && goal.Height <= a.Height || goal.Width <= a.Height && goal.Height <= a.Width, nil
}

func (d *Definition) PlacePlotGoals(goals PlotGoals, c PlotGoalContext, pool *InstancePool) (PlotPlacement, error) {
	out := PlotPlacement{LastWord: c.Seed}
	graph, e := NewInstanceOwner(d, pool)
	if e != nil {
		return PlotPlacement{}, e
	}
	released := false
	defer func() {
		if !released {
			graph.Discard()
		}
	}()
	p := d.Geometry.Precision
	input := func(i *Instance) InstanceFootprintInput {
		return InstanceFootprintInput{d.Geometry.Nodes[i.Definition].Dimensions, i.Transform}
	}
	score := func(i *Instance) (float32, error) {
		return d.PlotGrowth.instancePriority(input(i), d.Nodes[i.Definition].Attributes, &out.LastWord, c.DistanceFactor, p)
	}
	if e = graph.SetFrontierEnabled(true); e != nil {
		return PlotPlacement{}, e
	}
	root, e := graph.NewRoot(d.Geometry.Root, nil, score)
	if e != nil {
		return PlotPlacement{}, e
	}
	graph.addFrontier(root)
	parts := func(attrs []AttributePayload) error {
		im, e := CityScalarBool(attrs, "bIsPartOfImprovement")
		if e != nil {
			return e
		}
		bo, e := CityScalarBool(attrs, "bIsPartOfBonus")
		if e != nil {
			return e
		}
		out.PartImprovement = out.PartImprovement || im
		out.PartBonus = out.PartBonus || bo
		return nil
	}
	for stage, refs := range [][]Reference{goals.Required, goals.Extra} {
		phase := stage + 1
		for _, ref := range refs {
			if ref.Node < 0 || ref.Node >= len(d.Nodes) || ref.Ordinal < 0 || ref.Ordinal >= len(d.Nodes[ref.Node].Art) {
				return PlotPlacement{}, fmt.Errorf("invalid plot goal %+v", ref)
			}
			art := d.Nodes[ref.Node].Art[ref.Ordinal]
			if phase == 1 {
				place, e := CityScalarInt(art.Attributes, "bPlace", 1)
				if e != nil {
					return PlotPlacement{}, e
				}
				if place == 0 {
					if e = parts(art.Attributes); e != nil {
						return PlotPlacement{}, e
					}
					continue
				}
			}
			id := uint32(c.Facts.Improvement)
			if phase == 2 {
				id = ^uint32(0)
			}
			goal := InstanceGoal{ref.Node, [3]uint32{uint32(ref.Ordinal), id, math.Float32bits(1)}}
			_, e := graph.SearchGoal(goal, InstanceGoalPolicy{
				InstancePriority: score,
				ProductionPriority: func(*Instance, int, InstanceGoal) (float32, error) {
					return float32(p.mul(plotFraction(&out.LastWord, p), float64(math.Float32frombits(0x3a83126f)))), nil
				},
				Explore: func(i *Instance, g InstanceGoal) (bool, error) {
					return plotGoalFits(input(i), d.Geometry.Nodes[g.Definition].Dimensions, p)
				},
				ApplyProduction: func(_ *Instance, index int, _ InstanceGoal) (bool, error) {
					return allowedGoal(d.Productions[index].Attributes, c.Facts, phase)
				},
				Finalize: func(i *Instance, _ InstanceGoal) (bool, error) {
					blocked, e := d.plotNodeBlocked(i, c)
					if e != nil || blocked {
						return false, e
					}
					angle, e := cityAngle(i.Transform.Rotation[0], p)
					if e != nil {
						return false, e
					}
					allowed, e := allowedPlotAttributes(art.Attributes, c.Facts, phase, &angle, p)
					if e != nil || !allowed {
						return false, e
					}
					out.Models = append(out.Models, PlotGoalPlacement{Reference: ref, Instance: i.Transform})
					return true, parts(art.Attributes)
				},
			})
			if e != nil {
				return PlotPlacement{}, e
			}
		}
	}
	if c.CropArea != 0 {
		out.Remaining = c.CropArea
		if e = d.placePlotCrops(graph, score, c, &out, parts); e != nil {
			return PlotPlacement{}, e
		}
	}
	e = graph.ReleaseRoot()
	released = e == nil
	return out, e
}

func PlotFootprintCut(input InstanceFootprintInput, frame DefinitionTransform) (Circle, error) {
	const p = DefinitionPrecision24
	corners, err := InstanceFootprintCorners(input, p)
	if err != nil {
		return Circle{}, err
	}
	if err := ValidateInstanceTransform(frame); err != nil {
		return Circle{}, err
	}
	center := cityModelFramePoint([2]float32{input.Transform.Translation[0], input.Transform.Translation[1]}, frame, p)
	corner := cityModelFramePoint(corners[0], frame, p)
	var square [3]float64
	for i := range center {
		delta := float64(float32(p.sub(float64(corner[i]), float64(center[i]))))
		square[i] = p.mul(delta, delta)
	}
	length := p.sqrt(p.add(p.add(square[2], square[1]), square[0]))
	radius := float32(p.mul(length, float64(math.Float32frombits(0x3fb4fdf4))))
	if !finiteRegion(radius) {
		return Circle{}, fmt.Errorf("nonfinite plot footprint cut")
	}
	return Circle{Center: [2]float32{center[0], center[1]}, Radius: radius, Kind: 5}, nil
}

func (d *Definition) PlotRootAttributes(goals []Reference) (twist, cut float32, err error) {
	var count, sum float32
	eps := math.Float32frombits(0x3c23d70a)
	for _, r := range goals {
		a := d.Nodes[r.Node].Art[r.Ordinal].Attributes
		t, e := CityScalarNumber(a, "fTwist", 0)
		if e != nil {
			return 0, 0, e
		}
		if t >= eps || t <= -eps {
			count++
			sum += t
		}
		c, e := CityScalarNumber(a, "fCenterCut", 0)
		if e != nil {
			return 0, 0, e
		}
		cut = max(cut, c)
	}
	if count != 0 {
		twist = sum / count
	}
	return twist, cut, nil
}

func PlotModelFrame(i, art, frame DefinitionTransform, applyRotation bool, p DefinitionPrecision) DefinitionTransform {
	xy := [2]float32{float32(p.add(float64(i.Translation[0]), float64(art.Translation[0]))), float32(p.add(float64(art.Translation[1]), float64(i.Translation[1])))}
	rot := frame.Rotation
	if applyRotation {
		rot = nativeMultiplyRotation(rot, i.Rotation, p)
	}
	return DefinitionTransform{Translation: cityModelFramePoint(xy, frame, p), Rotation: nativeMultiplyRotation(rot, art.Rotation, p), Scale: art.Scale}
}
