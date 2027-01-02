//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/nap"
	"fmt"
	"strings"
)

var rigidSamplers = [4]string{"environment_map", "normal_map", "specular_map", "environment_mask"}

func nifStream(v []nap.NIFVec3) [][3]float32 {
	out := make([][3]float32, len(v))
	for i, n := range v {
		out[i] = [3]float32{n.X, n.Y, n.Z}
	}
	return out
}
func rigidMatrix(v nap.NIFMatrix3Raw) string {
	row := func(i int) string { return lightRGB(nap.NIFVec3{X: v[i], Y: v[i+3], Z: v[i+6]}) }
	return "mat3(" + row(0) + "," + row(1) + "," + row(2) + ")"
}
func (w *Window) rigidMoviePass(path string, nif nap.AssetRef, sh *nap.RestShape, m *nap.MovieRigid, part *spatialPart, near, far float32) (string, []cachedTexture, error) {
	var b strings.Builder
	cull := "cull_front"
	if st := sh.Raster.Stencil; st != nil && st.DrawMode == 3 {
		cull = "cull_disabled"
	}
	fmt.Fprintf(&b, "shader_type spatial; render_mode unshaded,%s,depth_draw_always,blend_mix; uniform sampler2D albedo_tex:filter_linear_mipmap,repeat_enable;\n%s", cull, spatialDisplayRGB)
	var tex []cachedTexture
	for i, texture := range m.Maps {
		if texture.Source == nil {
			tex = append(tex, cachedTexture{})
			continue
		}
		var t cachedTexture
		var e error
		if i != 1 && texture.Source.External {
			t, e = w.loadModelTextureStorage(path, texture.Source.File, true)
		} else {
			t, e = w.loadModelMap(path, nif, texture)
		}
		if e != nil {
			return "", nil, e
		}
		tex = append(tex, t)
		filter, wrap := "filter_linear_mipmap", "repeat_disable"
		if i == 0 {
			wrap = "repeat_enable"
		}
		if i == 1 {
			filter = "filter_linear"
		}
		fmt.Fprintf(&b, "uniform sampler2D %s:%s,%s;\n", rigidSamplers[i], filter, wrap)
	}
	for i := range m.Position {
		fmt.Fprintf(&b, "varying vec3 light_%d;\n", i)
	}
	fmt.Fprintf(&b, "varying vec2 env_uv;void vertex(){vec3 n=CUSTOM0.xyz;vec3 world_n=%s*n;vec3 eye_n=mat3(VIEW_MATRIX)*vec3(world_n.x,world_n.z,-world_n.y);env_uv=vec2(eye_n.x*.5+.5,-eye_n.y*.5+.5); vec4 eye=MODELVIEW_MATRIX*vec4(VERTEX,1.0);vec3 clip=vec3(eye.x*PROJECTION_MATRIX[0][0],eye.y*PROJECTION_MATRIX[1][1],(-eye.z-%s)*%s); mat3 world_inverse=%s;\n", rigidMatrix(m.World), shaderFloat(near), shaderFloat(far/(far-near)), rigidMatrix(m.Inverse))

	for i, v := range m.Position {
		fmt.Fprintf(&b, "{vec3 d=normalize(world_inverse*(%s-clip));light_%d=vec3(dot(CUSTOM1.xyz,d),dot(CUSTOM2.xyz,d),dot(n,d))*.5+.5;}\n", lightRGB(v), i)
	}
	sample := func(i int, uv string) string {
		if m.Maps[i].Source == nil {
			return "vec3(0.)"
		}
		return "texture(" + rigidSamplers[i] + "," + uv + ").rgb"
	}
	fmt.Fprintf(&b, "}\nvoid fragment(){vec4 base=texture(albedo_tex,UV);vec3 raw_normal=%s;vec3 n=normalize((raw_normal-vec3(.5))*2.);vec3 mask=%s;vec3 env=%s;vec3 emit=%s;", sample(1, "UV"), sample(2, "UV"), sample(0, "env_uv"), sample(3, "UV"))
	b.WriteString("vec3 diff=vec3(0.),spec=vec3(0.);\n")
	for i := range m.Position {
		fmt.Fprintf(&b, "{float d=dot(n,(light_%d-vec3(.5))*2.);diff+=clamp(d*%s,vec3(0.),vec3(1.));spec+=clamp(pow(clamp(d,0.,1.),mask.r*90.)*%s,vec3(0.),vec3(1.));}\n", i, lightRGB(m.Diffuse[i]), lightRGB(m.Specular[i]))
	}
	fmt.Fprintf(&b, "vec3 lit=mask*clamp(spec,vec3(0.),vec3(1.))+env*emit+(clamp(diff,vec3(0.),vec3(1.))+%s)*base.rgb;ALBEDO=display_rgb(lit);ALPHA=base.a;}", lightRGB(m.Ambient))
	code := b.String()
	for i, t := range tex {
		if i == 1 || t.ref == nil {
			continue
		}
		wrap := "repeat_disable"
		if i == 0 {
			wrap = "repeat_enable"
		}
		var err error
		code, err = rigidMipProgram(code, t, rigidSamplers[i], wrap)
		if err != nil {
			return "", nil, err
		}
	}
	part.normalSource = nifStream(sh.Data.Normals)
	part.tangentSource = nifStream(sh.Data.Bitangents)
	part.binormalSource = nifStream(sh.Data.Tangents)
	return code, tex, nil
}

func rigidMipProgram(code string, tex cachedTexture, sampler, wrap string) (string, error) {
	if tex.boundedLevels == 0 {
		return spatialMips(code, tex, 2, sampler, sampler, wrap), nil
	}
	before, fragment, ok := strings.Cut(code, "void fragment()")
	call := "texture(" + sampler + ","
	if !ok || tex.boundedLevels < 2 || tex.boundedLevels != tex.mipCount || len(tex.levels) != 0 ||
		!strings.Contains(before, "uniform sampler2D "+sampler+":filter_linear_mipmap,"+wrap+";") ||
		strings.Count(code, sampler) != 2 || strings.Count(fragment, call) != 1 {
		return "", fmt.Errorf("unqualified bounded rigid texture %s", sampler)
	}
	words := currentOrdinaryFilterWords{min: 2, mag: 2, mip: 2}
	reader := authoredMipReader(0, tex.mipCount, words, sampler, sampler, wrap, "", "", false)
	return before + reader + "void fragment()" + strings.Replace(fragment, call, sampler+"_authored(", 1), nil
}
func (p *spatialPart) bindRigidMaps(tex []cachedTexture) error {
	for i, t := range tex {
		if t.ref == nil {
			continue
		}
		if i == 1 {
			t.levels = nil
		}
		if err := bindSpatialTexture(p, rigidSamplers[i], t); err != nil {
			return err
		}
	}
	return nil
}
