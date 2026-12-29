//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"fmt"
	"math"
	"unsafe"
)

type ParticleDrawReport struct {
	Owner                      uint64 `json:",omitempty"`
	Effect                     string
	System                     uint32
	Active, Capacity, Vertices int
	Builds, Uploads            uint64
	Drawn                      bool
	WaitingForMaterialSource   bool   `json:",omitempty"`
	Issue                      string `json:",omitempty"`
}
type particleMesh struct {
	fogState        *currentMapFogState
	materialVariant [2]bool
	rebuild         bool
	code            string
	texture         cachedTexture
	glow            cachedTexture
	figure          spatialFigure
	uv              []nap.NIFVec2
	fog             *C.x5_texture
	cameraAxes      [2][3]float32
	sampled         bool
	pose            float32
	world           lsystem.DefinitionTransform
	report          ParticleDrawReport
	litCurrent      bool
	lighting        presentation.ParticleLighting
	emissive        nap.NIFVec3
	sun             [3]float32
	used            int
}

func particleTopology(count int, reverseWinding bool) ([]nap.NIFVec2, []int32) {
	uv := make([]nap.NIFVec2, 4*count)
	idx := make([]int32, 6*count)
	corners := [4]nap.NIFVec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}}

	order := [6]int32{0, 1, 2, 0, 2, 3}
	if reverseWinding {
		order[1], order[2] = order[2], order[1]
		order[4], order[5] = order[5], order[4]
	}
	for i := range count {
		copy(uv[4*i:], corners[:])
		base := int32(i * 4)
		for j, offset := range order {
			idx[6*i+j] = base + offset
		}
	}
	return uv, idx
}

func (l *Land) fillParticleVertices(view *presentation.CityParticleView, world lsystem.DefinitionTransform, plotSize float32, p *spatialPart) error {
	right, up := l.unitCameraAxes()
	return l.fillParticleVerticesInView(view, world, plotSize, right, up, vec3{}, p)
}

func (l *Land) fillParticleVerticesInView(view *presentation.CityParticleView, world lsystem.DefinitionTransform, plotSize float32, right, up [3]float32, shift vec3, p *spatialPart) error {
	data := view.Current
	if err := data.QuadCorners(world, right, up, p.points); err != nil {
		return err
	}
	return l.mapParticleQuadVertices(data.Active, data.Colors, world, plotSize, shift, p)
}

func (l *Land) mapParticleQuadVertices(active uint16, colors []nap.NIFVec4, world lsystem.DefinitionTransform, plotSize float32, shift vec3, p *spatialPart) error {
	return l.currentDrawContext(plotSize, shift).packParticleQuadVertices(active, colors, world, p)
}

func (c currentDrawContext) packParticleQuadVertices(active uint16, colors []nap.NIFVec4, world lsystem.DefinitionTransform, p *spatialPart) error {
	n := int(active)
	if n == 0 {
		return nil
	}
	if p == nil || len(p.points) < 4*n || len(p.colors) < 4*n || colors != nil && len(colors) < n {
		return errors.New("particle quad packing lacks the active vertex or color span")
	}
	space := c.space
	switch space.kind {
	case currentDrawMap:
		if !(space.plot > 0) || math.IsInf(float64(space.plot), 0) || c.legacyMap == nil || c.legacyMap.units == nil {
			return errors.New("particle map draw lacks its finite plot size or height owner")
		}
	case currentDrawSourceWorld:
	default:
		return errors.New("particle quad packing lacks a draw space")
	}
	for i := range n {
		color := [4]byte{255, 255, 255, 255}
		if colors != nil {
			color = packedCityColor(colors[i])
		}
		for j := range 4 {
			k := 4*i + j
			v := p.points[k]
			var pt [3]float32
			for a := range 3 {
				r := world.Rotation[3*a : 3*a+3]

				first, last := 0, 1
				if a == 0 {
					first, last = 1, 0
				}
				rot := float32(float32(float32(r[2]*v[2])+float32(r[first]*v[first])) + float32(r[last]*v[last]))
				pt[a] = float32(rot*world.Scale) + world.Translation[a]
			}
			mapped := [3]float32{pt[0], pt[2], -pt[1]}
			if space.kind == currentDrawMap {

				mapped = [3]float32{float32(space.extent.X)*.5 + pt[0]/space.plot, pt[2] / space.plot, float32(space.extent.Y)*.5 - pt[1]/space.plot}
				for axis, offset := range [3]float32{space.shift.X, space.shift.Y, space.shift.Z} {
					if offset != 0 {
						mapped[axis] += offset
					}
				}
			}
			for _, coord := range mapped {
				if math.Float32bits(coord)&0x7f800000 == 0x7f800000 {
					return errors.New("nonfinite transformed particle coordinate")
				}
			}
			p.points[k], p.colors[k] = mapped, color
			if space.kind == currentDrawMap {
				units := c.legacyMap.units
				units.maxY = max(units.maxY, mapped[1])
				units.minY = min(units.minY, mapped[1])
			}
		}
	}
	return nil
}

