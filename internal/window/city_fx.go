//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"fmt"
	"math"
	"slices"
)

type CityFXReport struct {
	Effect                         string
	Shapes, Triangles, Controllers int
	Samples                        uint64
	PoseTime                       float32
	Drawn                          bool
	WaitingForFog                  bool   `json:",omitempty"`
	Issue                          string `json:",omitempty"`
}
type cityFXMesh struct {
	fogState        *currentMapFogState
	visibilityKnown bool
	figure          spatialFigure
	fog             *C.x5_texture
	report          CityFXReport
}
type cityFXActor struct {
	bodyClass      int
	fogState       *currentMapFogState
	revision       uint64
	fog            *C.x5_texture
	source         presentation.WorldCity
	effects        presentation.CityParticleGroup
	buffers        []presentation.ParticleBufferReport
	clouds         map[*presentation.CityParticleView]*particleMesh
	particleReport []ParticleDrawReport
	meshes         map[*presentation.CityRigid]*cityFXMesh
	report         []CityFXReport
}

func (a *cityFXActor) release(w *Window, detach bool) {
	for _, m := range a.meshes {
		m.figure.release(w, detach)
	}
	clear(a.meshes)
	for _, p := range a.clouds {
		p.figure.release(w, detach)
	}
	clear(a.clouds)
}

func packedCityColor(v nap.NIFVec4) [4]byte {
	word := func(f float32) uint32 {
		x := math.RoundToEven(float64(float32(f * 255)))
		if math.IsNaN(x) || x < math.MinInt32 || x > math.MaxInt32 {
			return 0x80000000
		}
		return uint32(int32(x))
	}
	bits := (((word(v.W)<<8|word(v.X))<<8 | word(v.Y)) << 8) | word(v.Z)
	return [4]byte{byte(bits >> 16), byte(bits >> 8), byte(bits), byte(bits >> 24)}
}

func cityEffectShader(sh *nap.RestShape, rs nap.InlineRaster, part *spatialPart) (string, int, error) {
	return citySurfaceShader(sh, rs, part, nil)
}

func citySurfaceShader(sh *nap.RestShape, rs nap.InlineRaster, part *spatialPart, lighting *presentation.ParticleLighting) (string, int, error) {
	particles := lighting != nil
	if rs.Vertex == nil || sh.Material == nil || rs.Depth == nil || rs.Depth.Flags&3 != 1 || rs.Depth.TestFunction != 3 {
		return "", 0, errors.New("unbound city effect depth or material state")
	}
	if sh.Texturing == nil || sh.Texturing.ApplyMode != 2 {
		return "", 0, errors.New("unbound city effect texture apply mode")
	}
	var cull string
	switch {
	case rs.Stencil == nil:
		cull = "cull_back"
	case rs.Stencil.Enabled:
		return "", 0, errors.New("unbound city effect stencil test")
	case rs.Stencil.DrawMode == 3:
		cull = "cull_disabled"
	case rs.Stencil.DrawMode == 2:
		cull = "cull_front"
	case rs.Stencil.DrawMode <= 1:
		cull = "cull_back"
	default:
		return "", 0, errors.New("unbound city effect cull")
	}
	v := *sh
	mat := *sh.Material
	colors := spatialMaterial
	switch {

	case rs.Vertex.Light == 0 && rs.Vertex.Vertex == 1:
		if !particles && len(sh.Data.VertexColors) == 0 {
			return "", 0, errors.New("rigid LIGHTING0 has no qualified COLOR0 declaration")
		}
		mat.Diffuse = nap.NIFVec3{X: 1, Y: 1, Z: 1}
		colors = spatialVertex
		if !particles {
			part.colors = make([][4]byte, len(sh.Data.VertexColors))
			for i, v := range sh.Data.VertexColors {
				part.colors[i] = packedCityColor(v)
			}
		}
	case particles && lighting.CurrentMaterial:
		colors = spatialCurrentLighting
		if lighting.Sun {
			if sh.Specular != nil && sh.Specular.Flags&1 != 0 {
				return "", 0, errors.New("particle Sun specular requires its current material branch")
			}
			colors = spatialCurrentSun
		}
	case !particles && rs.Vertex.Light == 1 && rs.Vertex.Vertex == 0 && len(sh.Data.VertexColors) == 0:
		mat.Diffuse = mat.Emissive
	default:
		return "", 0, errors.New("unbound city effect lighting/current-color mode")
	}
	v.Material = &mat
	return spatialSurfaceShader(&v, [3]float32{}, cull+",depth_draw_never", colors, particles && hasSpatialGlow(&v))
}

