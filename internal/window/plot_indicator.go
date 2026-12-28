//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "surface.h"
#include "scene.h"
*/
import "C"

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
	"math"
	"slices"
	"unsafe"
)

type indicatorKey struct {
	point      [2]float32
	occurrence int
}

type indicatorCameraView struct {
	globe       *presentation.GlobeProjection
	bounds      presentation.IndicatorBounds
	planar      [6]float32
	perspective bool
	frame       presentation.WorldFrame
	relief      *terrain.Relief
}

type plotIndicatorActor struct {
	oriented bool
	canvasActor
	arrow, icon     nodeRef
	source          presentation.PlotIndicator
	art             [3]string
	angle           float64
	placed, visible bool
	area            [4]float32
}

const indicatorShader = `shader_type canvas_item;
render_mode unshaded,blend_mix;
uniform sampler2D button_image:filter_linear,repeat_disable;
uniform sampler2D icon_mask:filter_linear,repeat_disable;
uniform float left_uv; uniform float top_uv; uniform float right_uv; uniform float bottom_uv;
varying vec3 tint;
void vertex(){tint=COLOR.rgb;}
void fragment(){
 vec4 overlay=texture(TEXTURE,UV);
 vec2 uv=vec2(mix(left_uv,right_uv,UV.x),mix(bottom_uv,top_uv,UV.y));
 float alpha=texture(icon_mask,UV).a;
 if(alpha<=0.0){discard;}
 COLOR=vec4(mix(overlay.rgb*tint,texture(button_image,uv).rgb,overlay.a),alpha);
}`

func (l *Land) indicatorBatch(a *plotIndicatorActor, node nodeRef, t cachedTexture, verts []terrain.Vertex, idx []int32) (*C.x5_canvas_world, error) {
	var f C.x5_win_error
	d := C.x5_canvas_begin(l.window.native, unsafe.Pointer(node), &f)
	if d == nil {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	a.draws = append(a.draws, d)
	colors := make([][4]float32, len(verts))
	for i := range colors {
		colors[i] = [4]float32{a.source.Color[0], a.source.Color[1], a.source.Color[2], 1}
	}
	if C.x5_canvas_colored_batch(d, t.ref, (*C.x5_world_vertex)(unsafe.Pointer(unsafe.SliceData(verts))), (*C.float)(unsafe.Pointer(unsafe.SliceData(colors))), C.size_t(len(verts)), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(idx))), C.size_t(len(idx)), &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	return d, nil
}
func (l *Land) buildIndicator(a *plotIndicatorActor) error {
	s := scene{w: l.window}
	a.node = s.add(l.units.container, "Node2D")
	a.arrow = s.add(a.node, "Node2D")
	a.icon = s.add(a.node, "Node2D")
	s.set(a.node, "set_texture_filter", 2)
	if s.err != nil {
		return s.err
	}
	var tex [3]cachedTexture
	for i, path := range a.art {
		v, e := l.window.readTexture(path, true)
		if e != nil {
			return e
		}
		tex[i] = v
	}
	file, col, row, e := nap.ButtonSource(a.source.Icon)
	if e != nil {
		return e
	}
	button, e := l.window.readTexture(file, true)
	if e != nil {
		return e
	}
	region := [4]float64{0, 0, 1, 1}
	if col > 0 {
		w, h := int(button.info.Width), int(button.info.Height)
		cell := w / 8
		if cell == 0 || col > w/cell || row > h/cell {
			return errors.New("plot indicator icon outside atlas")
		}
		region = [4]float64{float64((col-1)*cell) / float64(w), float64((row-1)*cell) / float64(h), float64(col*cell) / float64(w), float64(row*cell) / float64(h)}
	}
	arrow := []terrain.Vertex{{X: -16.8, Y: -10.5}, {U: .90625, V: .5}, {X: -16.8, Y: 10.5, V: 1}}
	if _, e = l.indicatorBatch(a, a.arrow, tex[0], arrow, []int32{0, 1, 2}); e != nil {
		return e
	}
	quad := []terrain.Vertex{{X: -21, Y: 21}, {X: 21, Y: 21, U: 1}, {X: 21, Y: -21, U: 1, V: 1}, {X: -21, Y: -21, V: 1}}
	d, e := l.indicatorBatch(a, a.icon, tex[1], quad, []int32{0, 1, 2, 0, 2, 3})
	if e != nil {
		return e
	}
	if e = l.window.bindShader(d, indicatorShader); e != nil {
		return e
	}
	if e = bindCanvasTexture(d, "button_image", button.ref); e != nil {
		return e
	}
	if e = bindCanvasTexture(d, "icon_mask", tex[2].ref); e != nil {
		return e
	}
	for i, key := range [4]string{"left_uv", "top_uv", "right_uv", "bottom_uv"} {
		if e = canvasNumber(d, key, region[i]); e != nil {
			return e
		}
	}
	return nil
}

