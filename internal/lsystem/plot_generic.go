// SPDX-License-Identifier: MIT
package lsystem

import (
	"fmt"
	"math"
	"strings"
)

func plotRegionFlags(attrs []AttributePayload) (water, region bool) {
	for _, a := range attrs {
		if a.Class == "RegionTest" {
			return a.Water, a.Region
		}
	}
	return true, true
}

func (d *Definition) plotNodeBlocked(i *Instance, c PlotGoalContext) (bool, error) {
	water, region := plotRegionFlags(d.Nodes[i.Definition].Attributes)
	return nodeFootprintBlocked(InstanceFootprintInput{d.Geometry.Nodes[i.Definition].Dimensions, i.Transform}, c.Ground, water, region)
}

func (d *Definition) plotProductionPlaceable(i *Instance, index int, c PlotGoalContext) (bool, error) {
	water, region := plotRegionFlags(d.Productions[index].Attributes)
	size := d.Geometry.Nodes[i.Definition].Dimensions
	if !region || size.Width > 4 || size.Height > 4 {
		return true, nil
	}
	p := d.Geometry.Precision
	area := float32(p.mul(float64(size.Width), float64(size.Height)))
	var blockedArea float32
	if water {
		for _, child := range i.Children {
			blocked, e := d.plotNodeBlocked(child, c)
			if e != nil {
				return false, e
			}
			if blocked {
				v := d.Geometry.Nodes[child.Definition].Dimensions
				blockedArea = float32(p.add(p.mul(float64(v.Height), float64(v.Width)), float64(blockedArea)))
			}
		}
	}
	if area == 0 {
		return blockedArea == 0, nil
	}
	return p.div(float64(blockedArea), float64(area)) <= float64(c.ProductionWater), nil
}

func (d *Definition) placePlotCrops(graph *InstanceOwner, score InstanceScoreFunc, c PlotGoalContext, out *PlotPlacement, parts func([]AttributePayload) error) error {
	p := d.Geometry.Precision
	return graph.Execute(InstanceExecutionPolicy{
		InstancePriority:   score,
		ProductionPriority: func(_ *Instance, _ int) (float32, error) { return float32(plotFraction(&out.LastWord, p)), nil },
		AllowsProduction: func(_ *Instance, index int) (bool, error) {
			return allowedPlotAttributes(d.Productions[index].Attributes, c.Facts, 3, nil, p)
		},
		ApplyProduction: func(i *Instance, index int) (bool, error) { return d.plotProductionPlaceable(i, index, c) },
		Stop:            func(*InstanceOwner) (bool, error) { return out.Remaining < 1, nil },
		Finalize: func(i *Instance) (bool, error) {
			blocked, e := d.plotNodeBlocked(i, c)
			if e != nil || blocked {
				return false, e
			}
			angle, e := cityAngle(i.Transform.Rotation[0], p)
			if e != nil {
				return false, e
			}
			art := d.Nodes[i.Definition].Art
			var candidates []int
			for n, a := range art {
				if !strings.EqualFold(a.Group, "art") {
					continue
				}
				ok, e := allowedPlotAttributes(a.Attributes, c.Facts, 3, &angle, p)
				if e != nil {
					return false, e
				}
				if ok {
					candidates = append(candidates, n)
				}
			}
			if len(candidates) == 0 {
				return false, nil
			}

			word := plotRandomValue(&out.LastWord, p)
			choice := int(p.mul(p.mul(float64(len(candidates)), word), 0x1p-32))
			if choice < 0 || choice >= len(candidates) {
				return false, fmt.Errorf("plot generic choice %d outside %d candidates", choice, len(candidates))
			}
			n := candidates[choice]
			out.Models = append(out.Models, PlotGoalPlacement{Reference: Reference{i.Definition, n}, Instance: i.Transform, Generic: true})
			if e := parts(art[n].Attributes); e != nil {
				return false, e
			}
			bounds := d.Geometry.Nodes[i.Definition].Dimensions
			area := math.Trunc(p.mul(float64(bounds.Height), float64(bounds.Width)))
			debit := int32(math.MinInt32)
			if area >= math.MinInt32 && area <= math.MaxInt32 {
				debit = int32(area)
			}
			out.Remaining = int32(uint32(out.Remaining) - uint32(debit))
			return true, nil
		},
	})
}