func (l *Land) createCityFX(a *cityFXActor, instance *presentation.CityRigid) (m *cityFXMesh, err error) {
	p := instance.Playback
	city := a.source
	src := UnitFigure{Serial: city.Serial, Point: city.Origin, PlotSize: city.PlotSize, Scale: instance.Model.Scale, NIF: instance.Model.Path}
	m = &cityFXMesh{figure: spatialFigure{mesh: p.Pose, src: src}, report: CityFXReport{Effect: instance.Model.Type, Controllers: p.ChannelCount()}}
	if e := l.bindFigureCamera(&m.figure); e != nil {
		return nil, e
	}
	if e := p.Apply(); e != nil {
		return nil, e
	}
	m.figure.parts = make([]spatialPart, len(p.Pose.Shapes))
	defer func() {
		if err != nil {
			m.figure.release(l.window, true)
		}
	}()
	for i := range p.Pose.Shapes {
		sh := &p.Pose.Shapes[i]
		part := &m.figure.parts[i]
		if len(sh.Positions) == 0 || len(sh.Data.TriangleIndices) == 0 {
			continue
		}
		code, slot, e := cityEffectShader(sh, p.Raster(i), part)
		if e != nil {
			return m, fmt.Errorf("%s: %w", sh.Name, e)
		}
		tex, e := l.window.loadModelTexture(src.NIF, sh.TextureFiles[slot])
		if e != nil {
			return m, e
		}
		part.points = make([][3]float32, len(sh.Positions))
		convertPositions(src, sh, part.points, l)

		code = emitMapSpatialAt(code, l.units.fogWidth, l.units.fogHeight, false, part.colors != nil, true,
			"uniform vec3 city_origin;\n", "", false, "mat3(MODEL_MATRIX)*VERTEX+city_origin")
		if e = l.createSpatialPart(sh, part, tex, code, slot); e != nil {
			return m, e
		}
		s := scene{w: l.window}
		s.set(part.material, "set_shader_parameter", "city_origin", l.figureOrigin(src))
		if s.err != nil {
			return m, s.err
		}
		m.report.Shapes++
		m.report.Triangles += len(sh.Data.TriangleIndices) / 3
	}
	if e := l.placeFigure(&m.figure); e != nil {
		return m, e
	}
	return m, nil
}

func cityEffectPriority(class int) int { return immediateWorldPriority(class) + 1 }

func (l *Land) orderCityFX(a *cityFXActor, name string, p *spatialPart) error {
	if p.node == nil || p.bodyClass == a.bodyClass {
		return nil
	}
	slot := a.effects.DrawSlot(name)
	if slot < 0 {
		return fmt.Errorf("city effect %q has no attached child", name)
	}
	s := scene{w: l.window}
	s.set(p.material, "set_render_priority", cityEffectPriority(a.bodyClass))
	s.orderWorldPass(p.node, slot)
	if s.err != nil {
		return s.err
	}
	p.bodyClass = a.bodyClass
	return nil
}