func (l *Land) DrawIndicators(src *presentation.PlotIndicators, mask presentation.RenderMask, width, height int) error {
	if !mask.Shows(presentation.RenderWorld | presentation.RenderPlotIndicators) {
		src = nil
	}
	if src != nil {
		if err := l.unitViewport(width, height); err != nil {
			return err
		}
	}
	u := l.units
	if u == nil {
		return nil
	}
	if src == nil && u.strategy.node != nil {
		if err := l.projectStrategyLines(nil, presentation.MapProjection{}); err != nil {
			return err
		}
	}
	if u.indicatorSource == src {
		if src != nil {
			l.report.PlotIndicatorLayer = src.Name
			l.report.PlotIndicatorCount = len(src.Items)
		}
		return l.projectIndicators(false)
	}
	var items []presentation.PlotIndicator
	var art [3]string
	var layer string
	if src != nil {
		items, layer = src.Items, src.Name
		art = [3]string{src.Arrow, src.Overlay, src.Mask}
	}
	next := make(map[indicatorKey]*plotIndicatorActor, len(items))
	order := make([]*plotIndicatorActor, 0, len(items))
	counts := make(map[[2]float32]int)
	abort := func(cause error) error {
		for k, n := range next {
			if n != u.indicators[k] {
				cause = errors.Join(cause, n.release(l.window))
			}
		}
		return cause
	}
	remaining := u.indicatorOrder
	reorder := false
	for _, v := range items {
		key := indicatorKey{v.Point, counts[v.Point]}
		counts[v.Point]++
		a := u.indicators[key]
		if a == nil || a.source.Icon != v.Icon || a.source.Color != v.Color || a.art != art {
			a = &plotIndicatorActor{source: v, art: art, angle: -math.Pi / 2}
			if err := l.buildIndicator(a); err != nil {
				return abort(errors.Join(err, a.release(l.window)))
			}

			remaining = nil
		} else if !reorder {

			if i := slices.Index(remaining, a); i >= 0 {
				remaining = remaining[i+1:]
			} else {
				reorder = true
			}
		}
		next[key] = a
		order = append(order, a)
	}
	if reorder {
		if err := l.orderIndicators(order); err != nil {
			return abort(err)
		}
	}

	for i, a := range order {
		a.source = items[i]
	}
	var retirement error
	for k, a := range u.indicators {
		if next[k] != a {
			retirement = errors.Join(retirement, a.release(l.window))
		}
	}
	u.indicators, u.indicatorOrder, u.indicatorSource = next, order, src
	u.indicatorView = indicatorCameraView{}
	u.indicatorHit.valid = false
	u.indicatorVisible = nil
	l.report.PlotIndicatorLayer = layer
	l.report.PlotIndicatorCount = len(order)
	l.report.PlotIndicatorVisible = 0
	if retirement != nil {
		return retirement
	}
	return l.projectIndicators(false)
}

