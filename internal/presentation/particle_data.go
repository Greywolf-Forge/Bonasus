// SPDX-License-Identifier: MIT

package presentation

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"bonasusx5/internal/nap"
)

type ParticleTemplate struct {
	Surface            nap.RestShape
	material           *nap.InlineMaterial
	texture            *nap.InlineTexture
	Raster             nap.InlineRaster
	DrawIssue          string
	worldPath          birthPath
	System, DataRecord uint32
	Occurrence         int
	materialEpoch      int
	scopedEffect       bool
	simplePath         bool
	WorldSpace         bool
	Data               *nap.NIFParticleData
	Emission           *nap.EmissionPlan
	births             map[int32]*birthPlan
	updates            []particleModifier
	EmissionIssue      string
}

type ParticleData struct {
	retirePhase        uint8
	physicalPayload    *particleDataPayload
	snapshot           particleDataSnapshotHeader
	current            nap.CurrentParticleDataReference
	drawBorrow         nap.CurrentParticleDataDrawBorrow
	retired            bool
	mesh               *particleMeshDataCurrent
	Source             *nap.NIFParticleData
	Positions, Normals []nap.NIFVec3
	Colors             []nap.NIFVec4
	Bound              nap.NIFBoundingSphere
	nap.NIFParticleArrays
	Active, Added, Base uint16
}

func particleTemplates(w *nap.NIFRecordWalk, physical bool, detached ...int32) ([]ParticleTemplate, error) {
	if len(w.Roots) == 0 || w.Roots[0].Value < 0 {
		return nil, errors.New("effect has no file root")
	}
	type visit struct {
		index  int32
		leave  bool
		parent *birthNode
	}

	stack := make([]visit, 0, len(detached)+1)
	for i := len(detached) - 1; i >= 0; i-- {
		stack = append(stack, visit{index: detached[i]})
	}
	stack = append(stack, visit{index: w.Roots[0].Value})
	active := make([]bool, len(w.Records))
	var systems []ParticleTemplate
	var systemNodes []*birthNode
	objects := map[int32][]*birthNode{}
	shared := map[int32]ParticleTemplate{}
	occurrence, materialEpoch := 0, 0
	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if it.index < 0 || int(it.index) >= len(w.Records) {
			return nil, errors.New("effect root or child outside record table")
		}
		idx := it.index
		if it.leave {
			active[idx] = false
			continue
		}
		if active[idx] {
			return nil, fmt.Errorf("effect child cycle at %d", idx)
		}
		if physical && len(objects[idx]) != 0 {
			continue
		}
		active[idx] = true
		stack = append(stack, visit{index: idx, leave: true})
		rec := &w.Records[idx]
		node := &birthNode{parent: it.parent, record: rec, occurrence: occurrence}
		objects[idx] = append(objects[idx], node)
		if rec.Type == "NiParticleSystem" || rec.Type == "NiMeshParticleSystem" {
			var data int32 = -1
			for _, link := range rec.References {
				if link.Role == "geometry-data" {
					data = link.Value
					break
				}
			}
			if data < 0 || int(data) >= len(w.Records) || w.Records[data].ParticleData == nil || rec.ParticleWorldSpace == nil {
				return nil, fmt.Errorf("particle system %d has no typed system/data pair", idx)
			}
			tpl, ok := shared[idx]
			if !ok {
				tpl = ParticleTemplate{System: uint32(idx), DataRecord: uint32(data), WorldSpace: *rec.ParticleWorldSpace, Data: w.Records[data].ParticleData}
				if plan, err := nap.PrepareEmission(w, idx); err != nil {
					tpl.EmissionIssue = err.Error()
				} else {
					tpl.Emission = plan
				}
				shared[idx] = tpl
			}
			tpl.Occurrence, tpl.materialEpoch = occurrence, materialEpoch
			systems = append(systems, tpl)
			systemNodes = append(systemNodes, node)
		} else if rec.Local != nil && rec.Type != "NiNode" {

			materialEpoch++
		}
		occurrence++
		for i := len(rec.References) - 1; i >= 0; i-- {
			ref := rec.References[i]
			if ref.Value >= 0 && strings.HasPrefix(ref.Role, "child[") {
				stack = append(stack, visit{index: ref.Value, parent: node})
			}
		}
	}
	if physical {

		for i := range w.Records {
			parent := objects[int32(i)]
			if len(parent) == 0 {
				continue
			}
			for _, ref := range w.Records[i].References {
				if child := objects[ref.Value]; len(child) != 0 && strings.HasPrefix(ref.Role, "child[") {
					child[0].parent = parent[0]
				}
			}
		}
	}
	for i, node := range systemNodes {
		var err error
		systems[i].worldPath, err = staticBirthPath(node, w)
		if err != nil {
			systems[i].DrawIssue = err.Error()
		}

		systems[i].births, systems[i].updates = systemBirthPlans(w, node, objects)
	}
	return systems, nil
}

func cloneParticleArrays(a nap.NIFParticleArrays) nap.NIFParticleArrays {
	return nap.NIFParticleArrays{Radii: slices.Clone(a.Radii), Sizes: slices.Clone(a.Sizes), Rotations: slices.Clone(a.Rotations), Angles: slices.Clone(a.Angles), Axes: slices.Clone(a.Axes), RotationSpeeds: slices.Clone(a.RotationSpeeds), Descriptions: slices.Clone(a.Descriptions)}
}

