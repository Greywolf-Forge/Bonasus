//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"image"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/presentation"
)

const projectedWaterShader = `shader_type spatial;
render_mode unshaded, cull_disabled, blend_mix, depth_draw_always;
uniform sampler2D wave_normals : filter_linear_mipmap,repeat_enable;
uniform sampler2D coast_fade : filter_linear,repeat_enable;
uniform sampler2D water_grid : filter_linear_mipmap,repeat_enable;
uniform sampler2D map_fog : source_color,filter_linear_mipmap,repeat_enable;
uniform samplerCube water_sky : source_color,filter_linear_mipmap,repeat_disable;
uniform sampler2D water_mirror : source_color,filter_linear,repeat_disable;
uniform sampler2D water_below : source_color,filter_linear,repeat_disable;
` + spatialDisplayRGB + mapFogProjectionRows + waterUVProjectionDeclaration + `
uniform vec2 water_center;
uniform float water_plot_size;
uniform float water_plane;
uniform vec3 water_camera;
uniform vec3 water_sun;
uniform vec3 water_optics;
uniform vec3 water_grid_transform;
uniform vec3 mirror_x;
uniform vec3 mirror_y;
uniform vec3 mirror_z;
uniform vec3 mirror_origin;
uniform vec3 below_x;
uniform vec3 below_y;
uniform vec3 below_z;
uniform vec3 below_origin;
varying highp vec3 eye_ray;
varying highp vec4 wave_coords;
varying highp vec2 grid_coords;
varying highp vec2 visibility_coords;
varying highp vec3 mirror_xyw;
varying highp vec3 below_xyw;
void vertex(){
 vec2 p = (VERTEX.xz-water_center)*vec2(water_plot_size,-water_plot_size);
 vec3 world = vec3(p,water_plane);
 eye_ray = normalize(water_camera-world);
 wave_coords = vec4(source_water_uv0(world),source_water_uv1(world));
 grid_coords = p*water_grid_transform.z+water_grid_transform.xy;
 visibility_coords = projected_map_fog(VERTEX);
 mirror_xyw = mirror_origin+p.x*mirror_x+p.y*mirror_y+water_plane*mirror_z;
 below_xyw = below_origin+p.x*below_x+p.y*below_y+water_plane*below_z;
}
void fragment(){
 if(water_source_active<0.5 || map_fog_active<0.5){discard;}
 vec3 slopes = texture(wave_normals,wave_coords.xy).rgb+texture(wave_normals,wave_coords.zw).rgb-vec3(1.);
 vec3 n = normalize(slopes*vec3(2.,2.,1.));
 float shore = texture(coast_fade,UV).r;
 vec3 vis = texture(map_fog,visibility_coords).rgb;
 vec4 sky = texture(water_sky,reflect(-eye_ray,n));
 vec4 above = texture(water_mirror,mirror_xyw.xy/mirror_xyw.z+n.xy*water_optics.y);
 vec2 texel = 1.0 / vec2(textureSize(water_below,0));
 vec2 refraction = n.xy * shore * min(vec2(water_optics.z),texel);
 vec4 below = texture(water_below,below_xyw.xy/below_xyw.z+refraction);
 if(below.a<=0.){discard;}
 float grazing = 1.-dot(eye_ray,n);
 float weight = shore*mix(0.1+0.6*grazing*grazing,0.5,water_optics.x);
 vec3 reflected = vis*mix(sky.rgb,above.rgb,above.a);
 float sparkle = shore*vis.r*(1.-above.a)*sky.a*sky.a;
 float offshore = smoothstep(0.35,0.98,shore);
 vec3 transmitted = below.rgb*mix(vec3(1.),vec3(0.67,0.86,0.97),offshore);
 vec3 linear_rgb = mix(transmitted,reflected,weight)+sparkle*water_sun*water_sun;
 linear_rgb += vis*texture(water_grid,grid_coords).rgb;
 vec2 rim = smoothstep(vec2(0.0),vec2(0.18),min(UV2,vec2(1.)-UV2));
 float mouth = rim.x*rim.y;
 vec3 channel = transmitted * vec3(0.22,0.62,0.96);
 linear_rgb += (channel-transmitted)*mouth*(1.-weight);
 ALBEDO = display_rgb(sqrt(max(linear_rgb,vec3(0.))));
 float depth_coverage = min(1.,below.a/0.75);
 float inlet = smoothstep(0.22,0.88,shore) * smoothstep(0.,1.,depth_coverage);
 ALPHA = depth_coverage * mix(1.,0.65*inlet,mouth);
}`