func (l *Land) orderIndicators(order []*plotIndicatorActor) error {
	s := scene{w: l.window}
	parent := l.units.container
	slots := make([]int, len(order))
	for i, a := range order {
		if s.nodeParent(a.node) != parent {
			return errors.Join(s.err, errors.New("plot indicator lost its canvas parent"))
		}
		slots[i] = s.integer(a.node, "get_index")
	}
	if s.err != nil {
		return s.err
	}
	slices.Sort(slots)
	for i, slot := range slots {
		want := order[i].node
		old := s.child(parent, slot)
		if s.err != nil {
			return s.err
		}
		if old == want {
			continue
		}
		from := s.integer(want, "get_index")
		if s.err != nil || from <= slot {
			return errors.Join(s.err, errors.New("plot indicator order lost a sibling"))
		}
		s.set(parent, "move_child", want, slot)
		s.set(parent, "move_child", old, from)
		if s.err != nil {
			return s.err
		}
	}
	return nil
}

func (u *unitScene) beginIndicatorView(view indicatorCameraView, animate bool) bool {
	if !animate && view == u.indicatorView {
		return false
	}

	u.indicatorView = indicatorCameraView{}
	u.indicatorHit.valid = false
	u.indicatorVisible = u.indicatorVisible[:0]
	u.indicatorMoving = false
	return true
}

func indicatorScale(size presentation.IndicatorSize, inside bool) float32 {
	if size.OnScreen == 0 {
		return 1
	}

	if inside {
		return size.OnScreen / 48
	}
	return size.OffScreen / 48
}

