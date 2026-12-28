// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"maps"
	"strings"
)

func (r *Rig) copyPlotProperties(shape *RestShape, id int) error {
	props := make(map[string]int32)
	if parent := r.graph[id].parent; parent >= 0 {
		maps.Copy(props, r.graph[parent].props)
	}
	for _, ref := range r.geometry.Walk.Records[id].References {
		if ref.Value >= 0 && strings.HasPrefix(ref.Role, "property[") {
			kind := r.geometry.Walk.Records[ref.Value].Type
			props[kind] = ref.Value
			if kind == "NiZBufferProperty" {
				shape.localDepthProperties++
			}
		}
	}
	if maps.Equal(props, r.graph[id].props) {
		return nil
	}
	if len(r.sourceData) == 0 {
		return errors.New("copied Plot properties require their immutable source")
	}
	shape.Texturing, shape.Material, shape.Alpha, shape.Specular, shape.TextureFiles = nil, nil, nil, nil, nil
	if e := shape.BindSurface(r.sourceData, r.geometry.Header, r.geometry.Walk.Records, props); e != nil {
		return e
	}
	var e error
	shape.Raster, e = EffectiveRaster(r.sourceData, r.geometry.Header, r.geometry.Walk.Records, props)
	return e
}

func (p *Pose) animationRig() *Rig {
	if p.animationSource != nil {
		return p.animationSource
	}
	return p.rig
}

func (s *PlotMetadata) Instance() (*Pose, error) {
	if s == nil || s.phase != plotActorDone {
		return nil, errors.New("cannot draw incomplete Plot CURRENT")
	}
	r := *s.source
	geometry := *r.geometry
	geometry.Walk.Records = make([]NIFRecordRange, len(s.nodes))
	copy(geometry.Walk.Records, r.geometry.Walk.Records)
	r.geometry = &geometry
	r.graph = make([]sceneObject, len(s.nodes))
	r.order, r.shapes, r.skins = nil, nil, nil
	for id, node := range s.nodes {
		r.graph[id].parent = -1
		if node == nil {
			continue
		}
		record := s.source.geometry.Walk.Records[node.source]
		local := rawPlotTransform(node.local)
		record.Local, record.Flags, record.Index = &local, node.flags, uint32(id)
		if node.replaced {
			record.Name, record.Shader, record.References = "", "", nil
		}
		geometry.Walk.Records[id] = record
	}
	var visit func(int)
	visit = func(id int) {
		n := s.nodes[id]
		r.graph[id].parent, r.graph[id].order = n.parent, len(r.order)
		r.order = append(r.order, id)
		if n.shape != nil {
			shape := n.currentShape()
			shape.Object = uint32(id)
			r.shapes = append(r.shapes, shape)
			r.skins = append(r.skins, nil)
		}
		for _, child := range n.children {
			if child >= 0 {
				visit(child)
			}
		}
	}
	visit(s.root)
	p := r.Instance()
	p.animationSource = s.source
	p.plotCutHidden = make(map[int]bool, len(r.order))
	for id, n := range s.nodes {
		if n != nil {
			p.plotCutHidden[id] = n.flags&1 != 0
		}
	}
	return p, nil
}