func waterGridTransform(size image.Point, plot float32, enabled bool) vec3 {
	if !enabled {
		return vec3{.5, .5, 0}
	}
	return vec3{float32(size.X&1) * .5, float32(size.Y&1) * .5, 1 / plot}
}

func waterXYW(m [16]float64) (rows [4]vec3) {
	for i := range rows {
		rows[i] = vec3{float32(m[4*i]), float32(m[4*i+1]), float32(m[4*i+3])}
	}
	return rows
}

type waterOptics struct {
	size                   image.Point
	plot, plane            float32
	eye, sun, optics, grid vec3
	mirror, below          [4]vec3
}

func projectedWaterInputs(plan fxcontract.WaterPlan, stamp fxcontract.WaterFrameStamp,
	camera presentation.WorldFrame, height, plot float32, size image.Point, grid bool,
	zoom float32, sun vec3, reflection, refraction *fxcontract.WaterCapture) (waterOptics, error) {
	distortion, err := validateWaterProjections(plan, stamp, camera, height, reflection, refraction)
	if err != nil {
		return waterOptics{}, err
	}
	return waterProjectionWords(camera, height, plot, size, grid, zoom, sun, distortion, reflection.WorldToTexture, refraction.WorldToTexture)
}

func selectedWaterInputs(pub *presentation.UnitFramePublication, height, plot float32, size image.Point, grid bool, viewer, team int) ([2]*presentation.WaterSelection, waterOptics, error) {
	pair, err := currentWaterSelectionPublication(pub, height, viewer, team)
	if err != nil {
		return pair, waterOptics{}, err
	}
	camera := pub.Frame.Camera

	zoom := camera.Current.Zoom
	if !zoom.Known {
		return [2]*presentation.WaterSelection{}, waterOptics{}, errors.New("Water projection lacks the applied camera zoom")
	}
	sun := *pub.WaterSunDiffuse
	a, b := pair[0].View, pair[1].View
	v, err := waterProjectionWords(camera, height, plot, size, grid, zoom.Value, vec3{sun[0], sun[1], sun[2]}, vec2{a.Distortion, b.Distortion}, a.WorldToTexture, b.WorldToTexture)
	if err != nil {
		return [2]*presentation.WaterSelection{}, waterOptics{}, err
	}
	return pair, v, nil
}

func waterProjectionWords(camera presentation.WorldFrame, height, plot float32, size image.Point, grid bool, zoom float32, sun vec3, distortion vec2, mirror, below [16]float64) (waterOptics, error) {
	if size.X <= 0 || size.Y <= 0 || !(plot > 0) {
		return waterOptics{}, errors.New("invalid water map dimensions")
	}
	for _, x := range [...]float32{height, plot, 1 / plot, zoom, distortion.X, distortion.Y, sun.X, sun.Y, sun.Z} {
		if !currentTextureFinite(float64(x)) {
			return waterOptics{}, errors.New("nonfinite projected water parameter")
		}
	}
	v := waterOptics{
		size: size, plot: plot, plane: height,
		eye: vec3{float32(camera.Eye[0]), float32(camera.Eye[1]), float32(camera.Eye[2])},
		sun: sun, optics: vec3{zoom, distortion.X, distortion.Y}, grid: waterGridTransform(size, plot, grid),
		mirror: waterXYW(mirror), below: waterXYW(below),
	}

	finite := func(x vec3) bool {
		return currentTextureFinite(float64(x.X)) && currentTextureFinite(float64(x.Y)) && currentTextureFinite(float64(x.Z))
	}
	if !finite(v.eye) {
		return waterOptics{}, errors.New("Water eye exceeds shader precision")
	}
	for i := range v.mirror {
		if !finite(v.mirror[i]) || !finite(v.below[i]) {
			return waterOptics{}, errors.New("Water projection exceeds shader precision")
		}
	}
	return v, nil
}

