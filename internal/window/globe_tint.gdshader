// SPDX-License-Identifier: MIT
shader_type canvas_item;
render_mode unshaded, blend_mix;

uniform float curved_view;
uniform float globe_ar; uniform float globe_ag; uniform float globe_ab;
uniform float globe_dr; uniform float globe_dg; uniform float globe_db;

vec3 lit(float facing) {
 vec3 ambient=vec3(globe_ar,globe_ag,globe_ab);
 vec3 diffuse=vec3(globe_dr,globe_dg,globe_db);
 return clamp(ambient + diffuse*facing,vec3(0.),vec3(1.));
}
uniform sampler2D land_capture : filter_linear,repeat_disable;
varying vec4 surface_stream;

void vertex() {
 surface_stream = COLOR;
 COLOR = vec4(1.);
}

uniform sampler2D layer_colors : filter_nearest, repeat_disable;
uniform float wrap_x;
uniform float wrap_y;
uniform float parallel_view;
uniform float eye_x;
uniform float eye_y;
uniform float eye_z;
uniform float ray_x;
uniform float ray_y;
uniform float ray_z;
uniform float dx_x;
uniform float dx_y;
uniform float dx_z;
uniform float dy_x;
uniform float dy_y;
uniform float dy_z;
uniform float fog_plane;
uniform float near_t;
uniform float far_t;

uniform float samples_per_plot;
uniform float world_cols;
uniform float world_rows;
uniform sampler2D cloud_base : filter_linear_mipmap,repeat_enable;
uniform sampler2D cloud_decal : filter_linear,repeat_enable;
uniform sampler2D map_fog : filter_linear,repeat_enable;
uniform float sky_width;
uniform float sky_length;
uniform float sky_height;
uniform float land_bias;
uniform float sky_alpha;
uniform float decal_alpha;
uniform float base_00; uniform float base_01; uniform float base_02;
uniform float base_10; uniform float base_11; uniform float base_12;
uniform float fog_00; uniform float fog_01; uniform float fog_02;
uniform float fog_10; uniform float fog_11; uniform float fog_12;

vec2 cloud_uv(vec2 uv) {
 vec3 st = vec3(uv, 1.);
 return vec2(dot(st,vec3(base_00,base_01,base_02)), dot(st,vec3(base_10,base_11,base_12)));
}

vec4 cloud_sample(vec4 col, vec2 uv, float weight) {
 vec3 st = vec3(uv, 1.);
 vec2 fog = vec2(dot(st,vec3(fog_00,fog_01,fog_02)), dot(st,vec3(fog_10,fog_11,fog_12)));
 col.rgb *= texture(map_fog,fog).rgb;
 col.a *= weight;
 return col;
}

vec4 over(vec4 layer, vec4 previous) {
 return vec4(layer.rgb*layer.a,layer.a)+previous*(1.-layer.a);
}

bool in_bounds(vec2 uv) {
 return all(greaterThanEqual(uv,vec2(0.))) && all(lessThan(uv,vec2(1.)));
}

void fragment() {
 if (curved_view>0.) {
  int pass_id = int(floor(surface_stream.r*8.+.5));
  float reciprocal = max(dot(surface_stream.ab,vec2(256.,1.))/257.,1./65535.);
  vec2 st = UV/reciprocal;
  vec3 sunlight=lit(surface_stream.g/reciprocal);
  if (pass_id==0) {
   COLOR = vec4(0.,0.,0.,1.);
  } else if (pass_id==1) {
   COLOR = textureGrad(TEXTURE,fract(st),dFdx(st),dFdy(st));
  } else if (pass_id==2) {
   vec4 ice = textureGrad(TEXTURE,fract(UV),dFdx(UV),dFdy(UV));
   COLOR = vec4(ice.rgb*texture(map_fog,surface_stream.gb).rgb*lit(surface_stream.a),ice.a);
  } else if (pass_id==3) {
   vec3 st1 = vec3(st,1.);
   vec2 ft = vec2(dot(st1,vec3(fog_00,fog_01,fog_02)), dot(st1,vec3(fog_10,fog_11,fog_12)));
   vec3 land = texture(land_capture,st).rgb*texture(map_fog,ft).rgb;
   vec4 shade = cloud_sample(texture(cloud_decal,cloud_uv(st)),st,decal_alpha);
   land = mix(land,shade.rgb,shade.a)*sunlight;
   if (samples_per_plot>0.) {
    ivec2 dim = textureSize(layer_colors,0);
    vec4 tint = texelFetch(layer_colors,clamp(ivec2(floor(st*vec2(dim))),ivec2(0),dim-1),0);
    land = mix(land,tint.rgb,tint.a);
   }
   COLOR=vec4(land,1.);
  } else {
   COLOR=cloud_sample(texture(cloud_base,cloud_uv(st)),st,sky_alpha)*vec4(sunlight,1.);
  }
 } else {
 vec3 offset = UV.x*vec3(dx_x,dx_y,dx_z) + UV.y*vec3(dy_x,dy_y,dy_z);
 vec3 ray = vec3(ray_x,ray_y,ray_z) + (1.-parallel_view)*offset;
 if (abs(ray.z)<0.000001) { discard; }
 vec3 eye = vec3(eye_x,eye_y,eye_z)+parallel_view*offset;
 vec2 size = vec2(world_cols,world_rows);
 vec2 wrap = vec2(wrap_x,wrap_y);
 vec4 result = vec4(0.);
 vec2 extent = vec2(sky_width,sky_length);
 if (decal_alpha>0.) {
  float t = (land_bias-eye.z)/ray.z;
  vec2 uv = (eye.xy+ray.xy*t-size*.5)/extent+.5;
  vec2 at = uv-floor(uv)*wrap;
  if (t>=near_t && t<=far_t && in_bounds(at)) {
   result=over(cloud_sample(texture(cloud_decal,cloud_uv(at)),at,decal_alpha),result);
  }
 }
 if (samples_per_plot>0.) {
  float t = (fog_plane-eye.z)/ray.z;
  vec2 p = eye.xy+ray.xy*t;
  vec2 at = mix(p, mod(p, size), wrap);
  if (t>=near_t && t<=far_t && in_bounds(at/size)) {
   result=over(texelFetch(layer_colors,ivec2(floor(at*samples_per_plot)),0),result);
  }
 }
 if (sky_alpha>0.) {
  float t = (sky_height-eye.z)/ray.z;
  vec2 uv = (eye.xy+ray.xy*t-size*.5)/extent+.5;
  vec2 at = uv-floor(uv)*wrap;
  vec2 continuous = cloud_uv(uv);
  vec2 dx = dFdx(continuous);
  vec2 dy = dFdy(continuous);
  if (t>=near_t && t<=far_t && in_bounds(at)) {
   result=over(cloud_sample(textureGrad(cloud_base,cloud_uv(at),dx,dy),at,sky_alpha),result);
  }
 }
 if (result.a<=0.) { discard; }
 COLOR = vec4(result.rgb/result.a,result.a);
}
}