func (l *Land) syncCityFX(a *cityFXActor, c presentation.CityClockObservation, class int) error {
	u := l.units
	a.buffers = a.effects.Sync(a.source.Effects, c.Time, &u.inlineTime)
	sources := a.effects.Rigids()

	if (len(sources) > 0 || len(a.effects.Particles()) > 0) && l.source != nil && l.source.Fog() != nil && (u.fogState == nil || u.fogSource != l.source.Fog() || u.fogState.effect != l.source.FogEffect()) {
		if _, err := l.syncSpatialFog(l.source); err != nil {
			return err
		}
	}
	if a.bodyClass == class && a.revision == a.effects.GeometryRevision() && a.fogState == u.fogState {
		return nil
	}
	a.bodyClass = class
	for key, m := range a.clouds {
		if !slices.Contains(a.effects.Particles(), key) {
			m.figure.release(l.window, true)
			delete(a.clouds, key)
		}
	}
	for k, m := range a.meshes {
		live := false
		for _, v := range sources {
			if v == k {
				live = true
				break
			}
		}
		if !live {
			m.figure.release(l.window, true)
			delete(a.meshes, k)
		}
	}
	for _, v := range sources {
		if u.fogState == nil {
			continue
		}
		m := a.meshes[v]
		if m == nil {
			var e error
			m, e = l.createCityFX(a, v)
			if e != nil {
				m = &cityFXMesh{report: CityFXReport{Effect: v.Model.Type, Issue: e.Error()}}
			}
			if a.meshes == nil {
				a.meshes = make(map[*presentation.CityRigid]*cityFXMesh)
			}
			a.meshes[v] = m
		}
		if m.report.Issue != "" {
			continue
		}
		for i := range m.figure.parts {
			part := &m.figure.parts[i]
			if err := l.orderCityFX(a, v.Model.Type, part); err != nil {
				return err
			}
			if part.mesh != nil && u.fogState != m.fogState {
				if err := l.bindUnitMapFog(part, [3]float32{}); err != nil {
					return err
				}
			}
		}
		m.fog, m.fogState = u.fog, u.fogState
	}
	a.fog, a.fogState = u.fog, u.fogState
	a.revision = a.effects.GeometryRevision()
	return nil
}

func (l *Land) SetCityFX(cities []presentation.WorldCity, width, height int, mask presentation.RenderMask, clocks *presentation.CityEntityTimes, process *presentation.ParticleProcess) error {
	l.particleProcess, l.worldMask = process, mask
	if len(cities) > 0 {
		if e := l.unitViewport(width, height); e != nil {
			return e
		}
	}
	u := l.units
	if u == nil {
		return nil
	}
	u.cityField = presentation.CityAmbientField(u.cityField, cities)
	u.fxMask = mask
	u.fxOrder = u.fxOrder[:0]
	if u.fxCities == nil {
		u.fxCities = make(map[uint64]*cityFXActor)
	}
	var class int
	if len(cities) != 0 {
		var err error
		class, err = cityBodyClass(l.window.engine)
		if err != nil {
			return err
		}
	}
	live := make(map[uint64]bool, len(cities))
	for _, city := range cities {
		c, ok := clocks.Read(city.Serial)
		if !ok {
			return fmt.Errorf("city effect has no live entity %d", city.Serial)
		}
		a := u.fxCities[city.Serial]
		if a == nil {
			a = &cityFXActor{}
			u.fxCities[city.Serial] = a
		}
		a.source = city
		a.effects.BindParticleFrame(city.Origin, process)
		live[city.Serial] = true
		u.fxOrder = append(u.fxOrder, city.Serial)
		if e := l.syncCityFX(a, c, class); e != nil {
			return e
		}
	}
	for id, a := range u.fxCities {
		if !live[id] {
			a.release(l.window, true)
			delete(u.fxCities, id)
		}
	}
	return nil
}

