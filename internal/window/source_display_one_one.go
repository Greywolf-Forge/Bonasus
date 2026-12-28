//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/nap"
)

type sourceDisplayOneOneEmission struct {
	code   string
	target spatialTargetBorrow
	route  bool
}

func sourceDisplayOneOneShape(sh *nap.RiverPart) error {
	if sh == nil || sh.Base || !sh.Contour || sh.CutTree || sh.UseSourceZ ||
		sh.Hidden || sh.Shader != "" || sh.Bones != 0 ||
		sh.Alpha == nil || sh.Alpha.Flags != 0x1201 ||
		sh.Material == nil || sh.Material.Alpha != 1 ||
		sh.Material.Ambient != (nap.NIFVec3{X: 1, Y: 1, Z: 1}) ||
		sh.Material.Diffuse != (nap.NIFVec3{X: 1, Y: 1, Z: 1}) ||
		sh.Material.Emissive != (nap.NIFVec3{}) || sh.Material.Specular != (nap.NIFVec3{}) ||
		sh.Specular != nil && sh.Specular.Flags&1 != 0 ||
		sh.Raster.Vertex == nil || sh.Raster.Vertex.Vertex != 2 || sh.Raster.Vertex.Light != 1 {
		return errors.New("source display ONE/ONE requires its plain contour LIGHT1/MCS2 source and GREATER alpha")
	}
	if sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) <= 2 ||
		len(sh.TextureFiles) <= 2 || sh.TextureFiles[0] == "" || sh.TextureFiles[2] == "" ||
		len(sh.Texturing.ShaderTextures) != 0 || len(sh.Tracks) != 2 {
		return errors.New("source display ONE/ONE requires the source BASE/DETAIL and two texture tracks")
	}
	for i, d := range sh.Texturing.Textures {
		if d.Enabled != (i == 0 || i == 2) {
			return errors.New("source display ONE/ONE has a missing or additional texture stage")
		}
	}
	depth := sh.Raster.Depth
	if depth == nil || depth.TestFunction != 3 || (depth.Flags != 15 && depth.Flags != 13) ||
		sh.Raster.Stencil != nil {
		return errors.New("source display ONE/ONE requires the admitted plain contour raster")
	}
	var seen [2]bool
	for _, track := range sh.Tracks {
		j := 0
		if track.Slot == 2 {
			j = 1
		} else if track.Slot != 0 {
			return errors.New("source display ONE/ONE has an unbound texture track")
		}
		if seen[j] {
			return errors.New("source display ONE/ONE has repeated texture tracks")
		}
		seen[j] = true
	}
	return nil
}

func riverWispProgram(sh *nap.RiverPart, plot float32, visibility string, textures []riverTexture) (string, error) {
	if sh == nil || sh.Texturing == nil || sh.Alpha == nil || sh.Alpha.Flags != 0x1201 ||
		len(sh.Texturing.Textures) <= 2 || len(textures) != 2 {
		return "", errors.New("missing source ONE/ONE program operands")
	}
	if math.IsNaN(float64(plot)) || math.IsInf(float64(plot), 0) || plot <= 0 {
		return "", errors.New("invalid source ONE/ONE plot scale")
	}
	decl, uv := "", ""
	for j, name := range [2]string{"flow_a", "flow_b"} {
		desc := sh.Texturing.Textures[j*2]
		transform, err := textureUV(name+"_uv", name, desc)
		if err != nil {
			return "", err
		}
		binding := textures[j]
		wrap := spatialSamplerWrap(desc.Clamp)
		if binding.name != name || binding.filter != int(desc.Filter) || binding.wrap != wrap {
			return "", errors.New("source ONE/ONE binding differs from its texture descriptor")
		}
		decl += "uniform sampler2D " + name + ":filter_linear_mipmap," + wrap + ";\n"
		uv += transform
	}
	blend, output, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", err
	}
	code := "shader_type spatial;render_mode unshaded,cull_disabled," + blend + ",depth_draw_never;" +
		spatialOverlayHead(plot) + decl + "uniform float offset_a;uniform float offset_b;" + uv +
		"void fragment(){" + visibility + `
	vec4 a=texture(flow_a,flow_a_uv(UV,offset_a));
	vec4 b=texture(flow_b,flow_b_uv(UV,offset_b));
	if(a.a*source_light.a<=` + fmt.Sprintf("%.9e", float64(sh.Alpha.Threshold)/255) + `){discard;}
	ALBEDO=visibility*clamp(2.*a.rgb*b.rgb*source_light.rgb,vec3(0.),vec3(1.));` + output + `}`
	for _, binding := range textures {
		code = spatialMips(code, binding.texture, binding.filter, binding.name, binding.name, binding.wrap)
	}
	return code, nil
}

