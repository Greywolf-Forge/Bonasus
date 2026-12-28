//go:build libgodot && linux && amd64 && cgo

package window

/*
#include <stdlib.h>
#include "lighting.h"
*/
import "C"
import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

type LightReport struct {
	Source        nap.AssetRef
	Width, Height int
	SHA256        string
}
type terrainMaterialKey struct {
	detail, grid string
	levels       uint32
	alpha        bool
}
type preparedLight struct {
	sun          nap.StaticLightRig
	grid         *terrain.Relief
	scale        [2]float32
	affine       [4]float32
	depth        *C.x5_texture
	waterDepth   terrain.WaterDepth
	waterSeconds float64
	texture      *C.x5_texture
	materials    map[terrainMaterialKey]*C.x5_canvas_material
	report       *LightReport
}

func (l *preparedLight) close() {
	if l == nil {
		return
	}
	for _, m := range l.materials {
		C.x5_canvas_material_drop(m)
	}
	if l.depth != nil {
		C.x5_texture_drop(l.depth)
	}
	if l.texture != nil {
		C.x5_texture_drop(l.texture)
	}
}

const landLightShader = `shader_type canvas_item;
render_mode unshaded;
uniform sampler2D source_light : filter_linear, repeat_disable;
uniform sampler2D source_grid : filter_linear_mipmap, repeat_disable;
uniform sampler2D source_detail : filter_linear_mipmap, repeat_enable;
varying highp vec2 light_uv;
varying highp vec2 detail_uv;
varying highp float visibility;
void vertex(){
 light_uv = VERTEX * vec2(%.9e,%.9e) + vec2(%.9e,%.9e);
 detail_uv = (VERTEX + vec2(0.5)) * vec2(%.9e,%.9e);
 visibility = COLOR.r;
}
void fragment(){
 vec4 base=texture(%s,UV);
 %s
 %s
 %s
 COLOR=vec4(base.rgb * visibility,base.a);
}`

func (w *Window) prepareTerrainLight(world *terrain.Surface) (*preparedLight, error) {
	grid, path := world.LightingSource()
	scale := world.DetailScale()
	if old := w.textures.light; old != nil && old.grid == grid && old.scale == scale {
		return old, nil
	}
	out := &preparedLight{grid: grid, scale: scale, materials: make(map[terrainMaterialKey]*C.x5_canvas_material)}
	if grid != nil {
		if path == "" {
			return nil, errors.New("missing active LIGHTING_SUNLIGHT art path")
		}
		sun, err := nap.StaticLights(w.textures.catalog, path)
		if err != nil {
			return nil, err
		}
		out.sun = sun
		lm, err := grid.ClassicLightmap(sun)
		if err != nil {
			return nil, err
		}
		if lm.Width > math.MaxInt32 || lm.Height > math.MaxInt32 {
			return nil, errors.New("lightmap exceeds native image dimensions")
		}
		var f C.x5_win_error
		out.texture = C.x5_texture_dds(w.native, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(lm.Pixels))), C.size_t(len(lm.Pixels)), C.uint32_t(lm.Width), C.uint32_t(lm.Height), 5, 0, &f)
		if out.texture == nil {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		out.affine = lm.CanvasXY
		out.report = &LightReport{Source: sun.AssetRef, Width: lm.Width, Height: lm.Height, SHA256: fmt.Sprintf("%x", sha256.Sum256(lm.Pixels))}
	}
	w.textures.light.close()
	w.textures.light = out
	return out, nil
}

func (p *preparedLight) bind(w *Window, draw *C.x5_canvas_world, key terrainMaterialKey) error {
	var f C.x5_win_error
	if mat := p.materials[key]; mat != nil {
		if C.x5_canvas_use_material(draw, mat, &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}
		return nil
	}
	var detail, lighting, alpha string
	var d, grid cachedTexture
	sampler := "TEXTURE"
	if key.grid != "" {
		var err error
		grid, err = w.loadTexture(key.grid)
		if err != nil {
			return fmt.Errorf("terrain grid %s: %w", key.grid, err)
		}
		sampler = "source_grid"
	}
	if key.detail != "" {
		if p.scale == [2]float32{} {
			return errors.New("terrain detail needs the active SDK cell layout")
		}
		loaded, e := w.loadTexture(key.detail)
		if e != nil {
			return fmt.Errorf("terrain detail %s: %w", key.detail, e)
		}
		d = loaded
		detail = "base.rgb += texture(source_detail,detail_uv).rgb - vec3(0.5);"
	}
	if p.texture != nil {
		lighting = "base.rgb += texture(source_light,light_uv).rgb - vec3(0.5);"
	}
	if key.alpha {
		alpha = "base.a = mix(1.0, base.a,visibility);"
	}
	a := p.affine
	code := fmt.Sprintf(landLightShader, a[0], a[1], a[2], a[3], p.scale[0], p.scale[1], sampler, detail, lighting, alpha)
	levels := key.levels
	if key.grid != "" {
		levels = grid.terrainLevels
	}
	code, err := terrainMipProgram(code, sampler, levels, "UV")
	if err != nil {
		return err
	}
	code, err = terrainMipProgram(code, "source_detail", d.terrainLevels, "detail_uv")
	if err != nil {
		return err
	}
	if e := w.bindShader(draw, code); e != nil {
		return e
	}
	if e := bindCanvasTexture(draw, "source_grid", grid.ref); e != nil {
		return e
	}
	if e := bindCanvasTexture(draw, "source_light", p.texture); e != nil {
		return e
	}
	if e := bindCanvasTexture(draw, "source_detail", d.ref); e != nil {
		return e
	}
	mat := C.x5_canvas_retain_material(draw, &f)
	if mat == nil {
		return errors.New(C.GoString(&f.text[0]))
	}
	p.materials[key] = mat
	return nil
}

func bindCanvasTexture(draw *C.x5_canvas_world, name string, t *C.x5_texture) error {
	var f C.x5_win_error
	if t == nil {
		return nil
	}
	key := C.CString(name)
	defer C.free(unsafe.Pointer(key))
	if C.x5_canvas_texture_uniform(draw, key, t, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}
