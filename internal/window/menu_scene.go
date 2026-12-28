//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"
	"unsafe"

	"bonasusx5/internal/nap"
)

type menuBackdrop struct {
	picker                  bool
	frozen                  bool
	source                  *nap.MenuScene
	play                    *nap.InlinePlayback
	clock                   nap.InlineTimeCache
	root, container, camera nodeRef
	meshes                  spatialFigure
	passes                  []menuPass
	started                 time.Time
	view                    nap.MovieView
	viewport                [4]float32
	order, rank             []int
	depth                   []float64
}

func (w *Window) OpenMenuScene(path string) (err error) {
	if err = w.check(); err != nil {
		return err
	}
	if w.textures.catalog == nil {
		return errors.New("menu scene requires an active VFS")
	}
	source, e := nap.LoadMenuScene(w.textures.catalog, path)
	if e != nil {
		return e
	}
	var parent unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_scene_parent(w.native, &parent, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	m := &menuBackdrop{source: source, play: source.Channels.Instance()}
	if err = m.mount(w, nodeRef(parent), path); err != nil {
		return err
	}
	w.CloseMenuScene()
	w.menuScene = m
	return nil
}

func (m *menuBackdrop) mount(w *Window, parent nodeRef, path string) (err error) {
	m.started = time.Now()
	source := m.source
	for _, sh := range m.play.Pose.Shapes {
		if len(sh.Data.Normals) != 0 {
			m.play.Pose.EnableRigidNormals(1)
			break
		}
	}
	if e := m.play.Sample(0, &m.clock); e != nil {
		return e
	}
	if e := m.play.Apply(); e != nil {
		return e
	}
	defer func() {
		if err != nil {
			m.release(w)
		}
	}()
	s := scene{w: w}
	m.root = s.add(parent, "ColorRect")
	s.set(parent, "move_child", m.root, 0)
	s.set(m.root, "set_mouse_filter", 2)
	s.set(m.root, "set_color", rgba{0, 0, 0, 1})
	s.set(m.root, "set_anchors_and_offsets_preset", 15)
	m.container = s.add(m.root, "SubViewportContainer")
	s.set(m.container, "set_mouse_filter", 2)
	s.set(m.container, "set_stretch", true)
	s.set(m.container, "set_anchors_and_offsets_preset", 15)
	vp := s.add(m.container, "SubViewport")
	s.set(vp, "set_use_own_world_3d", true)
	s.set(vp, "set_transparent_background", false)
	s.set(vp, "set_update_mode", 4)
	m.camera = s.add(vp, "Camera3D")
	s.set(m.camera, "make_current")
	if s.err != nil {
		return s.err
	}
	shapes := m.play.Pose.Shapes
	m.meshes.parts = make([]spatialPart, len(shapes))
	m.passes = make([]menuPass, len(shapes))
	m.order = make([]int, len(shapes))
	m.rank = make([]int, len(shapes))
	m.depth = make([]float64, len(shapes))
	for i := range shapes {
		sh := &shapes[i]
		pass := &m.passes[i]
		mirror, e := source.Reflection(m.play.Pose, i)
		if e != nil {
			return e
		}
		code, e := pass.program(sh, source.Lights[i], mirror)
		slot := pass.base
		if e != nil {
			return e
		}
		var tex cachedTexture
		if slot >= 0 {
			tex, e = w.loadModelTexture(path, sh.TextureFiles[slot])
			if e != nil {
				return e
			}
		}
		extra := make([]cachedTexture, len(pass.layers))
		for j, l := range pass.layers {
			extra[j], e = w.loadModelTexture(path, sh.TextureFiles[l.slot])
			if e != nil {
				return e
			}
			d := sh.Texturing.Textures[l.slot]
			code = spatialMips(code, extra[j], int(d.Filter), l.sampler, l.sampler, spatialSamplerWrap(d.Clamp))
		}
		var environment cachedTexture
		if mirror != nil {
			if environment, e = w.loadModelTexture(path, mirror.File); e != nil {
				return e
			}
			code = spatialMips(code, environment, int(mirror.Filter), "reflection_tex", "reflection_tex", spatialSamplerWrap(mirror.Clamp))
		}
		p := &m.meshes.parts[i]
		if pass.lit || mirror != nil {
			p.normalSource = nifStream(sh.Normals)
		}
		if pass.vertexDiffuse {
			p.colors = make([][4]byte, len(sh.Data.VertexColors))
			for j, c := range sh.Data.VertexColors {
				p.colors[j] = packedCityColor(c)
			}
		}
		if set := pass.second; set != nil {
			if int(*set) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[*set]) != len(sh.Positions) {
				return fmt.Errorf("menu shape %s lacks UV set %d", sh.Name, *set)
			}
			p.auxUVSet, p.auxUV = set, make([][2]float32, len(sh.Positions))
			for j, uv := range sh.Data.UVSets[*set] {
				p.auxUV[j] = [2]float32{uv.X, uv.Y}
			}
		}
		p.points = make([][3]float32, len(sh.Positions))
		flagPositions(p, sh)
		if e = w.createSpatialPartUnder(vp, sh, p, tex, code, slot); e != nil {
			return e
		}
		for j, l := range pass.layers {
			if e = bindSpatialTexture(p, l.sampler, extra[j]); e != nil {
				return e
			}
		}
		if mirror != nil {
			if e = bindSpatialTexture(p, "reflection_tex", environment); e != nil {
				return e
			}
		}
		s.set(p.node, "set_sorting_use_aabb_center", false)
		m.order[i], m.rank[i] = i, -1
	}
	if s.err != nil {
		return s.err
	}
	return m.advance(w, m.started)
}

