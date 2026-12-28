// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"strings"

	"bonasusx5/internal/lsystem"
)

type PlotCurrentBounds struct{ Selected, AfterGeometry, BeforeActor, Full lsystem.SceneBound }

func (b *PlotCurrentBounds) Append(other PlotCurrentBounds) error {
	for i, dst := range []*lsystem.SceneBound{&b.Selected, &b.AfterGeometry, &b.BeforeActor, &b.Full} {
		in := [4]lsystem.SceneBound{other.Selected, other.AfterGeometry, other.BeforeActor, other.Full}[i]
		if in.Radius == 0 {
			continue
		}
		if dst.Radius == 0 {
			*dst = in
			continue
		}
		merged, err := lsystem.MergeSceneBounds(*dst, in, lsystem.DefinitionPrecision24)
		if err != nil {
			return err
		}
		*dst = merged
	}
	return nil
}

func (c *Clip) constantPlotLocals() (map[int]NIFTransformRaw, bool, error) {
	if c == nil {
		return nil, true, nil
	}
	if len(c.emitters) != 0 {
		return nil, false, nil
	}
	var locals map[int]NIFTransformRaw
	for _, track := range c.bindings {
		if track.pose == nil {
			continue
		}
		if track.curve != nil || track.spline != nil {
			return nil, false, nil
		}
		raw := *c.rig.geometry.Walk.Records[track.node].Local
		previous, ok := locals[track.node]
		if !ok {
			previous = raw
		}
		value := PoseNode{Local: previous}
		if e := track.applyTransform(&value, c.sequence.Start, channel); e != nil {
			return nil, false, e
		}
		if value.Local != raw {
			if locals == nil {
				locals = make(map[int]NIFTransformRaw)
			}
			locals[track.node] = value.Local
		} else {
			delete(locals, track.node)
		}
	}
	return locals, true, nil
}

func (c *Clip) SamePlotLocals(other *Clip) (bool, error) {
	a, ok, e := c.constantPlotLocals()
	if e != nil || !ok {
		return false, e
	}
	b, ok, e := other.constantPlotLocals()
	return ok && maps.Equal(a, b), e
}

func plotExtraActions(r NIFRecordRange, records []NIFRecordRange) []string {
	var actions []string
	for _, ref := range r.References {
		if ref.Value < 0 || !strings.HasPrefix(ref.Role, "extra[") {
			continue
		}
		extra := records[ref.Value]
		if extra.Type != "NiStringExtraData" {
			continue
		}
		actions = plotActionWords(actions, extra.ExtraString)
	}
	return actions
}

func plotActionWords(actions []string, text string) []string {
	text, _, _ = strings.Cut(text, "\x00")
	for _, word := range strings.FieldsFunc(text, func(v rune) bool { return v == ' ' || v == '\r' || v == '\n' || v == '\t' }) {
		name := avASCIIName(word)
		switch name {
		case "cuttree", "contourgeometry", "contourgeometryusez", "contournode", "contourtiltnode":
			actions = append(actions, word)
		}
		if strings.HasPrefix(name, "attach:") {
			actions = append(actions, word)
		}
	}
	return actions
}

func (m *PlotModel) pieceLocal(piece *PlotPiece, partRoot int, placement lsystem.DefinitionTransform) (lsystem.DefinitionTransform, error) {
	rig := m.Body
	records := rig.geometry.Walk.Records
	const precision = lsystem.DefinitionPrecision24
	rootLocal := cityTRS(records[partRoot].Local)
	if piece != nil && piece.Batch {
		_, tr, err := m.BatchSource(piece, placement, precision, nil)
		if err != nil {
			return rootLocal, err
		}
		rootLocal = tr
	} else {
		if piece != nil && piece.detached {

			for id := rig.graph[partRoot].parent; id >= 0; id = rig.graph[id].parent {
				var e error
				rootLocal, e = lsystem.ComposeInstanceTransform(cityTRS(records[id].Local), rootLocal, precision)
				if e != nil {
					return rootLocal, e
				}
				rootLocal.Scale = math.Float32frombits(math.Float32bits(rootLocal.Scale) & 0x7fffffff)
			}
		}
		var err error
		rootLocal, err = lsystem.ComposeInstanceTransform(placement, rootLocal, precision)
		if err != nil {
			return rootLocal, err
		}
		rootLocal.Scale = math.Float32frombits(math.Float32bits(rootLocal.Scale) & 0x7fffffff)
	}
	return rootLocal, nil
}

