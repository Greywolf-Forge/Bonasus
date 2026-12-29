//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "surface.h"
*/
import "C"

import (
	_ "embed"
	"errors"
	"image"
	"math"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

//go:embed globe_tint.gdshader
var globeTintShader string

type globeTint struct {
	base globeBase
	projectedLayer
	source *presentation.PlotIndicators
	fog    *presentation.Visibility
	layers globeLayerState
	mips   globeMipSet
}

func (l *Land) clearGlobeTint() error {
	t := l.globeTint
	l.globeTint = nil
	if t == nil {
		return nil
	}
	return errors.Join(t.release(), t.base.close())
}

func globePixels(v *presentation.Visibility, colors [][4]float32) (image.Point, []byte, error) {
	grid := v.Size()
	count := grid.X * grid.Y
	if count <= 0 || len(colors) == 0 || len(colors)%count != 0 {
		return image.Point{}, nil, errors.New("globe colours do not match visibility grid")
	}
	n := len(colors) / count
	if n > math.MaxInt32/max(grid.X, grid.Y) || len(colors) > math.MaxInt/4/n {
		return image.Point{}, nil, errors.New("globe layer exceeds texture representation")
	}
	dim := grid.Mul(n)
	data := make([]byte, len(colors)*4*n)
	for plot := 0; plot < count; plot++ {
		x, y := plot%grid.X, plot/grid.X
		if state, _ := v.AtPlot(x, y); state == 0 {
			continue
		}
		for i, col := range colors[plot*n : (plot+1)*n] {
			for j := 0; j < n; j++ {
				off := 4 * (((grid.Y-1-y)*n+j)*dim.X + x*n + (i+j)%n)
				for k, c := range col {
					data[off+k] = byte(min(max(c, 0), 1) * 255)
				}
			}
		}
	}
	return dim, data, nil
}

func (l *Land) beginGlobeLayers() error {
	t := &globeTint{}
	t.parent = l.units.container
	var f C.x5_win_error
	t.draw = C.x5_canvas_begin(l.window.native, unsafe.Pointer(t.parent), &f)
	if t.draw == nil {
		return errors.New(C.GoString(&f.text[0]))
	}
	l.globeTint = t
	if e := l.window.bindShader(t.draw, globeTintShader); e != nil {
		return errors.Join(e, l.clearGlobeTint())
	}
	return nil
}

func (l *Land) applyGlobeTint(publication *presentation.UnitFramePublication, pending bool) error {
	if l.capture != nil || l.source == nil || l.source.IsCaptureFog() || l.mapped == nil || l.mapped.frame == nil || l.units == nil {
		return l.clearGlobeTint()
	}
	if l.globeTint != nil && l.globeTint.parent != l.units.container {
		if e := l.clearGlobeTint(); e != nil {
			return e
		}
	}
	src := l.units.indicatorSource
	globe := publication.Detail.DrawsGlobe()
	tint := globe && src != nil && len(src.Colors) > 0
	visible := globe && (tint || publication.Clouds != nil)
	if !visible {
		if t := l.globeTint; t != nil && t.base.source != nil {
			if e := t.flat(); e != nil {
				return e
			}
			if e := t.base.close(); e != nil {
				return e
			}
		}
		if t := l.globeTint; t != nil && t.frame.Width != 0 {
			var f C.x5_win_error
			if C.x5_canvas_clear(t.draw, &f) == 0 {
				return errors.Join(errors.New(C.GoString(&f.text[0])), l.clearGlobeTint())
			}
			t.frame = presentation.WorldFrame{}
			t.grid = nil
		}
		if !pending {
			return nil
		}
	}
	if l.globeTint == nil {
		if err := l.beginGlobeLayers(); err != nil {
			return err
		}
	}
	t := l.globeTint
	if !visible {
		return nil
	}
	v := l.source.Fog()
	grid, _ := l.source.LightingSource()
	if grid == nil || v == nil || grid.PlotGrid() != v.Size() {
		return errors.New("globe visibility does not match applied WORLD")
	}
	if tint && (src != t.source || v != t.fog) {
		size, pixels, e := globePixels(v, src.Colors)
		if e == nil {
			e = t.upload(l.window, size, pixels, "layer_colors")
		}
		if e != nil {
			return errors.Join(e, l.clearGlobeTint())
		}
		t.source, t.fog = src, v
	}
	wx, wy := v.Wrapping()
	next := globeLayerState{size: v.Size(), wrapX: wx, wrapY: wy}
	if tint {
		next.samples = len(src.Colors) / (next.size.X * next.size.Y)
	}
	var mips globeMipSet
	if c := publication.Clouds; c != nil {
		if err := next.clouds(l, c, grid.PlotSize(), &mips); err != nil {
			return errors.Join(err, l.clearGlobeTint())
		}
	}
	if err := t.bindMips(l.window, mips); err != nil {
		return errors.Join(err, l.clearGlobeTint())
	}
	if e := t.bindLayers(next); e != nil {
		return errors.Join(e, l.clearGlobeTint())
	}
	var shape *nap.GlobeSurface
	if c := publication.Clouds; c != nil {
		shape = c.Surface
	}
	drawn, e := t.projectGlobe(l, shape)
	if e != nil {
		return errors.Join(e, l.clearGlobeTint())
	}
	if drawn {
		return nil
	}
	if e := t.project(*l.mapped.frame, grid); e != nil {
		return errors.Join(e, l.clearGlobeTint())
	}
	return nil
}

type globeLayerState struct {
	light                              nap.GlobeLight
	size                               image.Point
	wrapX, wrapY                       bool
	samples                            int
	sky, shadow, fog                   *C.x5_texture
	width, height, skyHeight, landBias float32
	skyAlpha, landAlpha                float32
	uv, fogUV                          nap.NIFMatrix3Raw
}

func (s *globeLayerState) clouds(l *Land, c *nap.GlobeClouds, plot float32, mips *globeMipSet) error {
	if !(plot > 0 && c.Width > 0 && c.Height > 0) {
		return errors.New("invalid globe sky extent")
	}
	pool, e := l.window.SharedGeometryResidency()
	if e != nil {
		return e
	}
	sky, e := pool.currentSourceTextureLease(c.Sky)
	if e != nil {
		return e
	}
	shadow, e := pool.currentSourceTextureLease(c.Shadow)
	if e != nil {
		return e
	}
	s.sky, s.shadow = sky.native, shadow.native
	if e = mips.collect(pool, sky, c.Surface); e != nil {
		return e
	}
	state, e := l.prepareMapFog(l.source)
	if e != nil {
		return e
	}
	if state.native == nil {
		return errors.New("globe sky needs a live fog map")
	}
	s.fog = state.native
	s.width, s.height = c.Width/plot, c.Height/plot
	s.skyHeight, s.landBias = c.SkyHeight/plot, c.LandBias/plot
	s.skyAlpha, s.landAlpha = c.SkyAlpha, c.LandAlpha
	s.light = c.Light
	s.uv, s.fogUV = c.UV, c.FogUV
	return nil
}

func (t *globeTint) bindLayers(next globeLayerState) error {
	old := t.layers
	if old == next {
		return nil
	}
	for _, binding := range [...]struct {
		name          string
		before, after *C.x5_texture
	}{
		{"cloud_base", old.sky, next.sky},
		{"cloud_decal", old.shadow, next.shadow},
		{"map_fog", old.fog, next.fog},
	} {
		if binding.after != nil && binding.after != binding.before {
			if e := bindCanvasTexture(t.draw, binding.name, binding.after); e != nil {
				return e
			}
		}
	}
	for _, u := range [...]struct {
		name          string
		before, after float32
	}{
		{"world_cols", float32(old.size.X), float32(next.size.X)},
		{"world_rows", float32(old.size.Y), float32(next.size.Y)},
		{"samples_per_plot", float32(old.samples), float32(next.samples)},
		{"sky_width", old.width, next.width}, {"sky_length", old.height, next.height},
		{"sky_height", old.skyHeight, next.skyHeight}, {"land_bias", old.landBias, next.landBias},
		{"globe_ar", old.light.Ambient.X, next.light.Ambient.X},
		{"globe_ag", old.light.Ambient.Y, next.light.Ambient.Y},
		{"globe_ab", old.light.Ambient.Z, next.light.Ambient.Z},
		{"globe_dr", old.light.Diffuse.X, next.light.Diffuse.X},
		{"globe_dg", old.light.Diffuse.Y, next.light.Diffuse.Y},
		{"globe_db", old.light.Diffuse.Z, next.light.Diffuse.Z},
		{"sky_alpha", old.skyAlpha, next.skyAlpha}, {"decal_alpha", old.landAlpha, next.landAlpha},
	} {
		if u.before != u.after {
			if e := canvasNumber(t.draw, u.name, float64(u.after)); e != nil {
				return e
			}
		}
	}
	for _, rows := range [...]struct {
		names         [6]string
		before, after nap.NIFMatrix3Raw
	}{
		{[6]string{"base_00", "base_01", "base_02", "base_10", "base_11", "base_12"}, old.uv, next.uv},
		{[6]string{"fog_00", "fog_01", "fog_02", "fog_10", "fog_11", "fog_12"}, old.fogUV, next.fogUV},
	} {
		for i, name := range rows.names {
			if rows.before[i] != rows.after[i] {
				if e := canvasNumber(t.draw, name, float64(rows.after[i])); e != nil {
					return e
				}
			}
		}
	}
	if old.wrapX != next.wrapX || old.wrapY != next.wrapY {
		if e := t.setWrap(next.wrapX, next.wrapY); e != nil {
			return e
		}
	}
	t.layers = next
	return nil
}
