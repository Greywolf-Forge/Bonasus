//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"
)

func (p *currentUnitProgram) needsDisplayPan() bool {
	return p != nil && !p.sourceClipped && p.rawSkin != nil && (p.rawSkin.mech || p.rawSkin.gloss)
}

func (p *currentUnitRawSkinProgram) displayPanShader(code string) (string, bool) {
	const vertex = "void vertex(){"
	const position = "vec4 unit_source_world = vec4(source_world,1.);"
	const incident = "vec3 unit_incident = source_world - unit_inverse_eye;"
	if p == nil || (!p.mech && !p.gloss) || strings.Contains(code, "unit_display_pan") ||
		strings.Count(code, vertex) != 1 || p.mech && (strings.Count(code, position) != 1 || strings.Count(code, unitSourcePosition) != 1) ||
		p.gloss && strings.Count(code, incident) != 1 {
		return code, false
	}
	code = strings.Replace(code, vertex, "uniform vec2 unit_display_pan = vec2(0.);\nuniform vec3 unit_display_zoom = vec3(0.);\n"+vertex, 1)
	if p.mech {
		code = strings.Replace(code, position, position+`
    if (unit_display_pan != vec2(0.)) { unit_source_world.xy -= unit_display_pan; }`, 1)
		code = strings.Replace(code, unitSourcePosition, unitSourcePosition+`
    if (unit_display_zoom != vec3(0.)) { POSITION = PROJECTION_MATRIX * (MODELVIEW_MATRIX * vec4(VERTEX,1.)); }`, 1)
	}
	if p.gloss {
		code = strings.Replace(code, incident, `if (unit_display_pan != vec2(0.)) { unit_inverse_eye.xy += unit_display_pan; }
    if (unit_display_zoom != vec3(0.)) { unit_inverse_eye += unit_display_zoom; }
    `+incident, 1)
	}
	return code, true
}

type unitPanBinding struct {
	figure *spatialFigure
	index  int
	group  *skinBatch
}

type unitPanScene struct {
	bindings []unitPanBinding
	offset   vec2
	zoom     vec3
	blocked  bool
	previous bool
}

func (v *unitPanScene) capture(ordered []currentUnitDrawPass) {
	clear(v.bindings)
	v.bindings = v.bindings[:0]
	v.blocked = false
	for i := range ordered {
		pass := &ordered[i]
		if pass.target != nil || pass.figure == nil || pass.flag != nil || pass.report.OrdinaryEffect {
			continue
		}
		for j := 0; j < pass.reached; j++ {
			part := &pass.figure.parts[j]
			if !part.visible || !part.currentProgram.needsDisplayPan() {
				continue
			}
			if !part.currentProgram.panProgram || part.skinGroup != nil && (part.skinGroup.hidden || part.skinGroup.panMaterial == nil) {
				v.blocked = true
				return
			}

			if part.skinGroup == nil || part.skinSlot == 0 {
				v.bindings = append(v.bindings, unitPanBinding{pass.figure, j, part.skinGroup})
			}
		}
	}
}

func (b unitPanBinding) material() nodeRef {
	return b.resolve(false)
}

func (b unitPanBinding) resolve(previous bool) nodeRef {
	parts := b.figure.parts
	if previous {
		if b.figure.current == nil || b.figure.current.spare == nil {
			return nil
		}
		parts = b.figure.current.spare.parts
	}
	if b.index >= len(parts) {
		return nil
	}
	part := &parts[b.index]
	if !part.currentProgram.needsDisplayPan() || !part.currentProgram.panProgram || part.skinGroup != b.group {
		return nil
	}
	if b.group == nil {
		return part.material
	}
	if b.group.hidden || part.skinSlot != 0 {
		return nil
	}
	return b.group.panMaterial
}

func (v *unitPanScene) apply(s *scene, offset vec2) error {
	return v.applyView(s, offset, vec3{})
}

func (v *unitPanScene) applyView(s *scene, offset vec2, zoom vec3) error {
	if offset == v.offset && zoom == v.zoom {
		return nil
	}
	for _, binding := range v.bindings {
		material := binding.resolve(v.previous)
		if material == nil {
			return errors.New("resident pan lost its Unit view material")
		}
		if offset != v.offset {
			s.set(material, "set_shader_parameter", "unit_display_pan", offset)
		}
		if zoom != v.zoom {
			s.set(material, "set_shader_parameter", "unit_display_zoom", zoom)
		}
		if s.err != nil {
			return s.err
		}
	}
	v.offset, v.zoom = offset, zoom
	return nil
}
