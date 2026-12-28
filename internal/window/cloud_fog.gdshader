// SPDX-License-Identifier: MIT
shader_type spatial;
render_mode unshaded, blend_mix, cull_disabled, depth_draw_never, fog_disabled;

uniform sampler2D unexplored : filter_nearest, repeat_disable;
uniform bool wrap_x;
uniform bool wrap_y;
uniform float fog_plane;
uniform float reveal_age;

vec2 coverage_at(vec2 cell, vec2 size) {
 vec2 at = mix(cell, mod(cell, size), vec2(wrap_x ? 1.0 : 0.0, wrap_y ? 1.0 : 0.0));
 if (any(lessThan(at, vec2(0.0))) || any(greaterThanEqual(at, size))) {
  return vec2(0.0);
 }
 vec4 state = texelFetch(unexplored,ivec2(at),0);
 return vec2(state.r,max(0.0,state.a-reveal_age));
}




const float max_feather = 0.37;

vec4 brush_weights(vec2 p, float radius) {

 vec2 f = clamp(0.5+(fract(p-0.5)-0.5)/(2.0*radius),0.0,1.0);
 vec2 w = f*f*(3.0-2.0*f);
 return vec4(1.0-w.x,w.x,1.0-w.x,w.x)*vec4(1.0-w.y,1.0-w.y,w.y,w.y);
}

bool brush(vec2 p, vec2 size, out vec4 hidden, out vec4 deadlines) {
 vec2 cell = floor(p-0.5);
 vec2 a = coverage_at(cell,size);
 vec2 b = coverage_at(cell+vec2(1.0,0.0),size);
 vec2 c = coverage_at(cell+vec2(0.0,1.0),size);
 vec2 d = coverage_at(cell+1.0,size);
 vec4 weights = brush_weights(p,max_feather);
 hidden = vec4(a.x,b.x,c.x,d.x);
 deadlines = vec4(a.y,b.y,c.y,d.y);
 return dot(weights,hidden+deadlines)>0.0;
}



vec2 wind_gradient(vec2 cell, vec2 period) {
 vec2 q = mod(cell,period);
 vec3 h = fract(vec3(q.xyx)*vec3(0.1031,0.11369,0.13787));
 h += dot(h,h.yzx+19.19);
 vec2 g = fract((h.xx+h.yz)*h.zy)*2.0-1.0;
 return g*inversesqrt(max(dot(g,g),0.0001));
}

vec3 swell(vec2 p, vec2 size, float frequency, vec2 drift) {
 vec2 period = max(round(size*frequency*vec2(0.72,1.30)),vec2(2.0));
 vec2 q = p*(period/size)+drift;
 vec2 cell = floor(q);
 vec2 r = fract(q);
 vec2 u = r*r*r*(r*(r*6.0-15.0)+10.0);
 vec2 du = 30.0*r*r*(r-1.0)*(r-1.0);
 vec2 a = wind_gradient(cell,period);
 vec2 b = wind_gradient(cell+vec2(1.0,0.0),period);
 vec2 c = wind_gradient(cell+vec2(0.0,1.0),period);
 vec2 d = wind_gradient(cell+1.0,period);
 vec4 value = vec4(dot(a,r),dot(b,r-vec2(1.0,0.0)),dot(c,r-vec2(0.0,1.0)),dot(d,r-1.0));
 vec2 rows = mix(value.xz,value.yw,u.x);
 vec2 slope = mix(mix(a,b,u.x),mix(c,d,u.x),u.y) +
  du*vec2(mix(value.y-value.x,value.w-value.z,u.y),rows.y-rows.x);
 return vec3(mix(rows.x,rows.y,u.y),slope);
}

varying float backing;
varying vec3 ground;
varying vec4 projection;

void vertex() {
 ground = VERTEX;
 if (UV.x<0.0) {
  backing = -1.0;
  projection = PROJECTION_MATRIX*(MODELVIEW_MATRIX*vec4(VERTEX,1.0));
 } else {
  backing = VERTEX.z;
  projection = vec4(VERTEX.xy,1.0,1.0);
 }
 POSITION = projection;
}

