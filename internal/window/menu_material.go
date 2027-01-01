//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type menuLayer struct {
	slot            int
	reader, sampler string
	mapping         spatialUV
}

type menuPass struct {
	base               int
	layers             []menuLayer
	reflection         *nap.PlainReflection
	second             *uint32
	colors             [4]nap.NIFVec3
	initialized        bool
	lit, vertexDiffuse bool
	highlight          bool
}

func (pass *menuPass) program(sh *nap.RestShape, lights []nap.StaticLightRig, reflection *nap.PlainReflection) (string, error) {
	source := sceneSunView(sh).Raster.Vertex
	if sh.Material == nil || sh.Shader != "" || source.Light > 1 || (source.Vertex != 0 && (source.Vertex != 2 || source.Light != 1)) {
		return "", fmt.Errorf("unbound fixed-function menu material on %s", sh.Name)
	}
	pass.vertexDiffuse = source.Vertex == 2
	if pass.vertexDiffuse && (!sh.Data.HasVertexColors || len(sh.Data.VertexColors) != len(sh.Positions)) {
		return "", fmt.Errorf("incomplete menu COLOR0 stream on %s", sh.Name)
	}
	pass.lit = source.Light == 1 && len(lights) > 0
	if len(sh.Normals) != 0 && len(sh.Normals) != len(sh.Positions) {
		return "", fmt.Errorf("incomplete menu normal stream on %s", sh.Name)
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", err
	}
	mode, alpha, cut := "blend_mix", "1.0", ""
	if a := sh.Alpha; a != nil {
		cut = spatialAlphaCut(a)
		if a.Flags&1 != 0 {
			switch {
			case a.Flags>>1&15 == 6 && a.Flags>>5&15 == 7:
				alpha = "alpha"
			case a.Flags>>1&15 == 0 && a.Flags>>5&15 == 0:
				mode = "blend_add"
			case a.Flags>>1&15 == 6 && a.Flags>>5&15 == 0:
				mode, alpha = "blend_add", "alpha"
			default:
				return "", fmt.Errorf("unbound opaque-target menu blend %04x", a.Flags)
			}
		}
	}
	pass.base = -1
	setup, primary := "uniform vec3 emissive;", "clamp(emissive,vec3(0.),vec3(1.))"
	vertex, gloss := "", ""
	ambient, diffuse, opacity := privateMaterialSources(pass.vertexDiffuse, "scene_ambient", "scene_diffuse")
	if pass.vertexDiffuse {
		setup += "varying float scene_opacity;"
		vertex = "scene_opacity=" + opacity + ";"
		opacity = "scene_opacity"
	}
	if pass.lit {
		if len(sh.Normals) != len(sh.Positions) {
			return "", fmt.Errorf("unbound directional menu inputs on %s", sh.Name)
		}

		setup += "uniform vec3 scene_ambient;uniform vec3 scene_diffuse;varying vec3 scene_light;"
		terms, err := privateLightTerms(lights, ambient, diffuse)
		if err != nil {
			return "", err
		}

		pass.highlight = sh.Specular != nil && sh.Specular.Flags&1 != 0 && sh.Material.Specular != (nap.NIFVec3{})
		shine := ""
		if pass.highlight {
			if sh.Material.Glossiness <= 0 {
				return "", fmt.Errorf("menu highlight without a power on %s", sh.Name)
			}
			shine, err = privateHighlightTerms(lights, shaderFloat(sh.Material.Glossiness))
			if err != nil {
				return "", err
			}
			setup += "uniform vec3 scene_specular;varying vec3 scene_shine;"
			shine = "vec3 view=normalize(INV_VIEW_MATRIX[3].xyz-pos);vec3 spec=vec3(0.);" + shine +
				"scene_shine=clamp(spec*scene_specular,vec3(0.),vec3(1.));"
		}
		vertex += "{vec3 pos=VERTEX;vec3 n=vec3(CUSTOM0.x,CUSTOM0.z,-CUSTOM0.y);vec3 lit=emissive;" +
			terms + "scene_light=clamp(lit,vec3(0.),vec3(1.));" + shine + "}"
		primary = "scene_light"
	}
	if reflection != nil {
		if len(sh.Normals) != len(sh.Positions) {
			return "", fmt.Errorf("menu reflection without normals on %s", sh.Name)
		}
		filter, e := spatialFilter(reflection.Filter)
		if e != nil {
			return "", e
		}

		setup += "uniform sampler2D reflection_tex:" + filter + "," + spatialSamplerWrap(reflection.Clamp) +
			";uniform vec3 reflection_u;uniform vec3 reflection_v;varying vec2 reflection_uv;"
		vertex += "{vec3 pos=vec3(VERTEX.x,-VERTEX.z,VERTEX.y);vec3 n=normalize(CUSTOM0.xyz);vec3 cam=INV_VIEW_MATRIX[3].xyz;" +
			"vec3 view=normalize(vec3(cam.x,-cam.z,cam.y)-pos);vec3 mirrored=2.*dot(view,n)*n-view;" +
			"reflection_uv=.5*vec2(dot(mirrored,reflection_u),dot(mirrored,reflection_v))+vec2(.5);}"
		gloss = "rgb=clamp(rgb,vec3(0.),vec3(1.))+texture(reflection_tex,reflection_uv).rgb"
	}
	if vertex != "" {
		vertex = "void vertex(){" + vertex + "}"
	}
	base, decal := "vec4(1.)", ""
	if sh.Texturing != nil {
		if sh.Texturing.ApplyMode != 2 || len(sh.TextureFiles) == 0 || sh.TextureFiles[0] == "" || len(sh.Texturing.Textures) == 0 {
			return "", errors.New("menu texture requires authored BASE modulation")
		}
		pass.base = 0
		for i, path := range sh.TextureFiles {
			if path == "" {
				continue
			}
			if i >= len(sh.Texturing.Textures) {
				return "", errors.New("missing menu texture descriptor")
			}
			d := sh.Texturing.Textures[i]
			if i == 3 && pass.highlight {
				return "", fmt.Errorf("unbound menu gloss map over a highlight on %s", sh.Name)
			}
			if i == 3 && reflection == nil {
				continue
			}
			coordinate := "UV"
			if d.UVSet != sh.Texturing.Textures[0].UVSet {
				if pass.second != nil && *pass.second != d.UVSet {
					return "", fmt.Errorf("menu layer %d requires a third UV set %d", i, d.UVSet)
				}
				set := d.UVSet
				pass.second, coordinate = &set, "UV2"
			}
			reader, sampler := "source", "albedo_tex"
			if i != 0 {
				if i != 1 && i != 3 && i < 6 {
					return "", fmt.Errorf("unbound menu texture slot %d", i)
				}
				reader = fmt.Sprintf("layer%d", i)
				sampler = reader + "_tex"
				pass.layers = append(pass.layers, menuLayer{slot: i, reader: reader, sampler: sampler})
			}
			filter, e := spatialFilter(d.Filter)
			if e != nil {
				return "", e
			}
			uv, transform, e := spatialReaderUV(d, sampler, reader, coordinate)
			if e != nil {
				return "", e
			}
			setup += "uniform sampler2D " + sampler + ":" + filter + "," + spatialSamplerWrap(d.Clamp) + ";" + transform
			sample := "texture(" + sampler + "," + uv + ")"
			switch i {
			case 0:
				base = sample
			case 1:
				primary += "*" + sample + ".rgb"
			case 3:
				gloss += "*" + sample + ".rgb"
			default:
				layer, err := composeSceneDecal(sh.Alpha, sample, opacity)
				if err != nil {
					return "", err
				}
				decal += layer
			}
		}
	}
	if gloss != "" {
		gloss += ";"
	}
	if pass.highlight {
		gloss += "rgb=clamp(rgb,vec3(0.),vec3(1.))+scene_shine;"
	}
	return fmt.Sprintf("shader_type spatial;render_mode unshaded,%s,%s;%s%s uniform float opacity=1.0;void fragment(){vec4 v=%s;float alpha=v.a*%s;%s%s vec3 rgb=v.rgb*%s;%s ALBEDO=display_rgb(rgb);ALPHA=%s;}", raster, mode, spatialDisplayRGB, setup+vertex, base, opacity, decal, cut, primary, gloss, alpha), nil
}

