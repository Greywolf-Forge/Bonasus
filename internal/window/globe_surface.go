//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "surface.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"math"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type globeBase struct {
	source     *terrain.Surface
	pending    *MinimapCapture
	texture    *C.x5_texture
	projection *presentation.GlobeProjection
}

func (b *globeBase) close() error {
	if b.texture != nil {
		C.x5_texture_drop(b.texture)
	}
	err := b.pending.Close()
	*b = globeBase{}
	return err
}

func (t *globeTint) prepare(l *Land, surface *nap.GlobeSurface) error {
	b := &t.base
	if !b.source.SameGlobeBase(l.source) {
		if e := t.flat(); e != nil {
			return e
		}
		if err := b.close(); err != nil {
			return err
		}
		size := image.Pt(int(surface.TextureWidth), int(surface.TextureHeight))
		v, e := l.window.DrawMinimap(l.source.ForGlobeBase(), size, nil, nil)
		if e != nil {
			return fmt.Errorf("globe landscape: %w", e)
		}
		b.source, b.pending = l.source, v
		return nil
	}
	b.source = l.source
	if b.pending != nil {
		img, e := b.pending.Read()
		if e != nil {
			return fmt.Errorf("globe capture: %w", e)
		}
		if img == nil {
			return nil
		}
		b.texture, e = newPlotMask(l.window, img.Rect.Size(), img.Pix)
		if e != nil {
			return e
		}
		if e = b.pending.Close(); e != nil {
			return e
		}
		b.pending = nil
	}
	return nil
}

func (t *globeTint) clearShape() error {
	var f C.x5_win_error
	if C.x5_canvas_clear(t.draw, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	t.base.projection = nil
	t.frame = presentation.WorldFrame{}
	t.grid = nil
	return nil
}

func (t *globeTint) batch(pass int, tex *C.x5_texture, mesh *presentation.GlobeTriangles) error {
	return t.batchWithSampler(pass, 0, tex, mesh)
}

func (t *globeTint) batchWithSampler(pass, sampler int, tex *C.x5_texture, mesh *presentation.GlobeTriangles) error {
	if len(mesh.Indices) == 0 {
		return nil
	}
	var peak float32
	for _, p := range mesh.Vertices {
		peak = max(peak, p.InverseZ)
	}
	if !(peak > 0) {
		return errors.New("empty depth range on globe")
	}
	v := make([]C.x5_world_vertex, len(mesh.Vertices))
	colors := make([][4]C.float, len(v))
	for i, p := range mesh.Vertices {
		if p.InverseZ == 0 {
			continue
		}
		w := float32(math.Round(float64(p.InverseZ/peak) * 65535))
		hi, lo := int(w)>>8, int(w)&255
		packed := [4]C.float{C.float(pass) / 8, 0, C.float(lo) / 255, C.float(hi) / 255}
		z := w / 65535
		if pass == 1 {
			packed[1] = C.float(sampler) / 255
		} else if pass == 2 {
			packed[1], packed[2] = C.float(p.FogU), C.float(p.FogV)
			z = 1
			packed[3] = C.float(p.Cosine)
		} else {
			packed[1] = C.float(p.Cosine * z)
		}
		colors[i] = packed
		v[i] = C.x5_world_vertex{C.float(p.X), C.float(p.Y), C.float(p.U * z), C.float(p.V * z), 1}
	}
	var f C.x5_win_error
	if C.x5_canvas_colored_batch(t.draw, tex, &v[0], &colors[0][0], C.size_t(len(v)), (*C.int32_t)(unsafe.Pointer(&mesh.Indices[0])), C.size_t(len(mesh.Indices)), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}

func (t *globeTint) flat() error {
	if t.base.projection == nil {
		return nil
	}
	if e := t.clearShape(); e != nil {
		return e
	}
	return canvasNumber(t.draw, "curved_view", 0)
}

func (t *globeTint) projectGlobe(l *Land, surface *nap.GlobeSurface) (bool, error) {
	if surface == nil || surface.Curvature == 0 {
		return false, t.flat()
	}
	if e := t.prepare(l, surface); e != nil {
		return false, e
	}
	if t.base.texture == nil {
		return false, nil
	}
	f := *l.mapped.frame
	if v := t.base.projection; v != nil && v.Frame == f && v.Pose.Surface == surface {
		return true, nil
	}
	v, e := presentation.ProjectGlobe(surface, f)
	if e != nil {
		return false, e
	}
	if e = t.clearShape(); e != nil {
		return false, e
	}
	if e = canvasNumber(t.draw, "curved_view", 1); e != nil {
		return false, e
	}
	if e = bindCanvasTexture(t.draw, "land_capture", t.base.texture); e != nil {
		return false, e
	}
	x, y := float32(f.Width), float32(f.Height)
	clear := presentation.GlobeTriangles{Vertices: []presentation.GlobeCorner{{InverseZ: 1}, {X: x, InverseZ: 1}, {X: x, Y: y, InverseZ: 1}, {Y: y, InverseZ: 1}}, Indices: []int32{0, 1, 2, 0, 2, 3}}
	if e = t.batch(0, nil, &clear); e != nil {
		return false, e
	}
	pool, e := l.window.SharedGeometryResidency()
	if e != nil {
		return false, e
	}
	for i, night := range surface.Night {
		tex, err := pool.currentSourceTextureLease(night.Texture)
		if err != nil {
			return false, err
		}
		sampler := t.mips.nightIndex(tex, night.Filter, night.Clamp)
		if sampler == 0 && len(tex.extra) > 0 {
			return false, errors.New("globe night mesh lost its authored texture levels")
		}
		if e = t.batchWithSampler(1, sampler, tex.native, &v.Night[i]); e != nil {
			return false, e
		}
	}
	for i, cap := range surface.Caps {
		tex, err := pool.currentSourceTextureLease(cap.Texture)
		if err != nil {
			return false, err
		}
		if e = t.batch(2, tex.native, &v.Caps[i]); e != nil {
			return false, e
		}
	}
	if e = t.batch(3, nil, &v.Land); e != nil {
		return false, e
	}
	if e = t.batch(4, nil, &v.Sky); e != nil {
		return false, e
	}
	t.base.projection = v
	return true, nil
}
