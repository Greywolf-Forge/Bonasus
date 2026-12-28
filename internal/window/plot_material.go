//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (m *plotModelFigure) material(sh *nap.RestShape, staticLight bool) (string, int, error) {

	v := *sh
	named := v.Shader == "TCiv4SkinningNoTColorFOW"
	if named {
		if !m.light.Enabled || len(sh.Normals) != len(sh.Positions) || v.Material == nil {
			return "", 0, errors.New("source lighting or indexed normals unavailable")
		}
		v.Shader = ""
		material := *v.Material
		material.Diffuse = nap.NIFVec3{X: 1, Y: 1, Z: 1}
		v.Material = &material
	}
	if v.Texturing == nil || len(v.Texturing.Textures) == 0 {
		return "", 0, missingMaterialBase("no base texture")
	}
	desc := v.Texturing.Textures[0]
	if desc.HasTransform {
		p := *v.Texturing
		p.Textures = slices.Clone(p.Textures)
		p.Textures[0].HasTransform = false
		v.Texturing = &p
	}

	raster, e := spatialBodyRaster(&v, false)
	if e != nil {
		return "", 0, e
	}
	color := spatialMaterial
	if staticLight {
		color = spatialVertex
		if v.Material != nil {
			mat := *v.Material
			mat.Diffuse = nap.NIFVec3{X: 1, Y: 1, Z: 1}
			v.Material = &mat
		}
	}
	shader, slot, e := spatialShader(&v, [3]float32{}, raster, color)
	if e != nil {
		return "", 0, e
	}
	if len(sh.TextureFiles) > 3 && sh.TextureFiles[3] != "" {
		m.details.Partial = append(m.details.Partial, sh.Name+": retained gloss stage requires the environment pass")
	}
	if desc.HasTransform {
		if desc.Filter != 2 || desc.UVSet != 0 || desc.Clamp != 3 || desc.Transform.Method != 1 {
			return "", 0, errors.New("unbound animated UV sampler")
		}
		shader = strings.Replace(shader, "void fragment()", "uniform vec2 tex_offset;uniform vec2 tex_scale;uniform vec2 tex_origin;uniform float tex_angle;vec2 plot_uv(vec2 q){vec2 d=q-tex_origin+vec2(-tex_offset.x,tex_offset.y);float s=sin(tex_angle),c=cos(tex_angle);return tex_origin+tex_scale*vec2(dot(vec2(c,s),d),dot(vec2(-s,c),d));} void fragment()", 1)
		shader = strings.Replace(shader, "texture(albedo_tex,UV)", "texture(albedo_tex,plot_uv(UV))", 1)
	}
	if named {
		format := func(c [3]float32) string {
			return fmt.Sprintf("vec3(%s,%s,%s)", shaderFloat(c[0]*m.light.Dimmer), shaderFloat(c[1]*m.light.Dimmer), shaderFloat(c[2]*m.light.Dimmer))
		}
		shader = strings.Replace(shader, "ALBEDO=", fmt.Sprintf("ALBEDO=(UV2.x*%s+%s)*", format(m.light.Diffuse), format(m.light.Ambient)), 1)
	}
	if len(sh.TextureFiles) > 3 && sh.TextureFiles[3] != "" {
		m.observeMaterialBase(sh)
	}
	return shader, slot, nil
}
func (m *plotModelFigure) setMapping(s *scene, sh *nap.RestShape, p *spatialPart) error {
	if sh.Texturing == nil || len(sh.Texturing.Textures) == 0 {
		return nil
	}
	if p.mapping != nil {
		return updateSpatialUV(s, p, sh, p.mapping.slot)
	}
	d := sh.Texturing.Textures[0]
	if !d.HasTransform {
		return nil
	}
	t := d.Transform
	s.set(p.material, "set_shader_parameter", "tex_offset", vec2{t.Offset.X, t.Offset.Y})
	s.set(p.material, "set_shader_parameter", "tex_scale", vec2{t.Scale.X, t.Scale.Y})
	s.set(p.material, "set_shader_parameter", "tex_origin", vec2{t.Origin.X, t.Origin.Y})
	s.set(p.material, "set_shader_parameter", "tex_angle", float64(t.Rotation))
	return s.err
}
