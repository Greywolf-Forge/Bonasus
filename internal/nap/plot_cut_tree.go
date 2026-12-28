// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/json"
	"errors"
	"maps"
	"math"
	"slices"

	"bonasusx5/internal/lsystem"
)

type PlotCutRegistration struct {
	source  [2]*Rig
	hidden  [2]map[int]bool
	circles []*lsystem.Circle
}

func (r *PlotCutRegistration) MarshalJSON() ([]byte, error) { return json.Marshal(r.circles) }

func (r *PlotCutRegistration) AppendCircles(dst []lsystem.Circle) []lsystem.Circle {
	if r == nil {
		return dst
	}
	for _, record := range r.circles {
		dst = append(dst, *record)
	}
	return dst
}

func (r *PlotCutRegistration) BorrowCircleAt(index int) (*lsystem.Circle, bool, error) {
	if r == nil || index < 0 {
		return nil, false, errors.New("cut-record borrow lacks its owner or valid index")
	}
	if index >= len(r.circles) {
		return nil, false, nil
	}
	record := r.circles[index]
	if record == nil {
		return nil, false, errors.New("cut-record borrow reached a null physical slot")
	}
	return record, true, nil
}

func (r *PlotCutRegistration) BindPose(p *Pose, frozenChild bool) error {
	if p == nil {
		return errors.New("missing Plot CutTree pose")
	}
	if r == nil {
		p.plotCutHidden = nil
		return nil
	}
	slot := 0
	if frozenChild {
		slot = 1
	}
	if r.source[slot] == nil || p.rig != r.source[slot] {
		return errors.New("foreign Plot CutTree pose")
	}
	p.plotCutHidden = maps.Clone(r.hidden[slot])
	return nil
}

func (p *Pose) avHidden(object int, raw uint16) bool {
	if flag, registered := p.plotCutHidden[object]; registered {
		return flag
	}
	return raw&1 != 0
}
func (p *Pose) writeCutVisibility(object int, hidden bool) {
	if _, registered := p.plotCutHidden[object]; registered {
		p.plotCutHidden[object] = hidden
	}
}

func (m *PlotModel) freshCuts(selected int, parent lsystem.DefinitionTransform, directLocal *lsystem.DefinitionTransform, aligned PlotNodeTranslations) (*PlotCutRegistration, string, error) {
	var out *PlotCutRegistration
	var pending string
	var fault error
	rigs := [2]*Rig{m.Body, m.Freeze}
	why, err := m.visitFallbackActions(func(a plotWrapperAction) bool {
		if avASCIIName(a.token) != "cuttree" {
			if _, ok := aligned[a.object]; ok && avASCIIName(a.token) == "contournode" {
				return true
			}
			if directLocal != nil {
				pending = "Plot metadata " + a.token
			} else {
				pending = "Plot fallback metadata " + a.token
			}
			return false
		}
		var circle lsystem.Circle
		circle, pending, fault = rigs[a.child].freshPlotMarker(a.object, parent, a.child == selected, directLocal)
		if pending != "" || fault != nil {
			return false
		}
		if out == nil {
			out = &PlotCutRegistration{source: rigs}
		}

		out.circles = append(out.circles, &circle)
		if out.hidden[a.child] == nil {
			out.hidden[a.child] = make(map[int]bool)
		}
		out.hidden[a.child][a.object] = true
		return true
	})
	if err != nil || why != "" {
		return nil, why, err
	}
	if fault != nil || pending != "" {
		return out, pending, fault
	}
	return out, "", nil
}

func (r *Rig) freshPlotMarker(id int, wrapper lsystem.DefinitionTransform, selected bool, directLocal *lsystem.DefinitionTransform) (lsystem.Circle, string, error) {
	const pc = lsystem.DefinitionPrecision24
	var empty lsystem.Circle
	var ancestors []int
	records := r.geometry.Walk.Records
	for n := id; n >= 0; n = r.graph[n].parent {
		ancestors = append(ancestors, n)
	}
	slices.Reverse(ancestors)
	if len(ancestors) == 0 || ancestors[0] != int(r.geometry.Walk.Roots[0].Value) {
		return empty, "", errors.New("unreachable Plot CutTree AV")
	}
	ident := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
	for _, n := range ancestors {
		record := records[n]
		if record.Flags&1 != 0 {
			if directLocal != nil {
				return empty, "Plot CutTree requires the previous hidden placed CURRENT", nil
			}
			selected = false
		}
		if n != id && record.Type != "NiNode" {
			return empty, "Plot CutTree ancestor requires its live world", nil
		}
		if pending, e := plotSourceControllers(record, records); e != nil || pending != "" {
			return empty, pending, e
		}
	}
	parent := ident
	if selected {
		parent = wrapper
	}
	for _, n := range ancestors[:len(ancestors)-1] {
		local := cityTRS(records[n].Local)
		if n == ancestors[0] && directLocal != nil {
			local = *directLocal
		}
		next, e := lsystem.ComposeSceneWorldTransform(parent, local, pc)
		if e != nil {
			return empty, "", e
		}
		parent = next
	}
	local := cityTRS(records[id].Local)
	if id == ancestors[0] && directLocal != nil {
		local = *directLocal
	}
	world, e := lsystem.ComposeSceneWorldTransform(parent, local, pc)
	if e != nil {
		return empty, "", e
	}

	model := PlotModel{Body: r}
	states, reason, e := model.pieceCurrent(nil, ident, parent, nil, &plotImportedRoot{id, local}, nil)
	if reason != "" || e != nil {
		return empty, reason, e
	}
	b := states.Full
	if selected {
		b = states.Selected
	}
	center, radius := b.Center, b.Radius
	if radius < 1 {
		center = world.Translation
		radius = 50
	}
	for _, v := range []float32{center[0], center[1], radius} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return empty, "", errors.New("nonfinite Plot CutTree circle")
		}
	}
	return lsystem.Circle{Center: [2]float32{center[0], center[1]}, Radius: radius, Kind: 1}, "", nil
}

func (m *PlotModel) WholePlacedCuts(placement, owner lsystem.DefinitionTransform, aligned PlotNodeTranslations) (*PlotCutRegistration, string, error) {
	if m == nil || m.Body == nil {
		return nil, "", errors.New("missing placed BODY for Plot CutTree")
	}
	r := m.Body
	records := r.geometry.Walk.Records
	hasCut := false
	for _, id := range r.order {
		for _, token := range plotExtraActions(records[id], records) {
			if avASCIIName(token) == "cuttree" {
				hasCut = true
				break
			}
		}
		if hasCut {
			break
		}
	}
	if !hasCut {
		return nil, "", nil
	}
	if len(r.geometry.Walk.Roots) != 1 || m.Freeze != nil {
		return nil, "Plot CutTree requires one direct BODY root", nil
	}
	root := int(r.geometry.Walk.Roots[0].Value)
	local, e := m.pieceLocal(nil, root, placement)
	if e != nil {
		return nil, "", e
	}
	return m.freshCuts(0, owner, &local, aligned)
}
