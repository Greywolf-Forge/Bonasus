// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/lsystem"
	"errors"
)

type PlotNodeTranslations map[int]NIFVec3

func (m *PlotModel) AlignPlotContourLeaves(piece *PlotPiece, placement, owner lsystem.DefinitionTransform, height func([3]float32) (float32, error)) (PlotNodeTranslations, string, error) {
	const pc = lsystem.DefinitionPrecision24
	r := m.Body
	walk := r.geometry.Walk
	root := int(walk.Roots[0].Value)
	if piece != nil {
		root = piece.Object
	}
	var out PlotNodeTranslations
	for _, shape := range r.shapes {
		id := int(shape.Object)
		if !piece.Includes(shape.Object) {
			continue
		}
		actions := plotExtraActions(walk.Records[id], walk.Records)
		for _, action := range actions {
			if avASCIIName(action) != "contournode" {
				continue
			}
			if len(actions) != 1 || id == root || m.Freeze != nil || piece != nil && piece.detached {
				return nil, "Plot contour node requires its retained subtree or root", nil
			}
			if m.Clip != nil {
				for _, binding := range m.Clip.bindings {
					if binding.node == id && binding.pose != nil {
						return nil, "Plot contour leaf has an actor transform", nil
					}
				}
			}
			var chain []int
			for j := r.graph[id].parent; j != root; j = r.graph[j].parent {
				if j < 0 || len(chain) >= len(r.graph) {
					return nil, "", errors.New("invalid Plot contour leaf parent")
				}
				chain = append(chain, j)
			}
			local, e := m.pieceLocal(piece, root, placement)
			if e != nil {
				return nil, "", e
			}
			parent, e := lsystem.ComposeSceneWorldTransform(owner, local, pc)
			if e != nil {
				return nil, "", e
			}
			for i := len(chain) - 1; i >= 0; i-- {
				source := walk.Records[chain[i]]
				if source.Flags&1 != 0 || source.Type != "NiNode" {
					return nil, "Plot contour leaf requires stored hidden or specialized parent CURRENT", nil
				}
				parent, e = lsystem.ComposeSceneWorldTransform(parent, cityTRS(source.Local), pc)
				if e != nil {
					return nil, "", e
				}
			}

			original := walk.Records[id].Local.Translation
			world := lsystem.InstancePoint(parent, [3]float32{original.X, original.Y, original.Z}, pc)
			if height == nil {
				return nil, "", errors.New("missing Plot contour node height source")
			}
			z, e := height([3]float32{world[0], world[1], 0})
			if e != nil {
				return nil, "", e
			}
			world[2] = z
			inverse, e := lsystem.InverseInstanceTransform(parent, pc)
			if e != nil {
				return nil, "", e
			}
			t := lsystem.InstancePoint(inverse, world, pc)
			if out == nil {
				out = make(PlotNodeTranslations)
			}
			out[id] = NIFVec3{t[0], t[1], t[2]}
		}
	}
	return out, "", nil
}
