//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

const culturePatternShader = cultureBase + `
uniform vec4 secondary_a;
uniform vec4 secondary_b;
uniform sampler2D dot_field : filter_linear, repeat_disable;
uniform vec3 pattern_shape;
uniform vec3 pattern_style;

float coverage(float delta) {
 return clamp(delta*pattern_style.y+0.5,0.,1.);
}

float mark(vec2 field_uv, float variant, vec3 primary, float shape_alpha, vec2 world_uv) {
 float style=pattern_style.x;
 if(style<0.5){
  if(variant<0.)return 0.;
  vec2 field=texture(dot_field,field_uv).ga;
  vec2 distance_uv=vec2(abs(field.x-variant),field.y*0.75);
  float radius=sqrt(dot(distance_uv,distance_uv)+0.000001);
  return coverage(pattern_shape.y-radius);
 }
 if(style<1.5)return coverage(shape_alpha-pattern_shape.z-0.45);
 if(style>2.5 && shape_alpha<pattern_shape.z)return 0.;
 float phase=dot(primary,vec3(1.,2.3,5.7));
 float cycle=fract((world_uv.x+world_uv.y)*64.*pattern_shape.x+phase);
 return coverage(pattern_shape.y-2.*abs(cycle-0.5));
}

void fragment(){
 vec4 a=texture(albedo_tex,atlas_a);
 vec4 b=texture(albedo_tex,atlas_b);
 bool use_b=b.a*alpha_b>=a.a*alpha_a;
 vec4 base=use_b?b:a;
 float alpha=base.a*(use_b?alpha_b:alpha_a);
 if(alpha<=0.)discard;
 vec3 primary=use_b?rgb_b:rgb_a;
 vec4 second=use_b?secondary_b:secondary_a;
 float weight=mark(use_b?atlas_b:atlas_a,second.w,primary,base.a,fog_uv)*pattern_style.z;
 vec3 tint=mix(primary,second.rgb,weight);
 ALBEDO=display_rgb(tint*base.rgb*(` + mapFogProjectedRGB + `));
 ALPHA=alpha;
}`

func (l *Land) bindCulturePattern(s *scene, part *spatialPart, v terrain.CulturePiece, pass int, p *presentation.CulturePattern) error {
	s.set(part.material, "set_shader_parameter", "pattern_shape", vec3{p.Frequency, p.Fraction, p.Threshold})
	s.set(part.material, "set_shader_parameter", "pattern_style", vec3{float32(p.Style), 1 / p.Transition, p.Blend})
	field := false
	if p.Style == presentation.CultureDots {
		name, err := l.units.culture.fields.Match(l.window.textures.catalog, v.Atlas, v.AtlasPacked)
		if err != nil {
			return err
		}
		if name != "" {
			tex, err := l.window.readTexture(name, true)
			if err != nil {
				return err
			}
			if err = bindSpatialTexture(part, "dot_field", tex); err != nil {
				return err
			}
			field = true
		}
	}
	for i, key := range [...]string{"secondary_a", "secondary_b"} {
		rgb, variant := p.Secondary(v.Layers[2*pass+i].Color)
		if !field {
			variant = -1
		}
		s.set(part.material, "set_shader_parameter", key, vec4{rgb[0], rgb[1], rgb[2], variant})
	}
	return s.err
}
