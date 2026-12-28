// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type PlotContourSite struct {
	Point  [2]float32
	Height func([3]float32) (float32, error)
}

type PlotNodeHeights map[int]float32

func placedBatchRoot(raw *NIFTransformRaw, placement lsystem.DefinitionTransform, precision lsystem.DefinitionPrecision) (lsystem.DefinitionTransform, error) {
	root, err := lsystem.ComposeInstanceTransform(placement, cityTRS(raw), precision)
	root.Scale = math.Float32frombits(math.Float32bits(root.Scale) & 0x7fffffff)
	return root, err
}

func (m *PlotModel) ContourBatchNodes(placement lsystem.DefinitionTransform, name string, site PlotContourSite, precision lsystem.DefinitionPrecision) (PlotNodeHeights, error) {
	if site.Height == nil || precision != lsystem.DefinitionPrecision24 {
		return nil, errors.New("plot node contour requires an active PC24 terrain source")
	}
	base, err := site.Height([3]float32{site.Point[0], site.Point[1], 0})
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, errors.New("empty forced plot contour node")
	}
	records := m.Body.geometry.Walk.Records
	root := int(m.Body.geometry.Walk.Roots[0].Value)
	type visit struct {
		object               int
		parent, sourceParent lsystem.DefinitionTransform
		updated, full        bool
	}
	stack := []visit{{object: root, updated: true}}
	matches := make(PlotNodeHeights)
	query := avASCIIName(name)
	for len(stack) > 0 {
		last := len(stack) - 1
		v := stack[last]
		stack = stack[:last]
		record := records[v.object]
		local := cityTRS(record.Local)

		source := local
		world := local
		if v.object == root {
			local, err = placedBatchRoot(record.Local, placement, precision)
			world = local
		} else {
			if !v.full {
				source, err = lsystem.ComposeSceneWorldTransform(v.sourceParent, local, precision)
				if err != nil {
					return nil, err
				}
			}
			world = source
			if v.updated {
				world, err = lsystem.ComposeSceneWorldTransform(v.parent, local, precision)
			}
		}
		if err != nil {
			return nil, err
		}
		if avASCIIName(record.Name) == query {
			at := [3]float32{float32(pc24.Add(float64(site.Point[0]), float64(world.Translation[0]))), float32(pc24.Add(float64(site.Point[1]), float64(world.Translation[1]))), float32(pc24.Add(float64(base), float64(world.Translation[2])))}
			h, err := site.Height(at)
			if err != nil {
				return nil, err
			}
			local.Translation[2] = float32(pc24.Add(pc24.Sub(float64(h), float64(base)), float64(local.Translation[2])))
			if math.IsNaN(float64(local.Translation[2])) || math.IsInf(float64(local.Translation[2]), 0) {
				return nil, errors.New("nonfinite forced plot contour height")
			}
			matches[v.object] = local.Translation[2]
			v.full = true
			world = local
			if v.object != root {
				world, err = lsystem.ComposeSceneWorldTransform(v.parent, local, precision)
				if err != nil {
					return nil, err
				}
			}
		}
		for i := len(record.References) - 1; i >= 0; i-- {
			child := record.References[i]
			if child.Value >= 0 && strings.HasPrefix(child.Role, "child[") {
				updated := v.full || (v.updated && records[child.Value].Flags&1 == 0)
				stack = append(stack, visit{object: int(child.Value), parent: world, sourceParent: source, updated: updated, full: v.full})
			}
		}
	}
	return matches, nil
}
