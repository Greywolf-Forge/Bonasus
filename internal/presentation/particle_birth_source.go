// SPDX-License-Identifier: MIT
package presentation

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type birthNode struct {
	occurrence int
	parent     *birthNode
	record     *nap.NIFRecordRange
}
type birthPath []*birthNode
type birthPlan struct {
	volume    *nap.NIFVolumeEmitter
	mesh      *nap.NIFMeshEmitter
	kind      string
	frame     particleWorldPair
	rotations []*nap.NIFParticleRotation
	issue     string
}
type particleWorldPair struct{ system, emitter birthPath }
type birthFrame struct {
	origin  [3]float32
	process *ParticleProcess
}

func staticBirthPath(n *birthNode, w *nap.NIFRecordWalk) (birthPath, error) {
	var path birthPath
	for ; n != nil; n = n.parent {
		r := n.record
		if r.Local == nil || r.BillboardMode != nil {
			return nil, fmt.Errorf("current world transform unavailable for %s %d", r.Type, r.Index)
		}
		controller := int32(-1)
		for _, l := range r.References {
			if l.Role == "controller" {
				controller = l.Value
				break
			}
		}
		seen := map[int32]bool{}
		for controller >= 0 {
			if int(controller) >= len(w.Records) || seen[controller] {
				return nil, errors.New("invalid current world controller chain")
			}
			seen[controller] = true
			c := &w.Records[controller]
			if c.Clock == nil || (!strings.HasPrefix(c.Type, "NiPSys") && c.Type != "NiVisController") {
				return nil, fmt.Errorf("current world depends on %s %d", c.Type, c.Index)
			}
			controller = c.Clock.Next
		}
		path = append(path, n)
	}
	slices.Reverse(path)
	return path, nil
}

func (p birthPath) current(origin [3]float32, scale float32, attached bool) (lsystem.DefinitionTransform, error) {
	id := [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	world := lsystem.DefinitionTransform{Rotation: id, Scale: 1, Translation: origin}
	for i, n := range p {
		rec := n.record
		v := rec.Local
		local := lsystem.DefinitionTransform{Rotation: [9]float32(v.Rotation), Translation: [3]float32{v.Translation.X, v.Translation.Y, v.Translation.Z}, Scale: v.Scale}
		if i == 0 && !attached {
			world = local
		} else {
			if i == 0 {
				local.Scale = float32(math.Abs(float64(float32(local.Scale * scale))))
			}
			var err error
			world, err = lsystem.ComposeSceneWorldTransform(world, local, lsystem.DefinitionPrecision24)
			if err != nil {
				return world, err
			}
		}

		if rec.ParticleWorldSpace != nil && *rec.ParticleWorldSpace {
			world.Rotation = id
			world.Translation = [3]float32{}
		}
	}
	return world, lsystem.ValidateInstanceTransform(world)
}

func currentBirthPath(n *birthNode) birthPath {
	var path birthPath
	for ; n != nil; n = n.parent {
		path = append(path, n)
	}
	slices.Reverse(path)
	return path
}

func worldPair(object int32, system *birthNode, objects map[int32][]*birthNode) (particleWorldPair, string) {
	var pair particleWorldPair
	if object < 0 {
		return pair, ""
	}
	var target *birthNode
	if possible := objects[object]; len(possible) == 1 {
		target = possible[0]
	} else {
		for n := system; n != nil; n = n.parent {
			if int32(n.record.Index) == object {
				target = n
				break
			}
		}
	}
	if target == nil {
		return pair, fmt.Sprintf("modifier object %d lacks a unique current occurrence", object)
	}
	pair.system = currentBirthPath(system)
	pair.emitter = currentBirthPath(target)
	return pair, ""
}

func systemBirthPlans(w *nap.NIFRecordWalk, sys *birthNode, objects map[int32][]*birthNode) (map[int32]*birthPlan, []particleModifier) {
	var mods []*nap.NIFRecordRange
	var rotations []*nap.NIFParticleRotation
	var issue string
	for _, l := range sys.record.References {
		if !strings.HasPrefix(l.Role, "particle-modifier[") || l.Value < 0 {
			continue
		}
		if int(l.Value) >= len(w.Records) {
			issue = "particle initializer outside source"
			continue
		}
		r := &w.Records[l.Value]
		if r.Modifier == nil {
			issue = "missing particle initializer"
			continue
		}
		mods = append(mods, r)
	}
	slices.SortStableFunc(mods, func(a, b *nap.NIFRecordRange) int {
		return cmp.Compare(loadedParticleModifierOrder(a), loadedParticleModifierOrder(b))
	})
	for _, r := range mods {
		switch r.Type {
		case "NiPSysRotationModifier":
			if r.Modifier.Rotation == nil {
				issue = "missing particle rotation"
			} else {
				rotations = append(rotations, r.Modifier.Rotation)
			}
		case "NiPSysAgeDeathModifier", "NiPSysPositionModifier", "NiPSysGrowFadeModifier", "NiPSysColorModifier", "NiPSysBoundUpdateModifier", "NiPSysGravityModifier", "NiPSysDragModifier", "NiPSysBoxEmitter", "NiPSysCylinderEmitter", "NiPSysSpawnModifier", "NiPSysSphereEmitter", "NiPSysMeshEmitter", "NiPSysColliderManager":
		default:
			issue = "unqualified particle initializer " + r.Type
		}
	}
	var out map[int32]*birthPlan
	for _, r := range mods {
		if r.Modifier.Volume == nil && r.Modifier.Mesh == nil {
			continue
		}
		if out == nil {
			out = make(map[int32]*birthPlan)
		}
		plan := &birthPlan{kind: r.Type, volume: r.Modifier.Volume, mesh: r.Modifier.Mesh, rotations: rotations, issue: issue}
		out[int32(r.Index)] = plan
		if plan.issue != "" {
			continue
		}
		if plan.mesh != nil {
			if r.Type != "NiPSysMeshEmitter" {
				plan.issue = "unqualified concrete Mesh emitter " + r.Type
			}
			continue
		}
		if r.Type != "NiPSysBoxEmitter" && r.Type != "NiPSysCylinderEmitter" && r.Type != "NiPSysSphereEmitter" {
			plan.issue = "unqualified concrete emission volume " + r.Type
			continue
		}
		plan.frame, plan.issue = worldPair(plan.volume.Object, sys, objects)

	}
	var updates []particleModifier
	for _, r := range mods {
		m := particleModifier{source: r, spawn: -1}
		if g := r.Modifier.Gravity; g != nil {
			m.frame, m.issue = worldPair(g.Object, sys, objects)
		}
		for _, l := range r.References {
			switch l.Role {
			case "spawn-modifier":
				m.spawn = l.Value
			case "color-data":
				if l.Value >= 0 && int(l.Value) < len(w.Records) {
					m.color = w.Records[l.Value].ColorKeys
				}
			}
		}
		updates = append(updates, m)
	}
	return out, updates
}
