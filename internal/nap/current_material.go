// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type CurrentMaterialState struct {
	Value    NIFMaterialPropertyRaw
	Revision uint32
}

func (p *InlinePlayback) CurrentMaterial(id int32) (CurrentMaterialState, bool) {
	if p == nil || p.Pose == nil || p.Pose.materials[id] == nil {
		return CurrentMaterialState{}, false
	}
	value := *p.Pose.materials[id]
	revision, ok := p.materialRevisions[id]
	if physical := value.current; physical != nil {
		if physical.terminal || physical.material != p.Pose.materials[id] {
			return CurrentMaterialState{}, false
		}
		revision, ok = physical.materialRevision, true
	}
	if !ok {
		return CurrentMaterialState{}, false
	}
	value.current = nil
	return CurrentMaterialState{Value: value, Revision: revision}, true
}

func (i *CurrentImport) CurrentMaterial(record int32) (CurrentMaterialState, bool) {
	if i == nil {
		return CurrentMaterialState{}, false
	}
	return i.controls.CurrentMaterial(record)
}

func (p *InlinePlayback) currentMaterialForWrite(id int32) (*NIFMaterialPropertyRaw, error) {
	if p == nil || p.Pose == nil || p.Pose.materials[id] == nil {
		return nil, errors.New("CURRENT material write has no physical owner")
	}
	if physical := p.Pose.materials[id].current; physical != nil {
		if physical.terminal || physical.material != p.Pose.materials[id] {
			return nil, unsupportedCurrent("CURRENT Material write reached a terminal or foreign physical payload")
		}
	} else if _, ok := p.materialRevisions[id]; !ok {
		return nil, errors.New("CURRENT material write lacks its constructor counter")
	}
	return p.Pose.materials[id], nil
}

func (p *InlinePlayback) writeCurrentMaterialAlpha(id int32, value float32) error {
	if value == -math.MaxFloat32 {
		return nil
	}
	return p.writeSampledCurrentMaterialAlpha(id, value)
}

func (p *InlinePlayback) writeSampledCurrentMaterialAlpha(id int32, value float32) error {
	if !finite32(value) {
		return errors.New("nonfinite CURRENT material alpha")
	}
	m, err := p.currentMaterialForWrite(id)
	if err != nil {
		return err
	}
	p.incrementCurrentMaterialRevision(id, m)
	m.Alpha = value
	return nil
}

func (p *InlinePlayback) writeCurrentMaterialColor(id int32, selector uint16, value [3]float32) error {
	for _, v := range value {
		if !finite32(v) {
			return errors.New("nonfinite CURRENT material color")
		}
	}
	if value == [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32} {
		return nil
	}
	selector &= 7
	if selector > 3 {
		return nil
	}
	m, err := p.currentMaterialForWrite(id)
	if err != nil {
		return err
	}
	storeCurrentMaterialColor(m, selector, value, func() { p.incrementCurrentMaterialRevision(id, m) })
	return nil
}

func storeCurrentMaterialColor(m *NIFMaterialPropertyRaw, selector uint16, value [3]float32, modified func()) {
	var target *NIFVec3
	switch selector {
	case 0:
		target = &m.Ambient
	case 1:
		target = &m.Diffuse
	case 2:
		target = &m.Specular
	case 3:
		target = &m.Emissive
	}
	clamp := func(v float32) float32 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	target.X, target.Y = clamp(value[0]), clamp(value[1])
	modified()
	target.Z = clamp(value[2])
}

func (p *InlinePlayback) incrementCurrentMaterialRevision(id int32, m *NIFMaterialPropertyRaw) {
	if m.current != nil {
		m.current.materialRevision++
	} else {
		p.materialRevisions[id]++
	}
}