func (l *Land) overlayOneOneTarget(light *preparedLight) (spatialTargetBorrow, error) {
	var zero spatialTargetBorrow
	if l == nil || l.window == nil || l.units == nil || l.units.port == nil ||
		l.units.sourceDisplayProfile != sourceDisplayMIXTypedADD {
		return zero, errors.New("source ONE/ONE emission requires the live typed ADD Land target")
	}
	if l.source == nil || l.source.Fog() == nil || light == nil {
		return zero, errors.New("source ONE/ONE emission requires its Land visibility owner and prepared light")
	}
	target, err := l.window.borrowSpatialTarget(l.units.port)
	if err != nil {
		return zero, err
	}
	if !target.domain || target.profile != sourceDisplayMIXTypedADD {
		return zero, errors.New("source ONE/ONE emission changed target profile")
	}
	actual, err := l.window.RendererIdentity()
	if err != nil {
		return zero, err
	}
	if actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan" {
		return zero, errors.New("source ONE/ONE emission requires actual Forward+ Vulkan")
	}
	return target, nil
}

func (l *Land) emitSourceDisplayOneOne(sh *nap.RiverPart, plot float32, light *preparedLight, textures []riverTexture) (sourceDisplayOneOneEmission, error) {
	var zero sourceDisplayOneOneEmission
	if err := sourceDisplayOneOneShape(sh); err != nil {
		return zero, err
	}
	target, err := l.overlayOneOneTarget(light)
	if err != nil {
		return zero, err
	}
	for _, texture := range textures {
		if texture.texture.ref == nil {
			return zero, errors.New("source ONE/ONE emission lost a physical texture")
		}
	}
	visibility := l.overlayVisibility(l.source.Fog().Size(), light)
	code, err := riverWispProgram(sh, plot, visibility, textures)
	if err != nil {
		return zero, err
	}
	if err = sourceDisplayOneOneCodePostcondition(code); err != nil {
		return zero, err
	}
	return sourceDisplayOneOneEmission{code: code, target: target}, nil
}

func sourceDisplayOneOneCodePostcondition(code string) error {
	const tail = "ALBEDO=display_rgb(ALBEDO);ALPHA=0.;"
	if strings.Count(code, spatialDisplayRGB) != 1 || strings.Count(code, "display_rgb(") != 2 ||
		strings.Count(code, tail) != 1 || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, "if(a.a*source_light.a<=") != 1 ||
		strings.Count(code, "ALBEDO=visibility*clamp(2.*a.rgb*b.rgb*source_light.rgb,vec3(0.),vec3(1.));") != 1 ||
		strings.Count(code, "ALBEDO=") != 2 || strings.Count(code, "ALPHA=") != 1 ||
		strings.Count(code, "blend_premul_alpha") != 1 || strings.Contains(code, "source_color") {
		return errors.New("source ONE/ONE program changed its GREATER test or alpha-independent additive tail")
	}
	return nil
}

func sourceDisplayOneOneGeometry(g plotGeometry) error {
	n := len(g.point)
	if n == 0 || len(g.uv) != n || len(g.rgb) != n || len(g.light) != n || len(g.colors) != 0 && len(g.colors) != n {
		return errors.New("source ONE/ONE geometry lost its actual position/UV/light streams")
	}
	finite := func(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
	for i := range n {
		for _, v := range g.point[i] {
			if !finite(v) {
				return errors.New("source ONE/ONE geometry has a nonfinite position")
			}
		}
		for _, v := range g.uv[i] {
			if !finite(v) {
				return errors.New("source ONE/ONE geometry has a nonfinite UV")
			}
		}
		for _, v := range g.rgb[i] {
			if !finite(v) || v < 0 || v > 1 {
				return errors.New("source ONE/ONE lighting is outside its finite source domain")
			}
		}
		if a := g.light[i][0]; !finite(a) || a < 0 || a > 1 {
			return errors.New("source ONE/ONE alpha is outside its finite source domain")
		}
	}
	for _, index := range g.indices {
		if index < 0 || int(index) >= n {
			return errors.New("source ONE/ONE geometry has an invalid source index")
		}
	}
	if len(g.indices) == 0 || len(g.indices)%3 != 0 {
		return errors.New("source ONE/ONE geometry is not a complete triangle list")
	}
	return nil
}

func (e sourceDisplayOneOneEmission) materialCode(l *Land, g plotGeometry) (string, nodeRef, error) {
	if e.code == "" || l == nil || l.window == nil || l.units == nil ||
		!e.target.domain || e.target.profile != sourceDisplayMIXTypedADD ||
		l.units.sourceDisplayProfile != sourceDisplayMIXTypedADD {
		return "", nil, errors.New("missing closed ONE/ONE emission or matching Land owner")
	}
	port, err := e.target.resolve(l.window)
	if err != nil {
		return "", nil, err
	}
	if port != l.units.port {
		return "", nil, errors.New("typed ONE/ONE emission belongs to another Land target")
	}
	if err = sourceDisplayOneOneGeometry(g); err != nil {
		return "", nil, err
	}
	code := l.captureSpatialShader(e.code)
	if e.route {
		err = routeOneOneCodePostcondition(code)
	} else {
		err = sourceDisplayOneOneCodePostcondition(code)
	}
	if err != nil {
		return "", nil, err
	}
	return code, port, nil
}
