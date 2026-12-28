//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
*/
import "C"

import (
	"errors"
	"image"
	"math"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type routeOverlay struct {
	path                  *presentation.InterfacePath
	triangles             []nodeRef
	beamCount, beamHeight int
	frame                 presentation.WorldFrame
	surface               *terrain.Surface
	marker                string
	pose                  *nap.Pose
}

func (l *Land) DrawRoute(path *presentation.InterfacePath, mask presentation.RenderMask, width, height int) error {
	if !mask.Shows(presentation.RenderWorld | presentation.RenderSelectionCursor) {
		path = nil
	}
	if path != nil {
		if err := l.unitViewport(width, height); err != nil {
			return err
		}
	}
	if l.units == nil {
		return nil
	}
	r := &l.units.route
	if path != r.path {
		r.path = path
		r.surface = nil
	}
	return l.projectRoute()
}

type routeDraw struct {
	*scene
	*routeOverlay
	parent     nodeRef
	projection presentation.MapProjection
	used       int
}
type routePoint [3]float64

func (d *routeDraw) project(v routePoint) (vec2, bool) {
	p := d.projection
	if f := p.Perspective; f != nil {
		x, y, z := f.Project(v)
		return vec2{float32(x), float32(y)}, z >= f.Near && z <= f.Far
	}
	size := float64(d.path.PlotSize)
	x, y := p.ScreenFromMap(float32(v[0]/size+float64(p.Width)/2), float32(float64(p.Height)/2-v[1]/size))
	return vec2{x, y}, true
}

func (d *routeDraw) triangle(t cachedTexture, color rgba, points [3]routePoint, uv [3]nap.NIFVec2) {
	if d.err != nil {
		return
	}
	var xy, coords [6]C.float
	for i, v := range points {
		pt, ok := d.project(v)
		if !ok {
			return
		}
		xy[2*i], xy[2*i+1] = C.float(pt.X), C.float(pt.Y)
		coords[2*i], coords[2*i+1] = C.float(uv[i].X*float32(t.info.Width)), C.float(uv[i].Y*float32(t.info.Height))
	}
	for axis, bound := range [2]int{d.projection.ClientW, d.projection.ClientH} {
		a, b, c := xy[axis], xy[axis+2], xy[axis+4]
		edge := C.float(bound)
		if a < 0 && b < 0 && c < 0 || a >= edge && b >= edge && c >= edge {
			return
		}
	}
	if d.used == len(d.triangles) {
		n := d.add(d.parent, "Polygon2D")
		d.set(n, "set_texture_filter", 4)
		d.set(n, "set_texture_repeat", 2)
		d.triangles = append(d.triangles, n)
	}
	n := d.triangles[d.used]
	d.used++
	d.set(n, "set_texture_offset", vec2{})
	d.set(n, "set_color", color)
	d.set(n, "set_visible", true)
	if d.err != nil {
		return
	}
	var failure C.x5_win_error
	if C.x5_polygon_triangle(d.w.native, unsafe.Pointer(n), t.ref, &xy[0], &coords[0], &failure) == 0 {
		d.err = errors.New(C.GoString(&failure.text[0]))
	}
}

const waypointScale = 0.8
const waypointFontScale = 0.8

func (d *routeDraw) number(at routePoint, turn int) error {
	atlas, glyphs := d.path.Atlas, d.path.Numbers[turn]
	if atlas == nil || atlas.Image == nil || len(glyphs) == 0 {
		return errors.New("numbered waypoint has no published FFont geometry")
	}
	t, err := d.w.bitmapTexture(atlas.Key, []*image.NRGBA{atlas.Image})
	if err != nil {
		return err
	}
	_, up, right := d.projection.CameraAxes()
	for _, glyph := range glyphs {
		var vertices [4]routePoint
		for i, v := range glyph.Positions {
			for k := range at {
				vertices[i][k] = at[k] + waypointScale*waypointFontScale*float64(right[k]*v.X+up[k]*v.Y)
			}
		}
		c := glyph.Color
		for _, ids := range [2][3]int{{0, 1, 2}, {2, 3, 0}} {
			a, b, e := ids[0], ids[1], ids[2]
			d.triangle(t, rgba{c.X, c.Y, c.Z, c.W}, [3]routePoint{vertices[a], vertices[b], vertices[e]}, [3]nap.NIFVec2{glyph.UV[a], glyph.UV[b], glyph.UV[e]})
		}
	}
	return d.err
}

func (l *Land) animateRoute() error {
	r := &l.units.route
	if r.beamCount == 0 {
		return nil
	}
	s := scene{w: l.window}
	offset := vec2{0, -float32(math.Mod(l.units.plotTime, 1)) * float32(r.beamHeight)}
	for _, n := range r.triangles[:r.beamCount] {
		s.set(n, "set_texture_offset", offset)
	}
	return s.err
}

func (d *routeDraw) beam(t cachedTexture, a, b routePoint, u, v float32) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	length := math.Hypot(dx, dy)
	if length == 0 {
		return
	}
	const radius = 10
	x, y := -dy/length*radius, dx/length*radius

	left, right := routePoint{a[0] + x, a[1] + y, a[2]}, routePoint{a[0] - x, a[1] - y, a[2]}
	endLeft, endRight := routePoint{b[0] + x, b[1] + y, b[2]}, routePoint{b[0] - x, b[1] - y, b[2]}
	white := rgba{1, 1, 1, 1}
	d.triangle(t, white, [3]routePoint{left, right, endRight}, [3]nap.NIFVec2{{X: 0, Y: u}, {X: 1, Y: u}, {X: 1, Y: v}})
	d.triangle(t, white, [3]routePoint{left, endRight, endLeft}, [3]nap.NIFVec2{{X: 0, Y: u}, {X: 1, Y: v}, {X: 0, Y: v}})
}

