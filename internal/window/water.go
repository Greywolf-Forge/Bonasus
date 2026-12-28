//go:build libgodot && linux && amd64 && cgo

package window

/*
#include <stdlib.h>
#include "lighting.h"
*/
import "C"

import (
	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/terrain"
	"errors"
	"math"
	"unsafe"
)

type WaterReport struct {
	ProcessClass                   int `json:",omitempty"`
	Base, Coast                    SceneTexture
	Patches, SuppressedWavePatches int
	Elevation                      float32
	Seconds                        *float64             `json:",omitempty"`
	SourceUV                       *WaterSourceUVReport `json:",omitempty"`
}

const waterUniforms = `uniform sampler2D coast_fade : filter_linear, repeat_enable;
uniform sampler2D water_base : filter_linear_mipmap, repeat_enable;
uniform sampler2D land_depth : filter_nearest, repeat_disable;
` + mapFogProjectionDeclaration + waterUVProjectionDeclaration + `uniform float animation_seconds;
uniform float map_fog_height;
`

const waterVisibility = ` vec2 fog_uv=projected_map_fog(vec3(canvas_xy.x,map_fog_height,canvas_xy.y));
 vec2 view_size=vec2(%.9e,%.9e);
 vec3 visibility=` + mapFogProjectedRGB + `;
`

const waterHeightTest = ` const int lod_step=%d;
 vec2 lattice=(canvas_xy+vec2(0.5))*16.0/float(lod_step);
 ivec2 origin=ivec2(floor(lattice))*lod_step;
 vec2 f=fract(lattice);
 ivec2 middle=origin+(f.x>f.y?ivec2(lod_step,0):ivec2(0,lod_step));
 float a=texelFetch(land_depth,origin,0).r;
 float b=texelFetch(land_depth,middle,0).r;
 float d=texelFetch(land_depth,origin+ivec2(lod_step),0).r;
 float height=(a*(1.0-max(f.x,f.y))+d*min(f.x,f.y)+b*abs(f.x-f.y))*255.0*%.9e;
 if(height>%.9e){discard;}
`

const waterSurface = ` const float plane=%.9e;
 vec2 world=(canvas_xy-view_size*0.5)*vec2(1.0,-1.0)*%.9e;
 vec2 uv1;
 vec2 uv2;
 if(water_source_active>0.5){
  vec3 source_position=vec3(world.x,world.y,plane);
  uv1=source_water_uv0(source_position);
  uv2=source_water_uv1(source_position);
 }else{
  vec2 scrolled=plane*animation_seconds*vec2(%.9e,%.9e);
  vec2 planar=world*%.9e;
  uv1=planar+scrolled;
  uv2=planar*vec2(-1,1)+scrolled*vec2(1,-1);
 }
 vec4 base1=texture(water_base,uv1);
 vec4 base2=texture(water_base,uv2);
 float coast=texture(coast_fade,UV).r;
 vec3 rgb=mix(base1.rgb,base2.rgb,0.5)+vec3(base1.a*base2.a*coast);
`

func textureBytes(w *Window, pixels []byte, width, height int, format int32) (*C.x5_texture, error) {
	if width < 1 || height < 1 || width > math.MaxInt32 || height > math.MaxInt32 || len(pixels) == 0 {
		return nil, errors.New("invalid terrain texture dimensions")
	}
	var f C.x5_win_error
	tex := C.x5_texture_dds(w.native, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(pixels))), C.size_t(len(pixels)), C.uint32_t(width), C.uint32_t(height), C.int32_t(format), 0, &f)
	if tex == nil {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	return tex, nil
}

func stockWaterSource(s *terrain.Surface) (terrain.WaterMaterial, bool, error) {
	m, ok := s.WaterSource()
	if !ok {
		return m, false, nil
	}
	plan := m.Plan
	if plan == (fxcontract.WaterPlan{}) {
		if m.Technique == (fxcontract.WaterDeclaration{}) {
			return m, true, nil
		}
		var err error
		plan, err = s.WaterTechnique(fxcontract.WaterCapabilities{})
		if err != nil {
			return terrain.WaterMaterial{}, false, err
		}
	}

	if plan.Capability != fxcontract.WaterBTS319 {
		return terrain.WaterMaterial{}, false, errors.New("water technique requires a different material binding")
	}
	if err := fxcontract.ValidateWaterFrame(plan, fxcontract.WaterFrameStamp{}, nil, nil); err != nil {
		return terrain.WaterMaterial{}, false, err
	}
	if plan.FallbackReason != "" {
		if m.Technique != (fxcontract.WaterDeclaration{Capability: fxcontract.WaterColonization, Version: plan.Version, Fallback: fxcontract.FallbackBTS319}) {
			return terrain.WaterMaterial{}, false, errors.New("water material did not authorize the selected fallback")
		}
	} else if m.Technique != (fxcontract.WaterDeclaration{}) && m.Technique != (fxcontract.WaterDeclaration{Capability: fxcontract.WaterBTS319, Version: plan.Version}) {
		return terrain.WaterMaterial{}, false, errors.New("missing declared water fallback reason")
	}
	return m, true, nil
}

func (p *preparedLight) prepareDepth(w *Window) error {
	if p.depth != nil {
		return nil
	}
	z := p.grid.WaterDepth()
	t, e := textureBytes(w, z.Pixels, z.Width, z.Height, 2)
	if e != nil {
		return e
	}
	z.Pixels = nil
	p.depth = t
	p.waterDepth = z
	return nil
}

func (l *Land) animateWater(seconds float64) error {
	if l.waterClock == nil {
		return nil
	}
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return errors.New("invalid presentation clock delta")
	}
	l.waterClock.waterSeconds += min(seconds, .25)
	return l.sampleWaterClock()
}
func (l *Land) sampleWaterClock() error {
	if l.waterClock == nil {
		return nil
	}
	if err := l.animateRivers(l.waterClock.waterSeconds); err != nil {
		return err
	}
	if l.waterUV != nil {
		return nil
	}
	if l.mapped != nil {
		for _, p := range l.mapped.chunks {
			if e := l.samplePlotWater(p.water); e != nil {
				return e
			}
		}
	}
	if p := l.captureWater; p != nil {
		if err := l.samplePlotWater(p.water); err != nil {
			return err
		}
	}
	l.recordWaterSample()
	return nil
}