func (m *PlotModel) PieceCurrent(piece *PlotPiece, placement, owner lsystem.DefinitionTransform) (PlotCurrentBounds, string, error) {
	return m.PieceCurrentWithNodes(piece, placement, owner, nil)
}
func (m *PlotModel) PieceCurrentWithNodes(piece *PlotPiece, placement, owner lsystem.DefinitionTransform, aligned PlotNodeTranslations) (PlotCurrentBounds, string, error) {
	return m.PieceRegisteredCurrent(piece, placement, owner, aligned, nil)
}
func (m *PlotModel) PieceRegisteredCurrent(piece *PlotPiece, placement, owner lsystem.DefinitionTransform, aligned PlotNodeTranslations, cuts *PlotCutRegistration) (PlotCurrentBounds, string, error) {
	if cuts != nil && (m == nil || m.Body != cuts.source[0]) {
		return PlotCurrentBounds{}, "", errors.New("foreign Plot CutTree BODY")
	}
	return m.pieceCurrent(piece, placement, owner, aligned, nil, cuts)
}

func plotSourceControllers(r NIFRecordRange, records []NIFRecordRange) (string, error) {
	var pending string
	for ctrl, visited := recordLink(r, "controller"), 0; ctrl >= 0; visited++ {
		if visited >= len(records) || int(ctrl) >= len(records) {
			return "", errors.New("invalid Plot CURRENT controller chain")
		}
		controller := records[ctrl]
		switch controller.Type {
		case "NiTransformController", "NiVisController":
			if input := recordLink(controller, "interpolator"); input >= 0 {
				if int(input) >= len(records) {
					return "", errors.New("invalid Plot CURRENT interpolator reference")
				}
				if pending == "" {
					pending = "Plot CURRENT authored interpolator"
				}
			}
		case "NiMultiTargetTransformController":
		default:
			if pending == "" {
				pending = "Plot CURRENT controller " + controller.Type
			}
		}
		ctrl = recordLink(controller, "next")
	}
	return pending, nil
}

type plotImportedRoot struct {
	object int
	local  lsystem.DefinitionTransform
}

func (m *PlotModel) pieceCurrent(piece *PlotPiece, placement, owner lsystem.DefinitionTransform, aligned PlotNodeTranslations, importedRoot *plotImportedRoot, cuts *PlotCutRegistration) (PlotCurrentBounds, string, error) {
	var empty PlotCurrentBounds
	if m == nil || m.Body == nil {
		return empty, "", errors.New("missing placed plot model")
	}
	rig := m.Body
	records := rig.geometry.Walk.Records
	root := int(rig.geometry.Walk.Roots[0].Value)
	precision := lsystem.DefinitionPrecision24
	partRoot := root
	if piece != nil {
		partRoot = piece.Object
	}
	index := make(map[int]int, len(rig.shapes))
	for i, sh := range rig.shapes {
		index[int(sh.Object)] = i
	}
	var e error
	var rootLocal lsystem.DefinitionTransform
	if importedRoot != nil {
		partRoot, rootLocal = importedRoot.object, importedRoot.local
	} else {
		rootLocal, e = m.pieceLocal(piece, partRoot, placement)
		if e != nil {
			return empty, "", e
		}
	}
	var posed map[int]NIFTransformRaw
	if piece == nil || !piece.Static {
		var ok bool
		posed, ok, e = m.Clip.constantPlotLocals()
		if e != nil {
			return empty, "", e
		}
		if !ok {
			return empty, "Plot CURRENT requires sampled actor bounds", nil
		}
		if _, rootChanged := posed[partRoot]; rootChanged {
			return empty, "Plot CURRENT actor owns placed root", nil
		}
	}
	var visit func(int, lsystem.DefinitionTransform, lsystem.DefinitionTransform, bool) (PlotCurrentBounds, string, error)
	visit = func(id int, parent, posedParent lsystem.DefinitionTransform, hidden bool) (PlotCurrentBounds, string, error) {
		r := records[id]
		if !currentPlainNodeBody(r.Type) && r.Type != "NiBillboardNode" && r.Type != "NiTriShape" && r.Type != "NiTriStrips" {
			return empty, "unsupported Plot CURRENT " + r.Type, nil
		}
		if id != root && (avASCIIName(r.Name) == "sound" || avASCIIName(r.Name) == "effects") {
			return empty, "Plot SOURCE marker detach", nil
		}

		if importedRoot == nil {
			for _, token := range plotExtraActions(r, records) {
				if cuts != nil && cuts.hidden[0][id] && avASCIIName(token) == "cuttree" {
					continue
				}
				if _, ok := aligned[id]; ok && avASCIIName(token) == "contournode" {
					continue
				}
				return empty, "Plot metadata " + token, nil
			}
		}
		if reason, e := plotSourceControllers(r, records); reason != "" || e != nil {
			return empty, reason, e
		}
		local := cityTRS(r.Local)
		if id == partRoot {
			local = rootLocal
		}
		world, e := lsystem.ComposeSceneWorldTransform(parent, local, precision)
		if e != nil {
			return empty, "", e
		}
		alignedWorld := world
		trans, changed := aligned[id]
		if changed {
			local.Translation = [3]float32{trans.X, trans.Y, trans.Z}
			alignedWorld, e = lsystem.ComposeSceneWorldTransform(parent, local, precision)
			if e != nil {
				return empty, "", e
			}
		}
		after := alignedWorld
		if len(posed) != 0 {
			actorLocal := local
			if override, ok := posed[id]; ok {
				actorLocal = cityTRS(&override)
			}
			after, e = lsystem.ComposeSceneWorldTransform(posedParent, actorLocal, precision)
			if e != nil {
				return empty, "", e
			}
		}
		hidden = hidden || r.Flags&1 != 0
		if sh, ok := index[id]; ok {
			if rig.skins[sh] != nil {
				return empty, "Plot CURRENT Skin bounds", nil
			}
			b := rig.shapes[sh].Data.Bounds
			localBound := lsystem.SceneBound{Center: [3]float32{b.Center.X, b.Center.Y, b.Center.Z}, Radius: b.Radius}
			bound, e := lsystem.TransformSceneBound(localBound, world, precision)
			if e != nil {
				return empty, "", e
			}
			out := PlotCurrentBounds{AfterGeometry: bound, BeforeActor: bound, Full: bound}
			if changed {
				out.BeforeActor, e = lsystem.TransformSceneBound(localBound, alignedWorld, precision)
				if e != nil {
					return empty, "", e
				}
				out.Full = out.BeforeActor
			}
			if after != alignedWorld {
				out.Full, e = lsystem.TransformSceneBound(localBound, after, precision)
				if e != nil {
					return empty, "", e
				}
			}
			if !hidden {
				out.Selected = bound
			}
			return out, "", nil
		}
		if !currentPlainNodeBody(r.Type) && r.Type != "NiBillboardNode" {
			return empty, "", fmt.Errorf("plot geometry %d lacks bound", id)
		}
		var out PlotCurrentBounds
		hasChildren := false
		for _, child := range r.References {
			if child.Value < 0 || !strings.HasPrefix(child.Role, "child[") {
				continue
			}
			n := int(child.Value)

			if piece != nil && !piece.Batch && !piece.detached && avASCIIName(records[n].Name) == "shadow" {
				continue
			}
			hasChildren = true
			b, reason, e := visit(n, world, after, hidden)
			if e != nil || reason != "" {
				return empty, reason, e
			}
			if e = out.Append(b); e != nil {
				return empty, "", e
			}
		}
		if r.Type == "NiBillboardNode" && hasChildren {
			if !hidden && out.Selected.Radius == 0 {
				return empty, "Plot billboard selected fold needs its previous center", nil
			}
			if !hidden {
				out.Selected, e = lsystem.BillboardSceneBound(out.Selected, world.Translation, precision)
				if e != nil {
					return empty, "", e
				}
			}
			out.AfterGeometry, e = lsystem.BillboardSceneBound(out.AfterGeometry, world.Translation, precision)
			if e != nil {
				return empty, "", e
			}
			out.BeforeActor, e = lsystem.BillboardSceneBound(out.BeforeActor, world.Translation, precision)
			if e != nil {
				return empty, "", e
			}
			out.Full, e = lsystem.BillboardSceneBound(out.Full, after.Translation, precision)
			if e != nil {
				return empty, "", e
			}
		}
		return out, "", nil
	}
	return visit(partRoot, owner, owner, false)
}

