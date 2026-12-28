//go:build libgodot && linux && amd64 && cgo

package window

import "bonasusx5/internal/gfc/theme"

func needsGridClamp(l theme.PanelLayer) bool {
	if l.Add || l.Overwrite || l.SignedRGB || l.Center != theme.BitmapBilinear || l.Sides != theme.BitmapBilinear {
		return false
	}
	m := l.Margin
	return l.Columns > 1 && (m[0] == 0 || m[2] == 0) ||
		l.Rows > 1 && (m[1] == 0 || m[3] == 0)
}

func (p themeDraw) gridCenter() (vec2, vec2) {
	r, m := p.region, p.layer.Margin
	return vec2{float32(r[0] + m[0]), float32(r[1] + m[1])},
		vec2{float32(r[0] + r[2] - m[2]), float32(r[1] + r[3] - m[3])}
}

const gridClampShader = `shader_type canvas_item;
render_mode unshaded, blend_mix;
uniform vec2 center_begin;
uniform vec2 center_end;
varying vec4 tint;
void vertex() { tint = COLOR; }
void fragment() {
    vec2 extent = vec2(textureSize(TEXTURE, 0));
    vec2 p = UV * extent;
    vec2 inside = step(center_begin, p) * (vec2(1.0) - step(center_end, p));
    vec2 lo = center_begin + vec2(0.5);
    vec2 hi = max(lo, center_end - vec2(0.5));
    vec2 sample_at = mix(p, clamp(p, lo, hi), inside);
    COLOR = tint * texture(TEXTURE, sample_at / extent);
}`
