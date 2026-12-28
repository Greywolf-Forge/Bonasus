//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "minimap_capture.h"
#include "scene.h"
*/
import "C"

import (
	"bonasusx5/internal/minimap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
	"unsafe"
)

type minimapProjection struct {
	left, top, width, height float32
	plot                     float32
	lens                     minimapLens
}

type MinimapCapture struct {
	w          *Window
	port       nodeRef
	land       *Land
	target     image.Point
	activateAt uint64
}

func (w *Window) DrawMinimap(world *terrain.Surface, size image.Point, region *minimap.Region, previous *MinimapCapture) (result *MinimapCapture, err error) {
	if e := w.check(); e != nil {
		return nil, e
	}
	if world == nil || !world.IsMinimapBase() || size.X <= 0 || size.Y <= 0 || size.X > math.MaxInt32 || size.Y > math.MaxInt32 || size.X > math.MaxInt/4/size.Y {
		return nil, errors.New("invalid private minimap render source or dimensions")
	}
	grid := world.Fog().Size()
	relief, _ := world.LightingSource()
	if relief == nil {
		return nil, errors.New("minimap base requires the graphical landscape")
	}
	source := &minimapProjection{width: float32(grid.X), height: float32(grid.Y), plot: relief.PlotSize()}
	if region != nil {
		if region.Raster.Empty() || !region.Raster.In(image.Rectangle{Max: size}) {
			return nil, errors.New("invalid private minimap crop")
		}
		size = region.Raster.Size()
		source.left = region.Left * float32(grid.X)
		source.top = (1 - region.Top) * float32(grid.Y)
		source.width = (region.Right - region.Left) * float32(grid.X)
		source.height = (region.Top - region.Bottom) * float32(grid.Y)
	}
	source.lens = captureLens(size, source.width, source.height)
	s := scene{w: w}
	port := s.make("SubViewport")
	if s.err != nil {
		return nil, s.err
	}
	v := &MinimapCapture{w: w, port: port, target: size}
	defer func() {
		if err != nil {
			err = errors.Join(err, v.Close())
		}
	}()
	s.set(port, "set_use_own_world_3d", true)
	s.set(port, "set_size", vec2{float32(size.X), float32(size.Y)})
	s.set(port, "set_disable_3d", true)
	s.set(port, "set_transparent_background", false)
	s.set(port, "set_update_mode", 0)
	var root unsafe.Pointer
	var f C.x5_win_error
	if C.x5_scene_parent(w.native, &root, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	s.set(nodeRef(root), "add_child", port)
	if s.err != nil {
		return nil, s.err
	}
	var old *Land
	if previous != nil {
		if previous.w != w {
			return nil, errors.New("minimap viewport belongs to another window")
		}
		old = previous.land
	}
	oldScale := source.lens.scale
	if old != nil {
		oldScale = old.capture.lens.scale
	}
	if old != nil && old.source.SameCanvas(world) {
		s.set(old.root, "reparent", port, false)
		if s.err != nil {
			return nil, s.err
		}
		v.land, previous.land = old, nil
		old.report.HeightSource = old.measureHeight(world)
		old.capture, old.source, old.viewport = source, world, [2]int{size.X, size.Y}
		old.report.Unexplored, old.report.Remembered, old.report.Visible = world.Fog().Counts()
		old.report.CanvasReuses++
		old.projectCapture(&s, size.X, size.Y)
		if err = old.sampleWaterClock(); err != nil {
			return nil, err
		}
	} else {
		v.land, err = w.drawLand(world, size.X, size.Y, port, source, old)
		if err != nil {
			return nil, err
		}

		actual, err := w.RendererIdentity()
		if err != nil {
			return nil, err
		}
		typed, err := actual.WorldSourceDisplayTypedADD()
		if err != nil {
			return nil, err
		}
		if typed {
			if err = v.land.SelectSourceDisplayMIXWithTypedADD(); err != nil {
				return nil, err
			}
		}
		var retained *Land
		if old != nil {
			oldRelief, _ := old.source.LightingSource()
			if oldRelief == relief && old.report.WrapX == v.land.report.WrapX && old.report.WrapY == v.land.report.WrapY {
				retained = old
			}
		}
		if err = v.land.BeginFigures(retained); err != nil {
			return nil, err
		}
		if err = v.land.drawCaptureWater(); err != nil {
			return nil, err
		}
	}
	if u := v.land.units; u != nil {
		if size.X != u.width || size.Y != u.height {
			s.set(u.container, "set_size", vec2{float32(size.X), float32(size.Y)})
			u.width, u.height = size.X, size.Y
		}
		if source.lens.scale != oldScale {
			if p := v.land.captureWater; p != nil {
				v.land.setCaptureAspect(&s, &p.ground)
			}
			v.land.setCaptureAspect(&s, &u.routes.spatialFigure)
			v.land.setCaptureAspect(&s, &u.rivers.spatialFigure)
			for _, t := range u.tiles {
				v.land.setCaptureAspect(&s, &t.figure)
			}
			for _, a := range u.features {
				for i := range a.parts {
					v.land.setCaptureAspect(&s, &a.parts[i])
				}
			}
		}
	}
	if s.err != nil {
		return nil, s.err
	}
	if e := v.land.DrawTileArt(world, size.X, size.Y, presentation.RenderPlotBuilder); e != nil {
		return nil, e
	}
	if u := v.land.units; u != nil {
		if e := v.land.updateUnitCamera(); e != nil {
			return nil, e
		}

		for _, id := range u.plotOrder {
			n := u.plotOwners[id]
			if n == nil || n.current == nil {
				continue
			}
			if e := v.land.prepareCurrentPlotDraw(n, v.land.currentPlotDrawCandidate(n)); e != nil {
				return nil, e
			}
			if e := v.land.publishCurrentPlotEffects(n, n.current.drawVisible); e != nil {
				return nil, e
			}
		}
		if e := v.land.animateFeatures(0); e != nil {
			return nil, e
		}
	}

	if w.drawRunning {
		progress, e := w.DrawProgress()
		if e != nil {
			return nil, e
		}
		v.activateAt = progress.Begun + 1
		if u := v.land.units; u != nil {
			s.set(u.port, "set_update_mode", 0)
		}
		return v, s.err
	}
	return v, v.activate()
}

func (v *MinimapCapture) activate() error {
	s := scene{w: v.w}
	if u := v.land.units; u != nil {
		s.set(u.port, "set_update_mode", 1)
	}
	s.set(v.port, "set_update_mode", 1)
	v.activateAt = 0
	return s.err
}

func (l *Land) projectCapture(s *scene, width, height int) {
	c := l.capture
	sx, sy := float32(width)/c.width, float32(height)/c.height
	s.set(l.root, "set_scale", vec2{sx, sy})
	s.set(l.root, "set_position", vec2{-c.left * sx, -c.top * sy})
}

type minimapLens struct {
	keep   int
	extent float32
	scale  vec2
}

func captureLens(size image.Point, width, height float32) minimapLens {
	across := float64(size.X) * float64(height)
	along := float64(size.Y) * float64(width)
	if across < along {
		return minimapLens{keep: 0, extent: width, scale: vec2{1, float32(along / across)}}
	}
	return minimapLens{keep: 1, extent: height, scale: vec2{float32(across / along), 1}}
}

func (l *Land) captureSpatialShader(code string) string {
	if l.capture == nil {
		return code
	}
	return strings.Replace(code, "void vertex(){", "uniform vec2 capture_scale=vec2(1.);\nvoid vertex(){PROJECTION_MATRIX[0][0]*=capture_scale.x;PROJECTION_MATRIX[1][1]*=capture_scale.y;", 1)
}

func (l *Land) setCaptureAspect(s *scene, f *spatialFigure) {
	if l.capture == nil {
		return
	}
	for i := range f.parts {
		if material := f.parts[i].material; material != nil {
			s.set(material, "set_shader_parameter", "capture_scale", l.capture.lens.scale)
		}
	}
}

func (v *MinimapCapture) Report() LandReport { return v.land.Report() }
func (v *MinimapCapture) Read() (*image.NRGBA, error) {
	_, img, err := v.Publish(nil, true, nil)
	return img, err
}

func (v *MinimapCapture) Publish(targets []*minimap.BaseRequest, keepImage bool, onRead func()) (bool, *image.NRGBA, error) {
	if v == nil || v.port == nil {
		return false, nil, errors.New("retired minimap viewport")
	}
	if v.activateAt != 0 {
		progress, e := v.w.DrawProgress()
		if e != nil || progress.Begun < v.activateAt {
			return false, nil, e
		}
		return false, nil, v.activate()
	}
	ready, err := v.w.viewportUpdateDisabled(v.port)
	if err != nil || !ready {
		return false, nil, err
	}
	var retained *image.NRGBA
	err = v.w.withViewportPixels(v.port, v.target, func(p viewportReadbackPixels) error {
		var img *image.NRGBA
		if !keepImage && p.format == viewportImageRGBA8 {
			if e := p.validate(); e != nil {
				return e
			}
			img = &image.NRGBA{Pix: p.data, Stride: 4 * p.size.X, Rect: image.Rectangle{Max: p.size}}
		} else {
			var e error
			img, e = p.rgba()
			if e != nil {
				return e
			}
		}
		if onRead != nil {
			onRead()
		}
		if e := minimap.PublishAll(targets, img); e != nil {
			return e
		}
		if keepImage {
			retained = img
		}
		return nil
	})
	return err == nil, retained, err
}

func (w *Window) viewportUpdateDisabled(port nodeRef) (bool, error) {
	if e := w.check(); e != nil {
		return false, e
	}
	var ready C.int
	var failure C.x5_win_error
	if C.x5_capture_ready(w.native, unsafe.Pointer(port), &ready, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	return ready != 0, nil
}

func (w *Window) readViewportRGBA(port nodeRef, target image.Point) (*image.NRGBA, error) {
	var img *image.NRGBA
	err := w.withViewportPixels(port, target, func(p viewportReadbackPixels) error {
		var err error
		img, err = p.rgba()
		return err
	})
	return img, err
}

func (w *Window) readViewportPixels(port nodeRef, target image.Point) (viewportReadbackPixels, error) {
	var pixels viewportReadbackPixels
	err := w.withViewportPixels(port, target, func(p viewportReadbackPixels) error {
		p.data = slices.Clone(p.data)
		pixels = p
		return nil
	})
	return pixels, err
}

func (w *Window) withViewportPixels(port nodeRef, target image.Point, consume func(viewportReadbackPixels) error) error {
	if err := w.check(); err != nil {
		return err
	}
	if !validViewportReadbackExtent(target) {
		return errors.New("invalid viewport readback extent")
	}
	var plane C.x5_capture_plane
	var failure C.x5_win_error
	if C.x5_capture_pixels(w.native, unsafe.Pointer(port), C.int(target.X), C.int(target.Y), &plane, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_capture_drop(&plane)
	if plane.pixels == nil || plane.storage == nil || plane.length == 0 || uint64(plane.length) > uint64(target.X*target.Y*16) {
		return errors.New("invalid viewport readback storage")
	}
	return consume(viewportReadbackPixels{
		size: target, sourceFormat: int(plane.source_format), format: int(plane.format),
		data: unsafe.Slice((*byte)(unsafe.Pointer(plane.pixels)), int(plane.length)),
	})
}

func (v *MinimapCapture) Close() error {
	if v == nil || v.port == nil {
		return nil
	}
	if e := v.w.check(); e != nil {
		return e
	}
	e := v.land.Close()
	C.x5_scene_destroy(v.w.native, unsafe.Pointer(v.port))
	v.port = nil
	v.land = nil
	return e
}