void fragment() {


 vec2 ndc = projection.xy/projection.w;
 vec4 a = INV_PROJECTION_MATRIX*vec4(ndc,1.0,1.0);
 vec4 b = INV_PROJECTION_MATRIX*vec4(ndc,0.0,1.0);
 vec3 start = a.xyz/a.w;
 vec3 delta = b.xyz/b.w-start;
 vec3 origin = (INV_VIEW_MATRIX*vec4(start,1.0)).xyz;
 vec3 ray = mat3(INV_VIEW_MATRIX)*delta;
 if (abs(ray.y)<0.000001) { discard; }
 float t = (fog_plane-origin.y)/ray.y;
 if (t<0.0 || t>1.0) { discard; }
 vec2 p = origin.xz+ray.xz*t;
 vec2 size = vec2(textureSize(unexplored,0));



 vec2 sample_point = p;
 float bias = 0.001;
 if (backing < -0.5) {
  if (ground.y <= fog_plane - normalize(ray).y*bias) { discard; }
  sample_point = ground.xz;
  DEPTH = min(1.0, FRAGCOORD.z * 1.00001);
 } else {
  vec3 test_point = start+normalize(delta)*max(0.0,length(delta)*t-bias);
  vec4 clip = PROJECTION_MATRIX*vec4(test_point,1.0);
  DEPTH = clamp(clip.z/clip.w,0.0,1.0);
 }
 vec4 hidden, deadlines;
 if (!brush(sample_point,size,hidden,deadlines)) { discard; }
 if (backing>0.5) {


  float count = dot(hidden,vec4(1.0));
  if (count<0.5 || count>3.5) { discard; }
  if ((!wrap_x && (p.x<0.0 || p.x>=size.x)) ||
      (!wrap_y && (p.y<0.0 || p.y>=size.y))) { discard; }
  DEPTH = 0.0;
 }

 float phase = TIME*(6.28318530718/180.0);
 vec2 wind = vec2(cos(phase),sin(phase));
 vec3 base = swell(p,size,0.43,vec2(8.7,2.4)+wind*0.23);


 vec2 rise = -ray.xz/max(abs(ray.y),0.50*length(ray));
 vec2 warped = p+base.yz*0.11;
 vec3 bank = swell(warped+rise*0.08,size,0.94,vec2(2.8,12.7)+wind*0.52);
 warped += rise*(0.14+0.12*smoothstep(-0.4,0.4,bank.x));
 vec3 tuft = swell(warped,size,2.07,vec2(1.1,7.3)+wind*1.03);
 vec3 curl = swell(warped,size,4.47,vec2(14.3,1.7)+wind*1.94);
 vec3 mist = swell(warped,size,10.03,vec2(5.2,21.6)+wind*4.1);
 vec3 body = base*0.52+bank*0.37+tuft*0.24+curl*0.18+mist*0.10;
 float density = smoothstep(-0.49,0.39,body.x);


 vec2 slope = base.yz*0.24+bank.yz*0.46+tuft.yz*0.36+curl.yz*0.17;
 vec3 normal = normalize(vec3(-slope,1.0));
 float sun = dot(normal,vec3(-0.48,-0.64,0.60));
 float light = smoothstep(0.0,1.0,0.18+0.55*density+0.38*sun);
 vec3 rgb = mix(vec3(0.49,0.59,0.71),vec3(0.99,0.997,1.0),light);


 float fringe = smoothstep(-0.45,0.45,tuft.x+0.85*curl.x+0.55*mist.x);
 vec4 weights = brush_weights(sample_point,mix(0.14,max_feather,fringe));
 float mass = dot(weights,hidden);
 float alpha = smoothstep(0.0,1.0,sqrt(clamp(mass*4.0,0.0,1.0)));


 vec4 fading = smoothstep(vec4(0.0),vec4(0.25),weights)*deadlines;
 float veil = max(max(fading.x,fading.y),max(fading.z,fading.w));
 float dissolve = smoothstep(0.0,1.0,veil+veil*(1.0-veil)*(density-0.5)*1.6);
 ALBEDO = display_rgb(rgb);
 ALPHA = backing>0.5 ? 1.0 : max(alpha,dissolve);
}