func (l *Land) particleMaterial(view *presentation.CityParticleView, lights presentation.ParticleLighting) (string, string, error) {
	if lights.Issue != "" {
		return "", "", errors.New(lights.Issue)
	}
	t := view.Template
	sh := view.Surface()
	if sh.Texturing == nil || len(sh.Texturing.Textures) == 0 || !sh.Texturing.Textures[0].Enabled {
		return "", "", errors.New("particle BASE absent")
	}
	for i, stage := range sh.Texturing.Textures {
		if i > 0 && i != 4 && stage.Enabled {
			return "", "", fmt.Errorf("particle layer %d requires current stage binding", i)
		}
	}
	tex := sh.Texturing.Textures[0]
	if tex.UVSet != 0 {
		return "", "", errors.New("unbound particle BASE mapping")
	}

	sh.Data.UVSets = [][]nap.NIFVec2{nil}
	code, slot, err := citySurfaceShader(&sh, t.Raster, nil, &lights)
	if err != nil {
		return "", "", err
	}
	return emitMapSpatialAt(code, l.units.fogWidth, l.units.fogHeight, false, true, !hasSpatialGlow(&sh), "", "", false, "VERTEX"), sh.TextureFiles[slot], nil
}
func (l *Land) growParticleMesh(m *particleMesh, view *presentation.CityParticleView, world lsystem.DefinitionTransform, plotSize float32, capacity int) error {
	sh := view.Surface()
	uv, indices := particleTopology(capacity, true)
	sh.Data.UVSets = [][]nap.NIFVec2{uv}
	next := spatialFigure{parts: make([]spatialPart, 1)}
	part := &next.parts[0]
	part.indices, part.points, part.colors = indices, make([][3]float32, capacity*4), make([][4]byte, capacity*4)
	if err := l.fillParticleVertices(view, world, plotSize, part); err != nil {
		return err
	}

	for i := int(view.Current.Active) * 4; i < len(part.points); i++ {
		part.points[i] = part.points[0]
	}
	if err := l.createSpatialPart(&sh, part, m.texture, m.code, 0); err != nil {
		next.release(l.window, true)
		return err
	}
	if m.glow.ref != nil {
		if err := bindSpatialTexture(part, "glow_tex", m.glow); err != nil {
			next.release(l.window, true)
			return err
		}
	}
	part.indices = nil
	m.figure.release(l.window, true)
	m.figure, m.uv, m.fog, m.fogState = next, uv, nil, nil
	m.report.Builds++
	m.report.Capacity = capacity
	m.litCurrent = false
	m.rebuild = false
	return nil
}