func (l *Land) cityImageInFrustum(city presentation.WorldCity) (vec3, bool) {
	if l.worldSphereInFrustum(city.Origin, city.ProxyRadius, city.PlotSize) {
		return vec3{}, true
	}
	for shift := range l.mapped.extraImages(city.X, city.Y) {
		if l.worldSphereInFrustum(shiftedMapPoint(city.Origin, shift, city.PlotSize), city.ProxyRadius, city.PlotSize) {
			return shift, true
		}
	}
	return vec3{}, false
}
func (l *Land) worldSphereInFrustum(origin [3]float32, radius, plotSize float32) bool {
	if l.mapped != nil && l.mapped.frame != nil {
		o := origin
		return l.mapped.frame.IntersectsSphere([3]float64{float64(o[0]), float64(o[1]), float64(o[2])}, float64(radius))
	}

	u := l.units
	k := 1 / plotSize
	x := float32(l.report.Width)*.5 + origin[0]*k
	z := float32(l.report.Height)*.5 - origin[1]*k
	y := origin[2] * k
	r := radius * k
	eye := l.unitCameraEye()
	dx := float32(u.width) / l.scale * .5
	dz := float32(u.height) / l.scale * .5
	far := max(2, eye.Y-u.minY+1)
	if l.bearing != 0 {
		x, z = presentation.RotateMapPoint(x-eye.X, z-eye.Z, l.bearing)
		x, z = x+eye.X, z+eye.Z
	}
	return x+r >= eye.X-dx && x-r <= eye.X+dx && z+r >= eye.Z-dz && z-r <= eye.Z+dz && eye.Y-y+r >= .01 && eye.Y-y-r <= far
}
func (l *Land) AdvanceCityFX(times *presentation.CityEntityTimes) error {
	u := l.units
	if u == nil {
		return nil
	}
	for _, serial := range u.fxOrder {
		a := u.fxCities[serial]
		clock, ok := times.Read(serial)
		if !ok {
			return fmt.Errorf("city effect %d retired before pose", serial)
		}
		if e := l.syncCityFX(a, clock, a.bodyClass); e != nil {
			return e
		}
		displayed := cityBodyDisplayed(u.fxMask, clock.Displayed)
		if body := u.structures[serial]; body != nil {
			s := scene{w: l.window}
			body.setDisplayed(&s, displayed)
			if s.err != nil {
				return s.err
			}
			if err := l.projectFigureImages(&body.figure, a.source.X, a.source.Y); err != nil {
				return err
			}
		}
		var imageShift vec3
		drawable := displayed
		if displayed {
			imageShift, drawable = l.cityImageInFrustum(a.source)
		}
		var at float32
		if drawable {
			var e error
			at, e = times.AdvancePose(serial)
			if e != nil {
				return e
			}
			if body := u.structures[serial]; body != nil && len(body.motions) != 0 {
				if e = l.sampleCityStructure(body, at, imageShift); e != nil {
					return fmt.Errorf("city %d building pose: %w", serial, e)
				}
			}
			if e = a.effects.Sample(at, &u.inlineTime); e != nil {
				return e
			}
		}
		if err := l.advanceParticleMeshes(a, drawable, at); err != nil {
			return err
		}
		a.report = a.report[:0]
		for _, src := range a.effects.Rigids() {
			m := a.meshes[src]
			if m == nil {
				a.report = append(a.report, CityFXReport{Effect: src.Model.Type, WaitingForFog: true})
				continue
			}
			drawn := drawable && u.fogState != nil
			if m.report.Issue == "" {
				if drawn {
					if e := l.bindFigureCamera(&m.figure); e != nil {
						return e
					}
					if e := src.Playback.Apply(); e != nil {
						return e
					}
					if e := l.updateSpatialParts(&m.figure); e != nil {
						return e
					}
					m.report.Samples++
					m.report.PoseTime = at
				}
				if !m.visibilityKnown || m.report.Drawn != drawn {
					s := scene{w: l.window}
					for i := range m.figure.parts {
						part := &m.figure.parts[i]
						if part.node != nil {
							part.visible = drawn && !m.figure.mesh.Shapes[i].Hidden
							s.set(part.node, "set_visible", part.visible)
						}
					}
					if s.err != nil {
						return s.err
					}
				}
				m.visibilityKnown = true
				m.report.Drawn = drawn
				if err := l.projectFigureImages(&m.figure, a.source.X, a.source.Y); err != nil {
					return err
				}
			}
			a.report = append(a.report, m.report)
		}
	}
	return nil
}