func (l *Land) projectIndicators(frame bool) error {
	u := l.units
	if u == nil || u.indicatorSource == nil {
		l.report.PlotIndicatorVisible = 0
		return nil
	}
	projection := l.DisplayProjection()
	bounds, err := l.window.engine.PlotIndicatorBounds(l.unitDetail)
	if err != nil {
		return err
	}
	view := indicatorCameraView{globe: projection.Globe, bounds: bounds, planar: [6]float32{l.x, l.y, l.scale, l.bearing, float32(u.width), float32(u.height)}}
	if f := projection.Perspective; f != nil && l.capture == nil {
		view.perspective = true
		view.frame = *f
		view.relief, _ = projection.Landscape.(*terrain.Relief)
		if view.relief == nil && len(u.indicatorOrder) != 0 {
			return errors.New("ordinary plot indicators require the applied landscape")
		}
	}
	if !u.beginIndicatorView(view, frame) {
		l.report.PlotIndicatorVisible = len(u.indicatorVisible)
		return nil
	}
	if err := l.projectStrategyLines(u.indicatorSource, projection); err != nil {
		return err
	}
	w, h := float32(u.width), float32(u.height)
	q := (float32(4) / 3) / (w / h)
	hx := (1 + q) / 2
	hy := hx / q
	s := scene{w: l.window}
	for _, a := range u.indicatorOrder {
		p := a.source.Point
		var x, y float32
		var inside bool
		if view.perspective {
			point := [3]float32{p[0], p[1], 0}
			z, err := view.relief.HeightAt(point, true)
			if err != nil {
				return err
			}
			point[2] = z
			if view.globe != nil {
				mapped, ok := view.globe.MapPoint(p[0], p[1])
				if !ok {
					s.set(a.node, "set_visible", false)
					a.visible = false
					continue
				}
				point = mapped
			}
			x, y, inside = view.frame.ProjectIndicator([3]float64{float64(point[0]), float64(point[1]), float64(point[2])}, bounds)
		} else {
			x, y = projection.ScreenFromMap(float32(l.report.Width)*.5+p[0]/u.indicatorSource.PlotSize, float32(l.report.Height)*.5-p[1]/u.indicatorSource.PlotSize)
			x, y, inside = bounds.Clamp(float64(x), float64(y), float64(w), float64(h), true)
		}
		mode := a.source.Visibility
		shown := mode == presentation.IndicatorAlways || mode == presentation.IndicatorOnScreen && inside || mode == presentation.IndicatorOffScreen && !inside
		scale := indicatorScale(u.indicatorSource.Size, inside)
		shown = shown && scale > 0
		if !a.placed || a.visible != shown {
			s.set(a.node, "set_visible", shown)
		}
		a.visible = shown
		if !shown {
			continue
		}
		u.indicatorVisible = append(u.indicatorVisible, a)
		target := a.angle
		if !inside {
			vx, vy := float64(x-w/2), float64(h/2-y)
			normalized := 0.
			if n := math.Hypot(vx, vy); n > 1e-6 {
				normalized = vx / n
			}
			target = math.Acos(min(1, max(-1, normalized)))
			if vy > 0 {
				target = 2*math.Pi - target
			}
		} else if mode != presentation.IndicatorAlways {
			target = .78
			if x >= w*.5 {
				target += math.Pi / 2
			}
		}
		if diff := target - a.angle; math.Abs(diff) >= .01 {
			if !a.oriented {
				a.angle = target
				a.oriented = true
			} else {
				u.indicatorMoving = true
				if frame {
					a.angle += .25 * diff
				}
			}
		}
		sn, cs := math.Sincos(a.angle)
		vx, vy := 31.5*cs*float64(hx), -31.5*sn*float64(hy)
		length := math.Hypot(vx, vy)
		corr := math.Min(length, 31.5) / math.Max(length, 31.5)
		dx, dy := -float32(vx*corr), float32(vy*corr)
		xs, ys := (w/1024)*scale, (h/768)*scale
		s.set(a.node, "set_position", vec2{x, y})
		s.set(a.node, "set_scale", vec2{xs, ys})
		s.set(a.arrow, "set_scale", vec2{hx, hy})
		s.set(a.arrow, "set_rotation", a.angle)
		s.set(a.icon, "set_scale", vec2{hx, hy})
		s.set(a.icon, "set_position", vec2{dx, dy})
		a.area = indicatorIconRect(x, y, dx, dy, hx, hy, xs, ys)
		a.placed = true
	}
	if s.err == nil {
		u.indicatorView = view
	}
	l.report.PlotIndicatorVisible = len(u.indicatorVisible)
	return s.err
}

func indicatorIconRect(x, y, dx, dy, hx, hy, xs, ys float32) [4]float32 {
	return [4]float32{x + (dx-21*hx)*xs, y + (dy-21*hy)*ys, x + (dx+21*hx)*xs, y + (dy+21*hy)*ys}
}

func (l *Land) IndicatorAt(x, y int) string {
	if l.units == nil {
		return ""
	}
	hit := &l.units.indicatorHit
	if hit.valid && hit.x == x && hit.y == y {
		return hit.help
	}
	hit.x, hit.y, hit.valid, hit.help = x, y, true, ""
	rows := l.units.indicatorVisible
	for i := len(rows) - 1; i >= 0; i-- {
		a := rows[i]
		r := a.area
		if float32(x) >= r[0] && float32(y) >= r[1] && float32(x) < r[2] && float32(y) < r[3] {
			hit.help = a.source.Help
			return hit.help
		}
	}
	return ""
}

type PlotIndicatorDraw struct {
	Icon, Help string
	Point      [2]float32
	Rect       [4]float32
}

func (l *Land) IndicatorDraws() []PlotIndicatorDraw {
	var out []PlotIndicatorDraw
	if l.units != nil && l.units.indicatorSource != nil {
		out = make([]PlotIndicatorDraw, 0, len(l.units.indicatorVisible))
		for _, a := range l.units.indicatorOrder {
			if a.visible {
				out = append(out, PlotIndicatorDraw{a.source.Icon, a.source.Help, a.source.Point, a.area})
			}
		}
	}
	return out
}