func (pass *menuPass) apply(s *scene, part *spatialPart, sh *nap.RestShape, reflection *nap.PlainReflection) error {
	if r := reflection; r != nil && (pass.reflection == nil || *r != *pass.reflection) {
		s.set(part.material, "set_shader_parameter", "reflection_u", vec3{r.U.X, r.U.Y, r.U.Z})
		s.set(part.material, "set_shader_parameter", "reflection_v", vec3{r.V.X, r.V.Y, r.V.Z})
		pass.reflection = r
	}
	if part.mapping != nil {
		if err := updateSpatialUV(s, part, sh, part.mapping.slot); err != nil {
			return err
		}
	}
	for i := range pass.layers {
		l := &pass.layers[i]
		d := sh.Texturing.Textures[l.slot]
		if d.HasTransform {
			if err := updateSpatialReaderUV(s, part.material, &l.mapping, d, l.reader); err != nil {
				return err
			}
		}
	}
	for i, v := range [4]nap.NIFVec3{sh.Material.Emissive, sh.Material.Ambient, sh.Material.Diffuse, sh.Material.Specular} {
		if i > 0 && i < 3 && (!pass.lit || pass.vertexDiffuse) || i == 3 && !pass.highlight {
			continue
		}
		if !pass.initialized || pass.colors[i] != v {
			s.set(part.material, "set_shader_parameter", [...]string{"emissive", "scene_ambient", "scene_diffuse", "scene_specular"}[i], vec3{v.X, v.Y, v.Z})
			pass.colors[i] = v
		}
	}
	pass.initialized = true
	return s.err
}
