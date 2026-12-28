//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

func currentSymbolShader(raster string) string {
	return "shader_type spatial;render_mode unshaded,blend_mix,fog_disabled," + raster + ";" + spatialDisplayRGB +
		"uniform sampler2D symbol_yield0:filter_linear_mipmap,repeat_disable;" +
		"uniform sampler2D symbol_yield1:filter_linear_mipmap,repeat_disable;" +
		"uniform sampler2D symbol_yield2:filter_linear_mipmap,repeat_disable;" +
		"uniform sampler2D symbol_fog:filter_linear_mipmap,repeat_disable;" +
		"uniform vec3 symbol_m0_x;uniform vec3 symbol_m0_y;" +
		"uniform vec3 symbol_m1_x;uniform vec3 symbol_m1_y;" +
		"uniform vec3 symbol_m2_x;uniform vec3 symbol_m2_y;" +
		"uniform vec4 symbol_fow0;uniform vec4 symbol_fow1;uniform vec4 symbol_fow2;uniform vec4 symbol_fow3;" +
		"uniform vec4 symbol_factor;varying vec2 symbol_uv0;varying vec2 symbol_uv1;varying vec2 symbol_uv2;" +
		"void vertex(){vec3 t0=vec3(UV,1.);vec3 t1=vec3(UV2,1.);vec3 t2=vec3(CUSTOM0.w,CUSTOM1.w,1.);" +
		"symbol_uv0=vec2(dot(t0,symbol_m0_x),dot(t0,symbol_m0_y));" +
		"symbol_uv1=vec2(dot(t1,symbol_m1_x),dot(t1,symbol_m1_y));" +
		"symbol_uv2=vec2(dot(t2,symbol_m2_x),dot(t2,symbol_m2_y));}" +
		"void fragment(){vec4 value=texture(symbol_yield0,symbol_uv0);" +
		"value=clamp(value+texture(symbol_yield1,symbol_uv1),vec4(0.),vec4(1.));" +
		"value=clamp(value+texture(symbol_yield2,symbol_uv2),vec4(0.),vec4(1.));" +
		"float alpha=symbol_factor.a*value.a;if(!(alpha>0.))discard;ALBEDO=display_rgb(value.rgb);ALPHA=alpha;}"
}

func currentSymbolMipCode(raster string, levels [3]int) (string, error) {
	validRaster := false
	for _, mode := range [...]uint32{0, 2, 3} {
		candidate, err := currentSymbolRaster(&nap.NIFStencilPropertyRaw{DrawMode: mode})
		if err != nil {
			return "", err
		}
		validRaster = validRaster || candidate == raster
	}
	if !validRaster {
		return "", unboundCurrentSymbol("authored mips have an unqualified inherited raster")
	}
	code := currentSymbolShader(raster)
	for i, name := range [...]string{"symbol_yield0", "symbol_yield1", "symbol_yield2"} {
		if levels[i] < 0 || levels[i] > 1 {
			return "", unboundCurrentSymbol("authored partial sampler requires exactly two retained levels")
		}
		code = spatialMipLevels(code, levels[i], 0, 2, name, name, "repeat_disable")
	}
	return code, nil
}