func (w *Window) FreezeMenuScene() {
	if w.menuScene != nil {
		w.menuScene.frozen = true
	}
}
func (w *Window) CloseMenuScene() {
	m := w.menuScene
	if m == nil {
		return
	}
	w.menuScene = nil
	m.release(w)
}
func (m *menuBackdrop) release(w *Window) {
	m.meshes.release(w, false)
	if m.root != nil {
		C.x5_scene_destroy(w.native, unsafe.Pointer(m.root))
	}
}
func (m *menuBackdrop) advance(w *Window, now time.Time) error {
	if e := m.play.Sample(float32(now.Sub(m.started).Seconds()), &m.clock); e != nil {
		return e
	}
	if e := m.play.Apply(); e != nil {
		return e
	}
	s := scene{w: w}
	bounds := s.observedRect(m.root)
	if s.err != nil {
		return s.err
	}
	if bounds[2] < 1 || bounds[3] < 1 {
		return nil
	}
	width, height := int32(bounds[2]), int32(bounds[3])
	if m.picker {
		width, height = pickerProjectionWidth, pickerFrameHeight
	}
	v, vp, e := m.source.View(m.play.Pose, width, height)
	if e != nil {
		return e
	}
	if m.picker {
		pw, ph := w.worldPreviewSize()
		vp = worldPickerFrame(int32(bounds[2]), int32(bounds[3]), pw, ph)
	}
	if v != m.view || vp != m.viewport {
		if vp != m.viewport {
			for i, a := range [4]float32{vp[0], 1 - vp[2], vp[1], 1 - vp[3]} {
				s.set(m.container, "set_anchor", i, float64(a), true)
			}
		}
		pos, dir, up := movieVector(v.Origin), movieVector(v.Forward), movieVector(v.Up)
		s.set(m.camera, "look_at_from_position", pos, vec3{pos.X + dir.X, pos.Y + dir.Y, pos.Z + dir.Z}, up)
		s.set(m.camera, "set_perspective", float64(v.VerticalFOV), float64(v.Near), float64(v.Far))
		m.view, m.viewport = v, vp
	}
	shapes := m.play.Pose.Shapes
	for i := range shapes {
		sh := &shapes[i]
		p := &m.meshes.parts[i]
		if p.visible == sh.Hidden {
			p.visible = !sh.Hidden
			s.set(p.node, "set_visible", p.visible)
		}
		mirror, e := m.source.Reflection(m.play.Pose, i)
		if e != nil {
			return e
		}
		if e = m.passes[i].apply(&s, p, sh, mirror); e != nil {
			return e
		}
		if p.alpha != sh.Material.Alpha {
			p.alpha = sh.Material.Alpha
			s.set(p.material, "set_shader_parameter", "opacity", float64(p.alpha))
		}
		moved := false
		for j, v := range sh.Positions {
			next := [3]float32{v.X, v.Z, -v.Y}
			if p.points[j] != next {
				p.points[j] = next
				moved = true
			}
		}
		for j := range p.normalSource {
			n := sh.Normals[j]
			if next := [3]float32{n.X, n.Y, n.Z}; p.normalSource[j] != next {
				p.normalSource[j] = next
				moved = true
			}
		}
		if moved {
			if e := uploadSpatialDeformed(p, sh, m.passes[i].base); e != nil {
				return e
			}
		}
		m.depth[i] = m.source.BoundDepth(m.play.Pose, i)
	}
	m.sortShapes(shapes)
	for rank, i := range m.order {
		if m.rank[i] != rank {
			p := &m.meshes.parts[i]
			s.set(p.material, "set_render_priority", min(rank-128, 127))
			if rank >= 255 {
				s.set(p.node, "set_sorting_offset", -float64(rank))
			}
			m.rank[i] = rank
		}
	}
	return s.err
}

func (m *menuBackdrop) sortShapes(shapes []nap.RestShape) {
	slices.SortStableFunc(m.order, func(i, j int) int {
		bi := deferredWorldAlpha(shapes[i].Alpha, true)
		bj := deferredWorldAlpha(shapes[j].Alpha, true)
		if bi != bj {
			if bi {
				return 1
			}
			return -1
		}
		if bi {
			if d := cmp.Compare(m.depth[j], m.depth[i]); d != 0 {
				return d
			}
		}
		return cmp.Compare(i, j)
	})
}