func (m *PlotModel) ContourGeometrySource(piece *PlotPiece, placement lsystem.DefinitionTransform, force *string) (RestShape, lsystem.DefinitionTransform, bool, bool, string, error) {
	var sh RestShape
	var local lsystem.DefinitionTransform
	rig := m.Body
	id := int(rig.geometry.Walk.Roots[0].Value)
	if piece != nil {
		id = piece.Object
	}
	r := rig.geometry.Walk.Records[id]
	name := r.Name
	if piece != nil && piece.batchName != "" {
		name = piece.batchName
	}
	forced := force != nil && avASCIIName(*force) == avASCIIName(name)
	actions := plotExtraActions(r, rig.geometry.Walk.Records)
	token := ""
	if len(actions) > 0 {
		token = avASCIIName(actions[0])
	}
	if !forced && len(actions) > 1 && (token == "contourgeometry" || token == "contourgeometryusez") {
		return sh, local, false, false, "Plot contour replacement shares a metadata payload", nil
	}
	isContour := token == "contourgeometry" || token == "contourgeometryusez"
	if !forced && !isContour {
		return sh, local, false, false, "", nil
	}
	if piece == nil || !piece.Static || !piece.detached || (r.Type != "NiTriShape" && r.Type != "NiTriStrips") || rig.skins[piece.shapeIndex] != nil {
		return sh, local, false, false, "Plot contour subtree requires retained CURRENT", nil
	}
	if forced && token != "" && !isContour {
		return sh, local, false, false, "Plot contour replacement source has " + token, nil
	}
	sh = rig.shapes[piece.shapeIndex]
	if e := rig.copyPlotProperties(&sh, id); e != nil {
		return sh, local, false, false, "", e
	}
	sh = piece.Material(sh)

	sh.Shader = ""
	sh.Hidden = false
	sh.Name = ""
	tr, e := m.pieceLocal(piece, id, placement)

	return sh, tr, true, !forced && token == "contourgeometryusez", "", e
}
