//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"unsafe"
)

type waveMotion struct {
	material nodeRef
	tracks   [2]nap.TextureTrack
}

func (l *Land) buildWave(a terrain.TileInstance, t *tileFigure, fw, fh int) (ret *tileFigure, err error) {
	model := l.window.tileSource(a)
	if model.issue != "" {
		t.issue = model.issue
		return t, nil
	}
	m := model.model
	t.asset = m.AssetRef
	f := &t.figure
	origin, size := t.grid.VertexOrigin(a.At)
	f.src = UnitFigure{Point: origin, PlotSize: size, Scale: 1, Yaw: -float32(a.Model.Rotation) * float32(math.Pi*.5)}
	f.parts = make([]spatialPart, len(m.Shapes))
	t.phase = a.Phase
	defer func() {
		if err != nil || t.issue != "" {
			f.release(l.window, true)
			t.shaders, t.triangles = 0, 0
			t.textures = nil
			t.waves = nil
		}
	}()
	for i := range m.Shapes {
		s := &m.Shapes[i]
		if s.Hidden || len(s.Data.TriangleIndices) == 0 {
			continue
		}
		if s.Shader != "Wave_Shader" || s.Texturing == nil || s.Texturing.ApplyMode != 2 || len(s.TextureFiles) <= 6 || len(s.Data.VertexColors) != len(s.Positions) || s.Alpha == nil || s.Alpha.Flags&0x1fff != 0x12ed {
			t.issue = "unbound coastal wave material"
			return t, nil
		}
		motion := waveMotion{}
		seen := [2]bool{}
		for _, c := range m.Tracks[s.Object] {
			j := 0
			if c.Slot == 6 {
				j = 1
			} else if c.Slot != 0 {
				t.issue = fmt.Sprintf("unbound wave texture slot %d", c.Slot)
				return t, nil
			}
			if seen[j] {
				t.issue = "duplicate wave texture controller"
				return t, nil
			}
			seen[j] = true
			motion.tracks[j] = c
		}
		if !seen[0] || !seen[1] {
			t.issue = "missing base or decal wave controller"
			return t, nil
		}
		var textures [2]cachedTexture
		var transforms [2]string
		for j, k := range []int{0, 6} {
			if s.TextureFiles[k] == "" {
				t.issue = "missing authored wave texture"
				return t, nil
			}
			tx, e := l.window.loadModelTexture(a.Model.Path, s.TextureFiles[k])
			if e != nil {
				t.issue = e.Error()
				return t, nil
			}
			if len(tx.levels) != 0 {
				t.issue = "partial wave source mip chain"
				return t, nil
			}
			textures[j] = tx
			tr, e := textureUV([2]string{"base_uv", "crest_uv"}[j], [2]string{"albedo_tex", "crest_tex"}[j], s.Texturing.Textures[k])
			if e != nil {
				t.issue = e.Error()
				return t, nil
			}
			transforms[j] = tr
		}
		p := &f.parts[i]
		p.points = make([][3]float32, len(s.Positions))
		p.auxUV = make([][2]float32, len(s.Positions))
		for j, v := range s.Positions {
			p.points[j] = [3]float32{v.X, v.Z, -v.Y}
			p.auxUV[j][0] = s.Data.VertexColors[j].W
		}
		code := "shader_type spatial;render_mode unshaded,cull_disabled,blend_mix,depth_draw_never;uniform sampler2D albedo_tex:source_color,filter_linear_mipmap,repeat_enable;uniform sampler2D crest_tex:source_color,filter_linear_mipmap,repeat_enable;uniform vec2 offsets;" + transforms[0] + transforms[1] + fmt.Sprintf("void fragment(){vec4 d=texture(crest_tex,crest_uv(UV,offsets.y));vec4 c=mix(texture(albedo_tex,base_uv(UV,offsets.x)),d,d.a);float a=c.a*UV2.x;if(a<=%s)discard;ALBEDO=c.rgb;ALPHA=a;}", shaderFloat(float32(s.Alpha.Threshold)/255))
		if e := l.createSpatialPart(s, p, textures[0], tileShader(code, fw, fh, false), 0); e != nil {
			return nil, e
		}
		var fail C.x5_win_error
		name := C.CString("crest_tex")
		ok := C.x5_spatial_texture(p.mesh, textures[1].ref, name, &fail)
		C.free(unsafe.Pointer(name))
		if ok == 0 {
			return nil, errors.New(C.GoString(&fail.text[0]))
		}
		motion.material = p.material
		t.waves = append(t.waves, motion)
		t.textures = append(t.textures, textures[0].info, textures[1].info)
		t.shaders++
		t.triangles += len(s.Data.TriangleIndices) / 3
	}
	if err = l.placeFigure(f); err != nil {
		return nil, err
	}
	return t, l.applyWave(t)
}

type animatedTile struct {
	regions image.Rectangle
	tile    *tileFigure
}

func tileAnimationRegions(a terrain.TileInstance, grid image.Point) image.Rectangle {
	at := image.Pt(a.At.X, a.At.Y)
	if a.Family != terrain.PlotTile {
		at.Y = grid.Y - at.Y
	}
	return regionKeys(image.Rectangle{Min: at.Sub(image.Pt(1, 1)), Max: at.Add(image.Pt(2, 2))})
}

func (l *Land) animateTileArt(delta float32) error {
	if !(delta >= 0 && delta <= math.MaxFloat32) {
		return errors.New("invalid tile animation interval")
	}
	u := l.units
	if u == nil {
		return nil
	}
	if !u.animatedTilesKnown {
		u.animatedTiles = u.animatedTiles[:0]
		for a, tile := range u.tiles {
			if len(tile.waves) != 0 || tile.motion != nil {
				regions := tileAnimationRegions(a, tile.grid.PlotGrid())
				u.animatedTiles = append(u.animatedTiles, animatedTile{regions, tile})
			}
		}
		u.animatedTilesKnown = true
	}
	all := l.capture != nil || l.mapped == nil || len(l.mapped.areas) == 0 || len(l.window.plotViews) != 0
	for _, w := range u.animatedTiles {
		if !all && !slices.ContainsFunc(l.mapped.areas, func(a groundImageArea) bool { return a.keys.Overlaps(w.regions) }) {
			continue
		}
		if w.tile.motion != nil {
			if err := l.advanceTilePose(w.tile, delta); err != nil {
				return err
			}
			continue
		}
		if err := l.applyWave(w.tile); err != nil {
			return err
		}
	}
	return nil
}

func (l *Land) applyWave(t *tileFigure) error {
	s := scene{w: l.window}
	for i := range t.waves {
		v := &t.waves[i]
		s.set(v.material, "set_shader_parameter", "offsets", vec2{v.tracks[0].OffsetU(l.units.elapsed, t.phase), v.tracks[1].OffsetU(l.units.elapsed, t.phase)})
	}
	return s.err
}
