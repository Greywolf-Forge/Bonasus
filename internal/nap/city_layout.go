// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/lsystem"
	"errors"
	"fmt"
	"math"
	"strings"
)

type CityPart struct {
	Root        int
	Label       string
	Shadow      bool
	Local       lsystem.DefinitionTransform
	Shapes      []CityShape
	MotionIssue string
	motion      *cityChannels

	belowRoot *lsystem.DefinitionTransform
}

func (part *CityPart) AtRoot(root lsystem.DefinitionTransform, p lsystem.DefinitionPrecision) (lsystem.DefinitionTransform, error) {
	if !part.Shadow {
		return root, nil
	}
	if part.belowRoot == nil {
		return root, errors.New("City shadow lacks its root transform")
	}
	v, err := lsystem.ComposeInstanceTransform(root, *part.belowRoot, p)
	v.Scale = math.Float32frombits(math.Float32bits(v.Scale) & 0x7fffffff)
	return v, err
}

type CityShape struct {
	Shape  *RestShape
	Local  lsystem.DefinitionTransform
	Hidden bool
	motion *cityShapeMotion

	LocalEffects bool
}

func cityTRS(t *NIFTransformRaw) lsystem.DefinitionTransform {
	return lsystem.DefinitionTransform{Rotation: t.Rotation, Translation: [3]float32{t.Translation.X, t.Translation.Y, t.Translation.Z}, Scale: t.Scale}
}
func cityIdentity() lsystem.DefinitionTransform {
	return lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
}

func (p *Pose) citySkin(index int, profile *SkinCPUProjection) (*RestShape, error) {
	skin := p.rig.skins[index]
	sh := &p.Shapes[index]
	sh.Data = p.sourceShapeData(index)
	if skin.indexed != nil {
		if err := p.materializeGeometry(index, matrixRawIdentity()); err != nil {
			return nil, err
		}
	} else if err := p.deformOrdinarySkin(profile, skin, sh); err != nil {
		return nil, err
	}
	sh.Data.Vertices, sh.Data.Normals = sh.Positions, sh.Normals
	sh.Coordinates = ShapeModelLocal
	return sh, nil
}

func (r *Rig) CityParts(target string, named, generic bool, profile *SkinCPUProjection) ([]CityPart, bool, error) {

	if r == nil || r.geometry == nil || len(r.geometry.Walk.Roots) == 0 {
		return nil, false, errors.New("city model requires its loaded scene root")
	}
	records := r.geometry.Walk.Records
	root := int(r.geometry.Walk.Roots[0].Value)
	if root < 0 || root >= len(records) || records[root].Local == nil {
		return nil, false, errors.New("invalid City model root")
	}
	node := func(i int) bool { return strings.HasSuffix(records[i].Type, "Node") }
	removed := map[int]bool{}
	walk := func(start int, include bool, f func(int) bool) (int, bool) {
		stack := []int{start}
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if i < 0 || removed[i] {
				continue
			}
			if (include || i != start) && f(i) {
				return i, true
			}
			if !node(i) {
				continue
			}
			refs := records[i].References
			for j := len(refs) - 1; j >= 0; j-- {
				ref := refs[j]
				if strings.HasPrefix(ref.Role, "child[") && ref.Value >= 0 {
					stack = append(stack, int(ref.Value))
				}
			}
		}
		return -1, false
	}
	if named {
		at, ok := walk(root, true, func(i int) bool { return strings.EqualFold(records[i].Name, target) })
		if !ok || !node(at) {
			return nil, false, nil
		}
		root = at
	}
	if !node(root) {
		return nil, false, errors.New("City file does not supply a NiNode")
	}
	shapeIndex := make(map[int]int, len(r.shapes))
	for i := range r.shapes {
		shapeIndex[int(r.shapes[i].Object)] = i
	}

	local := func(i int) lsystem.DefinitionTransform {
		v := cityTRS(records[i].Local)
		if named && i == root {
			v.Translation = [3]float32{}
		}
		return v
	}
	extracted := func(record int, part *CityPart) (lsystem.DefinitionTransform, error) {
		v := local(record)
		for i := record; i != root; {
			i = r.graph[i].parent
			if i < 0 {
				return v, errors.New("City extract lost its clone root")
			}
			if i == root && part.Shadow {
				child := v
				part.belowRoot = &child
			}
			var e error
			v, e = lsystem.ComposeInstanceTransform(local(i), v, lsystem.DefinitionPrecision24)
			if e != nil {
				return v, e
			}
			v.Scale = math.Float32frombits(math.Float32bits(v.Scale) & 0x7fffffff)
		}
		return v, nil
	}
	var pose *Pose
	makePart := func(record int, shadow bool) (CityPart, error) {
		part := CityPart{Root: record, Shadow: shadow, Label: records[record].Name}
		v, e := extracted(record, &part)
		part.Local = v
		if e != nil {
			return part, e
		}
		type state struct {
			i            int
			local        lsystem.DefinitionTransform
			hidden       bool
			localEffects bool
		}
		stack := []state{{i: record, local: cityIdentity()}}
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			src := records[n.i]
			local := n.local
			hidden := n.hidden || src.Flags&1 != 0
			localEffects := n.localEffects
			for _, ref := range src.References {
				if !strings.HasPrefix(ref.Role, "effect[") || ref.Value < 0 {
					continue
				}
				switch records[ref.Value].Type {
				case "NiDirectionalLight", "NiAmbientLight", "NiPointLight", "NiSpotLight":
				default:
					localEffects = true
				}
			}
			if n.i != record {
				local, e = lsystem.ComposeInstanceTransform(n.local, cityTRS(src.Local), lsystem.DefinitionPrecision24)
				if e != nil {
					return part, e
				}
			}
			if j, ok := shapeIndex[n.i]; ok {
				shape := &r.shapes[j]
				if r.skins[j] != nil {
					if pose == nil {
						pose = r.Instance()
						if err := pose.applyGraph(nil); err != nil {
							return part, err
						}
					}
					shape, e = pose.citySkin(j, profile)
					if e != nil {
						return part, fmt.Errorf("City shape #%d: %w", n.i, e)
					}
				}
				part.Shapes = append(part.Shapes, CityShape{Shape: shape, Local: local, Hidden: hidden, LocalEffects: localEffects})
			}
			if !node(n.i) {
				continue
			}
			for j := len(src.References) - 1; j >= 0; j-- {
				ref := src.References[j]
				if strings.HasPrefix(ref.Role, "child[") && ref.Value >= 0 && !removed[int(ref.Value)] {
					stack = append(stack, state{i: int(ref.Value), local: local, hidden: hidden, localEffects: localEffects})
				}
			}
		}
		return part, nil
	}
	var out []CityPart
	for {
		id, ok := walk(root, false, func(i int) bool { return strings.EqualFold(records[i].Name, "SHADOW") })
		if !ok {
			break
		}
		part, e := makePart(id, true)
		if e != nil {
			return nil, false, e
		}
		out = append(out, part)
		removed[id] = true
	}
	building := root
	if generic {
		if id, ok := walk(root, false, func(i int) bool { return strings.EqualFold(records[i].Name, "BUILDING") }); ok {
			building = id
		}
	}
	part, e := makePart(building, false)
	if e != nil {
		return nil, false, e
	}
	out = append(out, part)
	r.bindCityMotion(out, shapeIndex, profile)
	return out, true, nil
}