func (w *Window) bindWaterOptics(part *spatialPart, maps waterTextures, v waterOptics) error {
	if err := w.check(); err != nil {
		return err
	}
	if part == nil || part.mesh == nil || part.material == nil || maps.owner != w || maps.generation != w.textures.generation || w.textures.byPath == nil {
		return errors.New("projected water needs a live material in the owning texture generation")
	}
	for _, item := range []struct {
		name string
		tex  cachedTexture
	}{
		{"wave_normals", maps.normal}, {"coast_fade", maps.coast}, {"water_grid", maps.grid}, {"water_sky", maps.environment},
	} {
		if item.tex.ref == nil {
			return errors.New("projected water map is missing")
		}
		if err := bindSpatialTexture(part, item.name, item.tex); err != nil {
			return err
		}
	}
	return w.setWaterProjection(part.material, v)
}

func (w *Window) setWaterProjection(material nodeRef, v waterOptics) error {
	return w.updateWaterProjection(material, v, nil)
}

func (w *Window) updateWaterProjection(material nodeRef, v waterOptics, prior *waterOptics) error {
	s := scene{w: w}
	v.publish(prior, func(name string, x any) { s.set(material, "set_shader_parameter", name, x) })
	return s.err
}

func (v waterOptics) publish(prior *waterOptics, set func(string, any)) {
	if prior == nil || prior.size != v.size {
		set("water_center", vec2{float32(v.size.X) * .5, float32(v.size.Y) * .5})
	}
	if prior == nil || prior.plot != v.plot {
		set("water_plot_size", float64(v.plot))
	}
	if prior == nil || prior.plane != v.plane {
		set("water_plane", float64(v.plane))
	}
	if prior == nil || prior.eye != v.eye {
		set("water_camera", v.eye)
	}
	if prior == nil || prior.sun != v.sun {
		set("water_sun", v.sun)
	}
	if prior == nil || prior.optics != v.optics {
		set("water_optics", v.optics)
	}
	if prior == nil || prior.grid != v.grid {
		set("water_grid_transform", v.grid)
	}
	for i, name := range [...]string{"mirror_x", "mirror_y", "mirror_z", "mirror_origin"} {
		if prior == nil || prior.mirror[i] != v.mirror[i] {
			set(name, v.mirror[i])
		}
	}
	for i, name := range [...]string{"below_x", "below_y", "below_z", "below_origin"} {
		if prior == nil || prior.below[i] != v.below[i] {
			set(name, v.below[i])
		}
	}
}

func validateWaterProjections(plan fxcontract.WaterPlan, stamp fxcontract.WaterFrameStamp,
	camera presentation.WorldFrame, height float32, reflection, refraction *fxcontract.WaterCapture) (vec2, error) {
	if err := fxcontract.ValidateWaterFrame(plan, stamp, reflection, refraction); err != nil {
		return vec2{}, err
	}
	if plan.Capability != fxcontract.WaterColonization {
		return vec2{}, errors.New("stock water has no projected inputs")
	}
	r, t, err := camera.WaterViews(height)
	if err != nil {
		return vec2{}, err
	}
	if reflection.WorldToTexture != r.WorldToTexture || refraction.WorldToTexture != t.WorldToTexture {
		return vec2{}, errors.New("water capture projection differs from the active camera")
	}
	return vec2{r.Distortion, t.Distortion}, nil
}
