//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/presentation"
)

type plotViewport struct {
	land                 *Land
	sourceDisplayDomain  bool
	sourceDisplayProfile sourceDisplayTargetProfile
	patches              []image.Point
	key                  movieKey
	port                 nodeRef
	refs                 int
	report               PlotReport
}

func (v *plotViewport) releaseGround() {
	if v.land == nil {
		return
	}
	for _, key := range v.patches {
		patch := v.land.plotGround[key]
		if patch == nil {
			continue
		}
		patch.refs--
		if patch.refs == 0 {
			patch.ground.release(v.land.window, true)
			delete(v.land.plotGround, key)
		}
	}
	v.land = nil
	v.patches = nil
}

func (v *plotViewport) release(w *Window) {
	v.refs--
	if v.refs == 0 {
		delete(w.plotViews, v.key)
		v.releaseGround()
		C.x5_scene_destroy(w.native, unsafe.Pointer(v.port))
	}
}

func (s *scene) copyProperty(source nodeRef, getter string, dest nodeRef, setter string) {
	if s.err != nil {
		return
	}
	get, set := C.CString(getter), C.CString(setter)
	defer C.free(unsafe.Pointer(get))
	defer C.free(unsafe.Pointer(set))
	var e C.x5_win_error
	if C.x5_scene_copy_property(s.w.native, unsafe.Pointer(source), get, unsafe.Pointer(dest), set, &e) == 0 {
		s.err = fmt.Errorf("%s to %s: %s", getter, setter, C.GoString(&e.text[0]))
	}
}

func (s *scene) plotGraphic(parent nodeRef, scr gfc.Screen, v gfc.ScreenWidget, report *SceneReport) (nodeRef, error) {
	root := s.add(parent, "Control")
	s.set(root, "set_mouse_filter", 2)
	if v.Hidden || v.Rect.Width == 0 || v.Rect.Height == 0 {
		return root, s.err
	}
	if v.Plot == nil || s.w.mappedLand == nil {
		return root, errors.New("plot graphic lacks its mapped world")
	}
	key := movieKey{scr.Handle(), scr.Activation(), v.Allocation()}
	view := s.w.plotViews[key]
	if view == nil {
		cfg, e := plotLens(v.Name, v.Rect, *v.Plot)
		if e != nil {
			return root, e
		}
		land := s.w.mappedLand
		relief, _ := land.source.LightingSource()
		if relief == nil || land.report.HeightSource == nil {
			return root, errors.New("plot camera needs the landscape relief")
		}
		if e = land.unitViewport(land.viewport[0], land.viewport[1]); e != nil {
			return root, e
		}
		h := land.report.HeightSource
		scale := relief.PlotSize()
		grid := land.source.Fog().Size()
		lowest, highest := relief.CaptureHeightRange()
		frame := cfg.frame()
		area := frame.TerrainAnchors(grid, float64(scale), float64(lowest), float64(highest))
		for _, a := range land.units.fxCities {
			if image.Pt(a.source.X, a.source.Y).In(area) {
				cfg.Pending = append(cfg.Pending, "structural city entities")
				break
			}
		}
		routes, rivers := land.source.OverlayCounts(area)
		cfg.RouteRoots, cfg.RiverRoots = routes, rivers
		if routes > 0 && (land.report.Routes == nil || len(land.report.Routes.Unavailable) != 0) {
			cfg.Pending = append(cfg.Pending, "incomplete route geometry or materials")
		}
		if rivers > 0 && (land.report.Rivers == nil || len(land.report.Rivers.Unavailable) != 0) {
			cfg.Pending = append(cfg.Pending, fmt.Sprintf("%d river roots with incomplete geometry or materials", rivers))
		}
		view = &plotViewport{key: key, land: land, sourceDisplayDomain: land.units.sourceDisplayDomain, sourceDisplayProfile: land.units.sourceDisplayProfile}
		stored := false
		defer func() {
			if !stored {
				view.releaseGround()
			}
		}()
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				n, e := land.preparePlotPatch(x, y, h.SampleStep)
				if e != nil {
					return root, e
				}
				view.patches = append(view.patches, image.Pt(x, y))
				cfg.GroundTriangles += n
			}
		}

		view.report = cfg
		view.port = s.make("SubViewport")
		if s.err != nil {
			return root, s.err
		}
		var host unsafe.Pointer
		var failure C.x5_win_error
		if C.x5_scene_parent(s.w.native, &host, &failure) == 0 {
			C.x5_scene_destroy(s.w.native, unsafe.Pointer(view.port))
			return root, errors.New(C.GoString(&failure.text[0]))
		}
		s.set(nodeRef(host), "add_child", view.port)
		s.set(view.port, "set_update_mode", 0)
		s.set(view.port, "set_transparent_background", true)
		s.set(view.port, "set_size", vec2{float32(cfg.Width), float32(cfg.Height)})
		s.copyProperty(land.units.port, "find_world_3d", view.port, "set_world_3d")
		camera := s.add(view.port, "Camera3D")
		s.set(camera, "set_cull_mask", land.units.buffers.mask(cfg.cameraLayers()))
		s.applyPerspective(camera, frame, grid, float64(scale))
		s.set(camera, "make_current")
		if s.err == nil {
			s.err = s.w.setSourceDisplayTargetProfile(view.port, view.sourceDisplayProfile)
		}
		s.set(view.port, "set_update_mode", 1)
		if s.err != nil {
			C.x5_scene_destroy(s.w.native, unsafe.Pointer(view.port))
			return root, s.err
		}
		if s.w.plotViews == nil {
			s.w.plotViews = make(map[movieKey]*plotViewport)
		}
		s.w.plotViews[key] = view
		stored = true
	}
	view.refs++
	s.tree.plots = append(s.tree.plots, view)
	display := s.add(root, "TextureRect")
	s.compositeViewport(display)
	s.set(display, "set_mouse_filter", 2)
	s.set(display, "set_expand_mode", 1)
	s.set(display, "set_size", vec2{float32(v.Rect.Width), float32(v.Rect.Height)})
	s.copyProperty(view.port, "get_texture", display, "set_texture")
	report.Plots = append(report.Plots, view.report)
	for _, issue := range view.report.Pending {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s/%s: %s", scr.Name, v.Name, issue))
	}
	return root, s.err
}

