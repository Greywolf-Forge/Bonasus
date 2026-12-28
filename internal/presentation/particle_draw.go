// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
	"errors"
	"fmt"
	"strings"
)

type CityParticleView struct {
	Current  *ParticleData
	Template *ParticleTemplate
	parent   *ParticleInstance
}

func (g *CityParticleGroup) Particles() []*CityParticleView { return g.particles }
func (v *CityParticleView) Model() EffectModel              { return v.parent.model }
func (v *CityParticleView) Visible() bool {
	if v.parent.visible != nil {
		return v.parent.visible(v.Template.Occurrence)
	}
	return !v.Template.Surface.Hidden
}
func (v *CityParticleView) LightScope() nap.CurrentLightScope {
	if v.parent.lightScopes != nil {
		return v.parent.lightScopes[v.parent.byOccurrence[v.Template.Occurrence]]
	}

	if v.Template.scopedEffect {
		return nap.CurrentLightsUnknown
	}
	return nap.CurrentLightsEmpty
}
func (v *CityParticleView) Surface() nap.RestShape {
	s := v.Template.Surface
	s.Hidden = !v.Visible()
	if m := v.Template.material; m != nil {
		s.Material = m.Current(v.parent.controls)
	}
	if tex := v.Template.texture; tex != nil {
		s.Texturing = tex.Current(v.parent.controls)
	}
	return s
}
func (v *CityParticleView) MaterialIssue() error {
	var material, texture error
	if m := v.Template.material; m != nil {
		material = m.Issue(v.parent.controls)
	}
	if tex := v.Template.texture; tex != nil {
		texture = tex.Issue(v.parent.controls)
	}
	return errors.Join(material, texture)
}
func (v *CityParticleView) World() (lsystem.DefinitionTransform, error) {
	return v.parent.World(v.Template.Occurrence)
}

func (s *ParticleTemplate) bindDraw(data []byte, h nap.NIFContainerHeader, w *nap.NIFRecordWalk, materials map[int32]*nap.InlineMaterial, textures map[int32]*nap.InlineTexture) error {
	if len(s.worldPath) == 0 {
		return errors.New("particle draw has no current system path")
	}
	props := map[string]int32{}
	s.simplePath = true
	for _, node := range s.worldPath {
		r := node.record
		if (r.Type != "NiNode" && r.Type != "NiParticleSystem") || r.Local == nil || r.Local.Scale == 0 {
			s.simplePath = false
		}
		s.Surface.Hidden = s.Surface.Hidden || r.Flags&1 != 0
		if err := r.ApplyLocalProperties(w.Records, props); err != nil {
			return err
		}
		for _, link := range r.References {
			if link.Value < 0 {
				continue
			}
			if strings.HasPrefix(link.Role, "effect[") {
				s.scopedEffect = true
			}
			if link.Role == "controller" {
				for c := link.Value; c >= 0; {
					rec := &w.Records[c]
					if rec.Type == "NiVisController" {
						return fmt.Errorf("particle draw needs current visibility from %d", c)
					}
					c = rec.Clock.Next
				}
			}
		}
	}
	for kind, id := range props {
		switch kind {
		case "NiTexturingProperty", "NiMaterialProperty", "NiAlphaProperty", "NiZBufferProperty", "NiVertexColorProperty", "NiStencilProperty":
		default:
			return fmt.Errorf("unbound particle surface property %s %d", kind, id)
		}
		for _, ref := range w.Records[id].References {
			if kind != "NiMaterialProperty" && kind != "NiTexturingProperty" && ref.Role == "controller" && ref.Value >= 0 {
				return fmt.Errorf("particle surface needs current %s %d", kind, id)
			}
		}
	}
	record := s.worldPath[len(s.worldPath)-1].record
	s.Surface.Object, s.Surface.Name, s.Surface.Shader = record.Index, record.Name, record.Shader
	if e := s.Surface.BindSurface(data, h, w.Records, props); e != nil {
		return e
	}
	var e error
	s.material, e = s.Surface.PrepareInlineMaterial(w.Records, materials)
	if e != nil {
		return e
	}
	s.texture, e = s.Surface.PrepareInlineTexture(w.Records, textures)
	if e != nil {
		return e
	}
	s.Raster, e = nap.EffectiveRaster(data, h, w.Records, props)
	return e
}

func (p *ParticleData) QuadCorners(world lsystem.DefinitionTransform, right, up [3]float32, out [][3]float32) error {
	if p.Active != 0 && p.mesh != nil {
		return errors.New("MeshPSysData requires its actual owned Node geometry receiver")
	}
	return ParticleQuadCorners(p.Active, p.Positions, p.Radii, p.Sizes, p.Angles, world, right, up, out)
}

func ParticleQuadCorners(active uint16, positions []nap.NIFVec3, radii, sizes, angles []float32, world lsystem.DefinitionTransform, right, up [3]float32, out [][3]float32) error {
	n := int(active)
	if n == 0 {
		return nil
	}
	if len(out) < 4*n || len(radii) < n || len(sizes) < n || len(positions) < n || angles != nil && len(angles) < n {
		return errors.New("particle quad requires current position, radius, size and camera")
	}
	var r, u, sum, diff [3]float32
	dot := func(a, b, c, x, y, z float32) float32 {
		return float32(float32(float32(c*z)+float32(b*y)) + float32(a*x))
	}
	for i := range 3 {
		r[i] = dot(world.Rotation[i], world.Rotation[3+i], world.Rotation[6+i], right[0], right[1], right[2])
		u[i] = dot(world.Rotation[i], world.Rotation[3+i], world.Rotation[6+i], up[0], up[1], up[2])
		sum[i], diff[i] = r[i]+u[i], u[i]-r[i]
	}
	for i := range n {
		v := positions[i]
		center := [3]float32{v.X, v.Y, v.Z}
		extent := float32(radii[i] * sizes[i])
		var a, b [3]float32
		if angles == nil {
			for j := range 3 {
				a[j], b[j] = sum[j]*extent, diff[j]*extent
			}
		} else {
			sn, cs := particlemath.SinCos(angles[i])
			plus, minus := float32(sn+cs)*extent, float32(cs-sn)*extent
			for j := range 3 {
				a[j] = float32(plus*r[j]) + float32(minus*u[j])
				b[j] = float32(plus*u[j]) + float32(-minus*r[j])
			}
		}
		q := out[4*i : 4*i+4]
		for j := range 3 {
			q[0][j], q[1][j], q[2][j], q[3][j] = center[j]-a[j], center[j]-b[j], a[j]+center[j], b[j]+center[j]
		}
	}
	return nil
}

func ParticleQuadNormal(world lsystem.DefinitionTransform, right, up [3]float32) ([3]float32, error) {
	var a, b [3]float32
	for i := range 3 {
		a[i] = float32(float32(world.Rotation[6+i]*right[2])+float32(world.Rotation[3+i]*right[1])) + float32(world.Rotation[i]*right[0])
		b[i] = float32(float32(world.Rotation[6+i]*up[2])+float32(world.Rotation[3+i]*up[1])) + float32(world.Rotation[i]*up[0])
	}
	normal := [3]float32{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	return nap.FixedFunctionNormal(world, normal)
}