func (l *Land) advanceParticleMeshes(a *cityFXActor, drawable bool, at float32) error {
	if a.clouds == nil {
		a.clouds = make(map[*presentation.CityParticleView]*particleMesh)
	}
	views, clouds, report, plotSize := a.effects.Particles(), a.clouds, &a.particleReport, a.source.PlotSize
	right, up := l.unitCameraAxes()
	axes := [2][3]float32{right, up}
	*report = (*report)[:0]
	var history presentation.ParticleMaterialHistory
	for _, v := range views {
		lighting := history.Reach(v)
		m := clouds[v]
		if m == nil {
			m = &particleMesh{report: ParticleDrawReport{Effect: v.Model().Type, System: v.Template.System, Issue: v.Template.DrawIssue}}
			clouds[v] = m
		}
		n := int(v.Current.Active)
		m.report.Active = n
		if err := v.MaterialIssue(); err != nil && m.report.Issue == "" {
			m.report.Issue = err.Error()
		}
		m.report.WaitingForMaterialSource = drawable && n > 0 && lighting.NeedsPrior
		wanted := lighting.Issue == "" && !m.report.WaitingForMaterialSource && drawable && n > 0 && l.units.fogState != nil && v.Visible() && m.report.Issue == ""
		variant := [2]bool{lighting.CurrentMaterial, lighting.Sun}
		if wanted && (m.code == "" || m.materialVariant != variant) {
			code, texture, err := l.particleMaterial(v, lighting)
			if err != nil {
				m.report.Issue = err.Error()
				wanted = false
			} else {
				source, err := l.window.loadModelTexture(v.Model().Path, texture)
				if err != nil {
					return fmt.Errorf("particle system %d texture %q: %w", v.Template.System, texture, err)
				}
				if hasSpatialGlow(&v.Template.Surface) {
					t := v.Template.Surface.Texturing.Textures[4]
					glowPath := v.Template.Surface.TextureFiles[4]
					glow, err := l.window.loadModelTexture(v.Model().Path, glowPath)
					if err != nil {
						return fmt.Errorf("particle system %d GLOW texture %q: %w", v.Template.System, glowPath, err)
					}
					code = spatialMips(code, glow, int(t.Filter), "glow_tex", "glow_tex", spatialSamplerWrap(t.Clamp))
					m.glow = glow
				}
				m.texture, m.code = source, code
				m.materialVariant, m.rebuild = variant, true
			}
		}
		if wanted {
			world, err := v.World()
			if err != nil {
				return err
			}
			if n > m.report.Capacity || m.rebuild {
				capacity := min(max(n, 2*m.report.Capacity), int(v.Current.Source.Geometry.VertexCount))
				if err = l.growParticleMesh(m, v, world, plotSize, capacity); err != nil {
					return err
				}
			} else if !m.sampled || at != m.pose || world != m.world || n != m.used || axes != m.cameraAxes {
				p := &m.figure.parts[0]
				if err = l.fillParticleVertices(v, world, plotSize, p); err != nil {
					return err
				}
				for i := 4 * n; i < 4*m.used; i++ {
					p.points[i] = p.points[0]
				}
				var fail C.x5_win_error
				vertices := 4 * max(n, m.used)
				if C.x5_particle_mesh_update(p.mesh, (*C.float)(unsafe.Pointer(unsafe.SliceData(p.points))), (*C.float)(unsafe.Pointer(unsafe.SliceData(m.uv))), (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(p.colors))), C.size_t(vertices), &fail) == 0 {
					return errors.New(C.GoString(&fail.text[0]))
				}
				m.report.Uploads++
			}
			if err := l.orderCityFX(a, m.report.Effect, &m.figure.parts[0]); err != nil {
				return err
			}

			part := &m.figure.parts[0]
			if part.mapping != nil {
				current := v.Surface()
				s := scene{w: l.window}
				if err := updateSpatialUV(&s, part, &current, part.mapping.slot); err != nil {
					return err
				}
			}
			if lighting.CurrentMaterial {
				current := v.Surface().Material
				part := &m.figure.parts[0]
				s := scene{w: l.window}
				if !m.litCurrent || current.Emissive != m.emissive {
					s.set(part.material, "set_shader_parameter", "current_emissive", vec3{current.Emissive.X, current.Emissive.Y, current.Emissive.Z})
				}
				if !m.litCurrent || current.Alpha != part.alpha {
					s.set(part.material, "set_shader_parameter", "opacity", float64(current.Alpha))
				}
				if lighting.Sun {
					if l.window.textures.light == nil {
						return errors.New("particle CURRENT Sun has no active scene light source")
					}
					light, err := l.window.textures.light.sun.FixedFunctionSun()
					if err != nil {
						return err
					}
					normal, err := presentation.ParticleQuadNormal(world, right, up)
					if err != nil {
						return err
					}
					value, err := light.DiffuseAmbient(normal)
					if err != nil {
						return err
					}
					if !m.litCurrent || m.sun != value {
						s.set(part.material, "set_shader_parameter", "current_sun", vec3{value[0], value[1], value[2]})
					}
					m.sun = value
				}
				if !lighting.Sun && (!m.litCurrent || lighting.VertexDiffuse != m.lighting.VertexDiffuse) {
					s.set(part.material, "set_shader_parameter", "vertex_diffuse", lighting.VertexDiffuse)
				}
				if !lighting.Sun && (!m.litCurrent || lighting.VertexEmissive != m.lighting.VertexEmissive) {
					s.set(part.material, "set_shader_parameter", "vertex_emissive", lighting.VertexEmissive)
				}
				if s.err != nil {
					return s.err
				}
				m.emissive, part.alpha, m.lighting, m.litCurrent = current.Emissive, current.Alpha, lighting, true
			}
			m.used, m.sampled, m.pose, m.world, m.cameraAxes = n, true, at, world, axes
			if m.fogState != l.units.fogState {
				if err := l.bindUnitMapFog(&m.figure.parts[0], [3]float32{}); err != nil {
					return err
				}
				m.fog, m.fogState = l.units.fog, l.units.fogState
			}
		}
		if len(m.figure.parts) > 0 && m.figure.parts[0].visible != wanted {
			p := &m.figure.parts[0]
			s := scene{w: l.window}
			s.set(p.node, "set_visible", wanted)
			if s.err != nil {
				return s.err
			}
			p.visible = wanted
		}
		if err := l.projectFigureImages(&m.figure, a.source.X, a.source.Y); err != nil {
			return err
		}
		m.report.Drawn = wanted
		m.report.Vertices = 0
		if wanted {
			m.report.Vertices = n * 4
		}
		row := m.report
		if lighting.Issue != "" {
			row.Issue = lighting.Issue
		}
		*report = append(*report, row)
	}
	return nil
}