func (s *scene) applyPerspective(camera nodeRef, f presentation.WorldFrame, grid image.Point, plot float64) {
	axis := func(v [3]float64) vec3 { return vec3{float32(v[0]), float32(v[2]), float32(-v[1])} }
	eye := vec3{float32(float64(grid.X)*.5 + f.Eye[0]/plot), float32(f.Eye[2] / plot), float32(float64(grid.Y)*.5 - f.Eye[1]/plot)}
	s.set(camera, "look_at_from_position", vec3{}, axis(f.Forward), axis(f.Up))
	near := f.Near / plot
	if f.Orthographic {

		pos := f.Eye
		for i := range pos {
			pos[i] += f.Right[i]*(f.Left+f.RightEdge)*.5 + f.Up[i]*(f.Top+f.Bottom)*.5
		}
		eye = vec3{float32(float64(grid.X)*.5 + pos[0]/plot), float32(pos[2] / plot), float32(float64(grid.Y)*.5 - pos[1]/plot)}
	}
	s.set(camera, "set_position", eye)
	offset := vec2{float32(near * (f.Left + f.RightEdge) * .5), float32(near * (f.Bottom + f.Top) * .5)}
	s.set(camera, "set_keep_aspect_mode", 1)
	if f.Orthographic {
		s.set(camera, "set_orthogonal", (f.Top-f.Bottom)/plot, near, f.Far/plot)
	} else {
		s.set(camera, "set_frustum", near*(f.Top-f.Bottom), offset, near, f.Far/plot)
	}

	s.set(camera, "force_update_transform")
}