func (d *routeDraw) waypoint(at routePoint, angle float64, color rgba) error {
	if d.pose == nil || d.marker != d.path.Marker {
		src, err := d.w.groundSource("", d.path.Marker)
		if err != nil {
			return err
		}
		pose := src.rig.Instance()
		if err := pose.Apply(nil); err != nil {
			return err
		}
		d.marker, d.pose = d.path.Marker, pose
	}
	sin, cos := math.Sincos(angle)
	for _, sh := range d.pose.Shapes {
		if sh.Hidden {
			continue
		}
		if sh.SkinIssue != "" || len(sh.TextureFiles) == 0 || sh.Texturing == nil || len(sh.Texturing.Textures) == 0 {
			return errors.New("waypoint requires a textured shape")
		}
		slot := int(sh.Texturing.Textures[0].UVSet)
		if slot >= len(sh.Data.UVSets) || len(sh.Data.UVSets[slot]) != len(sh.Positions) {
			return errors.New("waypoint has incomplete UV data")
		}
		t, err := d.w.loadModelTexture(d.marker, sh.TextureFiles[0])
		if err != nil {
			return err
		}
		var triangle [3]routePoint
		var uv [3]nap.NIFVec2
		for j, id := range sh.Data.TriangleIndices {
			if int(id) >= len(sh.Positions) {
				return errors.New("invalid waypoint triangle")
			}
			pos := sh.Positions[id]

			const scale = waypointScale
			x, y := scale*float64(pos.X), scale*float64(pos.Y)
			triangle[j%3] = routePoint{at[0] + cos*x - sin*y, at[1] + sin*x + cos*y, at[2] + scale*float64(pos.Z)}
			uv[j%3] = sh.Data.UVSets[slot][id]
			if j%3 == 2 {
				d.triangle(t, color, triangle, uv)
			}
		}
	}
	return d.err
}

