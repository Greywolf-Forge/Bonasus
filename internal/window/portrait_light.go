//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

func plainPass(sh *nap.RestShape, light nap.PlainLighting, reflection cachedTexture) (string, error) {
	mat := sh.Material
	source := sh.Raster.Vertex
	if mat == nil || source == nil || source.Light != 1 || source.Vertex > 2 ||
		source.Vertex != 0 && (len(sh.Data.VertexColors) == 0 || len(sh.Data.VertexColors) != len(sh.Positions)) {
		return "", errors.New("shape lacks a lit source material")
	}

	emissive, matAmbient, matDiffuse, opacity := lightRGB(mat.Emissive), lightRGB(mat.Ambient), lightRGB(mat.Diffuse), shaderFloat(mat.Alpha)
	switch source.Vertex {
	case 1:
		emissive = "COLOR.rgb"
	case 2:
		matAmbient, matDiffuse, opacity = "COLOR.rgb", "COLOR.rgb", "COLOR.a"
	}
	mode, cut, output, err := portraitRaster(sh)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "shader_type spatial;render_mode unshaded,%s;", mode)
	base := "vec4(1.)"
	if len(sh.TextureFiles) != 0 {
		decl, uv, err := portraitBase(sh)
		if err != nil {
			return "", err
		}
		b.WriteString(decl)
		base = "texture(albedo_tex," + uv + ")"
	}
	b.WriteString(spatialDisplayRGB)
	mirror, stage := "", ""
	if r := light.Reflection; r != nil {
		filter, err := spatialFilter(r.Filter)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "uniform sampler2D %s:%s,%s;varying vec2 env_uv;", rigidSamplers[0], filter, spatialSamplerWrap(r.Clamp))
		mirror = fmt.Sprintf("vec3 mirrored=2.*dot(view,n)*n-view;env_uv=.5*vec2(dot(mirrored,%s),dot(mirrored,%s))+vec2(.5);\n", lightRGB(r.U), lightRGB(r.V))
		stage = "+texture(" + rigidSamplers[0] + ",env_uv).rgb"
	}
	if len(light.Lights) == 0 && light.Reflection == nil {
		fmt.Fprintf(&b, "void fragment(){vec4 v=%s;float alpha=v.a*%s;%sALBEDO=display_rgb(v.rgb*clamp(%s+%s*%s,vec3(0.),vec3(1.)));%s}", base, opacity, cut, emissive, matAmbient, lightRGB(light.Ambient), output)
		return b.String(), nil
	}

	fmt.Fprintf(&b, "varying vec3 lit_color;varying vec3 shine;void vertex(){vec3 pos=vec3(VERTEX.x,-VERTEX.z,VERTEX.y);vec3 n=normalize(CUSTOM0.xyz);"+
		"vec3 cam=INV_VIEW_MATRIX[3].xyz;vec3 view=normalize(vec3(cam.x,-cam.z,cam.y)-pos);vec3 lit=%s+%s*%s;vec3 spec=vec3(0.);\n%s", emissive, matAmbient, lightRGB(light.Ambient), mirror)
	shiny := sh.Specular != nil && sh.Specular.Flags&1 != 0 && mat.Specular != (nap.NIFVec3{})
	if shiny && mat.Glossiness <= 0 {
		return "", errors.New("highlight without a power")
	}
	for _, l := range light.Lights {
		src, a := l.Source, l.Source.Attenuation
		ambient, diffuse := lightRGB(scaleRGB(src.Ambient, src.Dimmer)), lightRGB(scaleRGB(src.Diffuse, src.Dimmer))
		toward, fade := fmt.Sprintf("%s-pos", lightRGB(l.Position)), fmt.Sprintf("(%s+%s*d+%s*d*d)", shaderFloat(a[0]), shaderFloat(a[1]), shaderFloat(a[2]))
		if l.Direction == nil {
			b.WriteString(pointLightShaderTerms(l.Position, matAmbient, matDiffuse, ambient, diffuse, a))
		} else {
			toward, fade = "-"+lightRGB(*l.Direction), "1."
			fmt.Fprintf(&b, "lit+=%s*%s+%s*%s*max(dot(n,normalize(%s)),0.);\n", matAmbient, ambient, matDiffuse, diffuse, toward)
		}
		if shiny {
			fmt.Fprintf(&b, "{vec3 delta=%s;float d=length(delta);vec3 l=delta/max(d,1e-6);if(dot(n,l)>0.){spec+=%s*pow(max(dot(n,normalize(l+view)),0.),%s)/%s;}}\n",
				toward, lightRGB(scaleRGB(src.Specular, src.Dimmer)), shaderFloat(mat.Glossiness), fade)
		}
	}
	fmt.Fprintf(&b, "lit_color=clamp(lit,vec3(0.),vec3(1.));shine=clamp(spec*%s,vec3(0.),vec3(1.));}\n", lightRGB(mat.Specular))
	fmt.Fprintf(&b, "void fragment(){vec4 v=%s;float alpha=v.a*%s;%sALBEDO=display_rgb(clamp(v.rgb*lit_color%s,vec3(0.),vec3(1.))+shine);%s}", base, opacity, cut, stage, output)
	if r := light.Reflection; r != nil {
		return spatialMips(b.String(), reflection, int(r.Filter), rigidSamplers[0], rigidSamplers[0], spatialSamplerWrap(r.Clamp)), nil
	}
	return b.String(), nil
}

func portraitRaster(sh *nap.RestShape) (string, string, string, error) {
	mode, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", "", "", err
	}
	cut, output := "", ""
	if a := sh.Alpha; a != nil {
		cut = spatialAlphaCut(a)
		if a.Flags&1 != 0 {
			switch a.Flags >> 1 & 0xff {
			case 6 | 7<<4:
				mode, output = mode+",blend_mix", "ALPHA=alpha;"
			case 6:
				mode, output = mode+",blend_add", "ALPHA=alpha;"
			case 0:
				mode, output = mode+",blend_add", "ALPHA=1.;"
			default:
				return "", "", "", fmt.Errorf("blend %#x", a.Flags>>1&0xff)
			}
		}
	}
	return mode, cut, output, nil
}

func portraitBase(sh *nap.RestShape) (string, string, error) {
	if sh.Texturing == nil || len(sh.Texturing.Textures) == 0 {
		return "", "", errors.New("portrait lacks BASE descriptor")
	}
	desc := sh.Texturing.Textures[0]
	uv, rows, err := spatialTextureUV(desc)
	if err != nil {
		return "", "", err
	}
	filter, err := spatialFilter(desc.Filter)
	if err != nil {
		return "", "", err
	}
	return "uniform sampler2D albedo_tex:" + filter + "," + spatialSamplerWrap(desc.Clamp) + ";" + rows, uv, nil
}
