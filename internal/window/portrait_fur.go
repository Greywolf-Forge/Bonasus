// SPDX-License-Identifier: MIT
//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

func portraitFurShader(sh *nap.RestShape, f *nap.LeaderFur) string {
	var b strings.Builder
	cull := "cull_front"
	if st := sh.Raster.Stencil; st != nil && st.DrawMode == 3 {
		cull = "cull_disabled"
	}
	fmt.Fprintf(&b, "shader_type spatial;render_mode unshaded,%s,depth_draw_always,blend_mix;\n", cull)
	b.WriteString(spatialDisplayRGB)
	b.WriteString(`
 uniform sampler2D albedo_tex:filter_linear_mipmap,repeat_disable;
 varying vec3 fur_color;
 void vertex() {
    vec3 surface = vec3(VERTEX.x,-VERTEX.z,VERTEX.y);
    vec3 n = normalize(CUSTOM0.xyz);
    vec3 diffuse = vec3(0.);
 `)
	for _, i := range [...]int{1, 0, 2} {
		fmt.Fprintf(&b, "diffuse += %s * clamp(dot(n,normalize(%s-surface)),0.,1.);\n", lightRGB(f.Diffuse[i]), lightRGB(f.Position[i]))
	}
	b.WriteString(`
    fur_color = clamp(diffuse,vec3(0.),vec3(1.));
 }
 void fragment(){
    vec4 base = texture(albedo_tex,UV);
    if(base.a <= 180./255.) { discard; }
    ALBEDO = display_rgb(base.rgb*fur_color);
    ALPHA = base.a;
 }`)
	return b.String()
}