func particleSlots[T any](v []T, present bool, n uint16) bool {
	return (v != nil) == present && (!present || len(v) == int(n))
}
func newParticleData(s *nap.NIFParticleData, process *ParticleProcess) (ParticleData, error) {
	if s == nil {
		return ParticleData{}, errors.New("typed NiPSysData required")
	}
	g := &s.Geometry
	count := g.VertexCount
	if (count != 0 && !g.HasVertices) || len(g.Tangents)+len(g.Bitangents)+len(g.UVSets) != 0 || g.AdditionalGeometryData != -1 {
		return ParticleData{}, errors.New("particle geometry requires an additional live data provider")
	}
	if s.Active > count || uint32(s.Base)+uint32(s.Added) > uint32(count) {
		return ParticleData{}, errors.New("particle counts exceed retained storage")
	}
	if !particleSlots(g.Vertices, g.HasVertices, count) || !particleSlots(g.Normals, g.HasNormals, count) || !particleSlots(g.VertexColors, g.HasVertexColors, count) || len(s.Descriptions) != int(count) {
		return ParticleData{}, errors.New("particle geometry or description slots do not match capacity")
	}
	if !particleSlots(s.Radii, s.RadiiFlag != 0, count) || !particleSlots(s.Sizes, s.SizesFlag != 0, count) || !particleSlots(s.Rotations, s.RotationsFlag != 0, count) || !particleSlots(s.Angles, s.AnglesFlag != 0, count) || !particleSlots(s.Axes, s.AxesFlag != 0, count) || !particleSlots(s.RotationSpeeds, s.RotationSpeedsFlag != 0, count) {
		return ParticleData{}, errors.New("optional particle array shape differs from its source flag and capacity")
	}
	value := ParticleData{Source: s, Positions: slices.Clone(g.Vertices), Normals: slices.Clone(g.Normals), Colors: slices.Clone(g.VertexColors), Bound: g.Bounds, NIFParticleArrays: cloneParticleArrays(s.NIFParticleArrays), Active: s.Active, Added: s.Added, Base: s.Base}
	if err := value.loadParticleArrayDefaults(process); err != nil {
		return value, err
	}
	if s.Mesh != nil {
		var err error
		value.mesh, err = loadParticleMeshData(s)
		if err != nil {
			return value, err
		}
	}
	return value, nil
}

func (p *ParticleData) Clone() ParticleData {
	v := *p
	v.current = nap.CurrentParticleDataReference{}
	v.physicalPayload = nil
	v.retired = false
	v.Positions = slices.Clone(p.Positions)
	v.Normals = slices.Clone(p.Normals)
	v.Colors = slices.Clone(p.Colors)
	v.NIFParticleArrays = cloneParticleArrays(p.NIFParticleArrays)
	return v
}

func (p *ParticleData) Reserve() (uint16, bool) {
	if p.Added == 0 {
		p.Base = p.Active
	}
	next := uint32(p.Base) + uint32(p.Added)
	if next >= uint32(p.Source.Geometry.VertexCount) {
		return 0, false
	}
	p.Added++
	return uint16(next), true
}

func moveParticleSlot[T any](slots []T, to, from uint16, optional bool, field string) error {
	if optional && slots == nil {
		return nil
	}
	if int(from) >= len(slots) || int(to) >= len(slots) {
		return fmt.Errorf("ParticleData %s copy lacks reached storage (%d <- %d)", field, to, from)
	}
	slots[to] = slots[from]
	return nil
}

func (p *ParticleData) Remove(index uint16) error {
	if p == nil {
		return errors.New("ParticleData Remove has a NULL receiver")
	}
	if p.mesh != nil || p.current.Type() == "NiMeshPSysData" {
		return p.removeCurrentMeshParticle(index)
	}
	return p.removeParticleBase(index)
}

func (p *ParticleData) removeParticleBase(index uint16) error {
	last := p.Active - 1
	if index != last {
		if err := moveParticleSlot(p.Positions, index, last, false, "particle array: positions"); err != nil {
			return err
		}
		if err := moveParticleSlot(p.Colors, index, last, true, "particle array: colors"); err != nil {
			return err
		}
		if err := moveParticleSlot(p.Normals, index, last, true, "particle array: normals"); err != nil {
			return err
		}
		if err := moveParticleSlot(p.Radii, index, last, true, "particle array: radii"); err != nil {
			return err
		}
		if err := moveParticleSlot(p.Sizes, index, last, true, "particle array: sizes"); err != nil {
			return err
		}
		if err := moveParticleSlot(p.Rotations, index, last, true, "particle array: rotations"); err != nil {
			return err
		}
		if err := moveParticleSlot(p.Angles, index, last, true, "particle array: angles"); err != nil {
			return err
		}
		if err := moveParticleSlot(p.Axes, index, last, true, "particle array: axes"); err != nil {
			return err
		}
	}
	p.Active--
	if index != last {
		if err := moveParticleSlot(p.Descriptions, index, last, false, "particle array: descriptions"); err != nil {
			return err
		}
		if err := moveParticleSlot(p.RotationSpeeds, index, last, true, "particle array: rotation speeds"); err != nil {
			return err
		}
	}
	return nil
}

func (p *ParticleData) Publish() error {
	if p == nil {
		return errors.New("ParticleData Publish has a NULL receiver")
	}
	if p.mesh != nil || p.current.Type() == "NiMeshPSysData" {
		return p.publishCurrentMeshParticles()
	}
	return p.publishParticleBase()
}

func (p *ParticleData) publishParticleBase() error {
	base, added, cursor := p.Base, p.Added, p.Active
	if cursor < base {
		p.Active = base + added
		for cursor < p.Base && p.Active > p.Base {
			if err := p.Remove(cursor); err != nil {
				return err
			}
			cursor++
		}
		if cursor < p.Base {
			p.Active = cursor
		}
	} else {
		p.Active = cursor + added
	}
	p.Added = 0
	p.Base = p.Active
	return nil
}
