// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

type PlotWrapperBounds struct {
	SelectedChild int
	Bounds        PlotCurrentBounds
	CutTrees      *PlotCutRegistration
}

func (m *PlotModel) FallbackWrapperCurrent(frozen bool, owner lsystem.DefinitionTransform, artScale, globalScale float32) (PlotWrapperBounds, string, error) {
	var result PlotWrapperBounds
	if m == nil || m.Body == nil {
		return result, "", errors.New("missing Plot fallback BODY")
	}
	const pc = lsystem.DefinitionPrecision24
	for _, rig := range []*Rig{m.Body, m.Freeze} {
		if rig == nil {
			continue
		}
		if len(rig.geometry.Walk.Roots) != 1 {
			return result, "Plot fallback requires one source root", nil
		}
		for _, id := range rig.order {
			r := rig.geometry.Walk.Records[id]
			if avASCIIName(r.Name) == "sound" || avASCIIName(r.Name) == "effects" {
				return result, "Plot fallback source marker detach", nil
			}
		}
	}
	rig, _, _, clip := m.Current(frozen)
	if frozen && m.Freeze != nil {
		result.SelectedChild = 1
	}
	root := int(rig.geometry.Walk.Roots[0].Value)
	if r := rig.geometry.Walk.Records[root]; r.Flags&1 != 0 {
		return result, "Plot fallback selected hidden root retains its prior bound", nil
	}
	scale := float32(pc24.Mul(float64(artScale), float64(globalScale)))
	scale = math.Float32frombits(math.Float32bits(scale) & 0x7fffffff)
	local := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: scale}
	world, e := lsystem.ComposeSceneWorldTransform(owner, local, pc)
	if e != nil {
		return result, "", e
	}
	cuts, reason, e := m.freshCuts(result.SelectedChild, world, nil, nil)
	result.CutTrees = cuts
	if e != nil || reason != "" {
		return result, reason, e
	}

	child := PlotModel{Body: rig, Clip: clip}
	raw := cityTRS(rig.geometry.Walk.Records[root].Local)
	bounds, reason, e := child.pieceCurrent(nil, local, world, nil, &plotImportedRoot{root, raw}, nil)
	result.Bounds = bounds
	return result, reason, e
}