func (l *Land) projectRoute() error {
	if l.units == nil {
		return nil
	}
	r := &l.units.route
	if r.path == nil && len(r.triangles) == 0 {
		return nil
	}
	p := l.DisplayProjection()
	f := p.Perspective
	if l.capture == nil && f != nil && r.surface != nil && r.surface == l.source && r.frame == *f {
		return nil
	}
	d := routeDraw{scene: &scene{w: l.window}, routeOverlay: r, parent: l.units.container, projection: p}
	r.beamCount = 0
	if r.path != nil && l.source != nil && l.capture == nil && l.unitDetail.DrawsSpatial() {
		if err := d.draw(l); err != nil {
			return err
		}
	}
	for _, n := range r.triangles[d.used:] {
		d.set(n, "set_visible", false)
	}
	if d.err == nil && f != nil && l.capture == nil {
		r.frame = *f
		r.surface = l.source
	} else {
		r.surface = nil
	}
	return d.err
}

func (d *routeDraw) draw(l *Land) error {
	p := d.projection
	size := float64(d.path.PlotSize)
	if size <= 0 {
		return errors.New("invalid waypoint plot size")
	}
	relief, _ := p.Landscape.(*terrain.Relief)
	if p.Perspective != nil && relief == nil {
		return errors.New("route requires the displayed terrain")
	}
	nodes := d.path.Nodes
	points := make([]routePoint, len(nodes))

	for i, n := range nodes {
		v := routePoint{(float64(n.X) + .5 - float64(p.Width)/2) * size, (float64(n.Y) + .5 - float64(p.Height)/2) * size, 0}
		if relief != nil {
			v[2] = float64(relief.WaterElevation())
			if state, ok := l.source.Fog().AtPlot(n.X, n.Y); ok && state != 0 {
				z, err := relief.HeightAt([3]float32{float32(v[0]), float32(v[1]), 0}, true)
				if err != nil {
					return err
				}
				v[2] = float64(z)
			}
		}
		for k, wrap := range [2]bool{l.report.WrapX, l.report.WrapY} {
			if !wrap {
				continue
			}
			ref := 0.
			if p.Perspective != nil {
				ref = p.Perspective.Target[k]
			}
			if i > 0 && !n.Start {
				ref = points[i-1][k]
			}
			span := float64([2]int{p.Width, p.Height}[k]) * size
			v[k] += math.Round((ref-v[k])/span) * span
		}
		points[i] = v
	}
	var beam cachedTexture
	for start := 0; start < len(nodes); {
		end := start
		var length float64
		for end+1 < len(nodes) && !nodes[end+1].Start {
			a, b := points[end], points[end+1]
			length += math.Hypot(math.Hypot(b[0]-a[0], b[1]-a[1]), b[2]-a[2])
			end++
		}
		if end > start {
			if beam.ref == nil {
				var err error
				beam, err = d.w.loadSourceTexture(d.path.Beam)
				if err != nil {
					return err
				}
			}
			step := 5 * length / (size * float64(end-start))
			for j := start; j < end; j++ {
				u := math.Mod(float64(j-start)*step, 1)
				d.beam(beam, points[j], points[j+1], float32(u), float32(u+step))
			}
		}
		start = end + 1
	}
	d.beamCount, d.beamHeight = d.used, int(beam.info.Height)
	if err := l.animateRoute(); err != nil {
		return err
	}
	for i, n := range nodes {
		last := i+1 == len(nodes) || nodes[i+1].Start
		turn, show := d.path.MarkerAt(i)
		if !show {
			continue
		}
		color := rgba{1, 1, 1, 1}
		if n.Invalid || n.Hostile {
			color = rgba{1, 0, 0, 1}
		} else if n.Unnumbered {
			color = rgba{0, 1, 0, 1}
		}
		angle := 0.
		if !n.Start {
			a, b := i, i+1
			if last {
				a, b = i-1, i
			}
			angle = math.Atan2(points[a][0]-points[b][0], points[b][1]-points[a][1])
		}
		if err := d.waypoint(points[i], angle, color); err != nil {
			return err
		}
		if turn > 0 {
			if err := d.number(points[i], turn); err != nil {
				return err
			}
		}
	}
	return d.err
}
