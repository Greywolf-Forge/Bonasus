//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "surface.h"
#include "unit_mesh.h"
*/
import "C"

import (
	_ "embed"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
	"unsafe"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

//go:embed cloud_fog.gdshader
var cloudFogShader string

type cloudLayer struct {
	parent   nodeRef
	draw     *spatialFigure
	grid     *terrain.Relief
	areas    []groundImageArea
	edges    []cloudEdge
	mask     *C.x5_texture
	history  cloudHistory
	classic  bool
	fading   bool
	uploaded float32
}

type projectedLayer struct {
	parent nodeRef
	draw   *C.x5_canvas_world
	mask   *C.x5_texture
	frame  presentation.WorldFrame
	grid   *terrain.Relief
}

func (l *Land) clearCloudFog() error {
	c := l.clouds
	l.clouds = nil
	groundErr := l.setCloudGround(false)
	if c != nil {
		if c.draw != nil {
			c.draw.release(l.window, true)
		}
		if c.mask != nil {
			C.x5_texture_drop(c.mask)
		}
	}
	return groundErr
}

func (c *projectedLayer) release() error {
	err := releaseCanvasDraws([]*C.x5_canvas_world{c.draw})
	c.dropMask()
	return err
}

const cloudDissolveSeconds = float32(.85)

type cloudHistory struct {
	visibility *presentation.Visibility
	until      map[int]float32
	hidden     bool
}

func (h *cloudHistory) mask(v *presentation.Visibility, now float32) ([]byte, error) {
	size := v.Size()
	if size.X > math.MaxInt32 || size.Y > math.MaxInt32 || size.X*size.Y > math.MaxInt/4 {
		return nil, errors.New("cloud mask exceeds texture representation")
	}
	data := make([]byte, 4*size.X*size.Y)
	var next map[int]float32
	hidden := false
	inherited := v.SameCapture(h.visibility)
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			state, ok := v.AtPlot(x, size.Y-1-y)
			if !ok {
				return nil, errors.New("incomplete cloud visibility plane")
			}
			i := y*size.X + x
			if state == 0 {
				data[4*i] = 255
				hidden = true
			} else if inherited {
				old, _ := h.visibility.AtPlot(x, size.Y-1-y)
				end := h.until[i]
				if old == 0 {
					end = now + cloudDissolveSeconds
				}
				if end > now {
					if next == nil {
						next = make(map[int]float32)
					}
					next[i] = end

					data[4*i+3] = byte(math.Round(255 * min(1, float64((end-now)/cloudDissolveSeconds))))
				}
			}
		}
	}
	h.visibility, h.until, h.hidden = v, next, hidden
	return data, nil
}

func (c *cloudLayer) bindMask(l *Land, v *presentation.Visibility, grid *terrain.Relief) error {
	w := l.window
	now, known := presentation.ObserveProcessPresentationSeconds()
	changed := c.mask == nil || !v.Same(c.history.visibility)
	if changed {
		if !known {
			c.history = cloudHistory{}
		}
		data, err := c.history.mask(v, now)
		if err != nil {
			return err
		}
		mask, err := newPlotMask(w, v.Size(), data)
		if err != nil {
			return err
		}
		if c.mask != nil {
			C.x5_texture_drop(c.mask)
		}
		c.mask, c.uploaded, c.fading = mask, now, len(c.history.until) > 0
	}
	c.history.visibility = v

	rebind := changed
	if changed || c.grid != grid || !slices.Equal(c.areas, l.mapped.areas) {
		edges := c.history.edges(l.mapped.areas, now)
		if c.draw == nil || c.grid != grid || !slices.Equal(c.edges, edges) {
			if err := l.buildCloudMesh(c, edges); err != nil {
				return err
			}
			c.edges, c.grid, rebind = edges, grid, true
		}
		c.areas = l.mapped.areas
	}
	if !rebind && !c.fading {
		return nil
	}
	s := scene{w: w}
	part := &c.draw.parts[0]
	if rebind {
		if err := bindSpatialTexture(part, "unexplored", cachedTexture{ref: c.mask}); err != nil {
			return err
		}
		wx, wy := v.Wrapping()
		s.set(part.material, "set_shader_parameter", "wrap_x", wx)
		s.set(part.material, "set_shader_parameter", "wrap_y", wy)
		s.set(part.material, "set_shader_parameter", "fog_plane", float64(grid.WaterElevation()/grid.PlotSize()))
	}
	age := min(1, max(0, (now-c.uploaded)/cloudDissolveSeconds))
	if age >= 1 {
		c.fading = false
		c.history.until = nil
	}
	s.set(part.material, "set_shader_parameter", "reveal_age", float64(age))
	if rebind || !c.fading {
		s.set(part.node, "set_visible", c.history.hidden || c.fading)
	}
	return s.err
}

func (c *projectedLayer) dropMask() {
	if c.mask != nil {
		C.x5_texture_drop(c.mask)
		c.mask = nil
	}
}

func (c *projectedLayer) upload(w *Window, size image.Point, data []byte, uniform string) error {
	mask, err := newPlotMask(w, size, data)
	if err != nil {
		return err
	}
	if err := bindCanvasTexture(c.draw, uniform, mask); err != nil {
		C.x5_texture_drop(mask)
		return err
	}
	c.dropMask()
	c.mask = mask
	return nil
}

func (c *projectedLayer) setWrap(wx, wy bool) error {
	for i, wrap := range []bool{wx, wy} {
		value := 0.
		if wrap {
			value = 1
		}
		if err := canvasNumber(c.draw, [2]string{"wrap_x", "wrap_y"}[i], value); err != nil {
			return err
		}
	}
	return nil
}

func (c *projectedLayer) project(f presentation.WorldFrame, h *terrain.Relief) error {
	if c.grid == h && c.frame == f {
		return nil
	}
	if f.Width <= 0 || f.Height <= 0 || !(h.PlotSize() > 0) {
		return errors.New("invalid map projection camera")
	}
	if c.frame.Width != f.Width || c.frame.Height != f.Height {
		var failure C.x5_win_error
		if c.frame.Width != 0 && C.x5_canvas_clear(c.draw, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		x, y := C.float(f.Width), C.float(f.Height)
		v := [4]C.x5_world_vertex{{0, 0, 0, 0, 1}, {x, 0, 1, 0, 1}, {x, y, 1, 1, 1}, {0, y, 0, 1, 1}}
		idx := [6]C.int32_t{0, 1, 2, 0, 2, 3}
		if C.x5_canvas_batch(c.draw, nil, &v[0], 4, &idx[0], 6, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
	}

	plot := float64(h.PlotSize())
	size := h.PlotGrid()

	a, b, d := f.Ray(0, 0), f.Ray(float64(f.Width), 0), f.Ray(0, float64(f.Height))
	eye := f.Eye
	parallel := 0.
	if f.Orthographic {
		parallel = 1
		for i := range eye {
			eye[i] += f.Left*f.Right[i] + f.Top*f.Up[i]
			b[i] = a[i] + f.Right[i]*(f.RightEdge-f.Left)/plot
			d[i] = a[i] + f.Up[i]*(f.Bottom-f.Top)/plot
		}
	}
	for _, u := range []struct {
		name string
		v    float64
	}{
		{"parallel_view", parallel}, {"eye_x", float64(size.X)/2 + eye[0]/plot}, {"eye_y", float64(size.Y)/2 - eye[1]/plot}, {"eye_z", eye[2] / plot},
		{"ray_x", a[0]}, {"ray_y", -a[1]}, {"ray_z", a[2]},
		{"dx_x", b[0] - a[0]}, {"dx_y", a[1] - b[1]}, {"dx_z", b[2] - a[2]},
		{"dy_x", d[0] - a[0]}, {"dy_y", a[1] - d[1]}, {"dy_z", d[2] - a[2]},
		{"fog_plane", float64(h.WaterElevation() / h.PlotSize())}, {"near_t", f.Near / plot}, {"far_t", f.Far / plot},
	} {
		if err := canvasNumber(c.draw, u.name, u.v); err != nil {
			return err
		}
	}
	c.frame, c.grid = f, h
	return nil
}

func (l *Land) ApplyCloudFog(enabled bool) (err error) {
	if !enabled {
		l.inheritedFog = cloudHistory{}
	}
	if !enabled && l.clouds == nil {
		return l.setCloudGround(false)
	}
	if err = l.window.check(); err != nil {
		return err
	}
	if !enabled || l.capture != nil || l.source == nil || l.source.IsCaptureFog() || l.source.Fog().FogMode() == presentation.FogOfWarOff || l.mapped == nil || l.mapped.frame == nil || l.units == nil {
		return l.clearCloudFog()
	}
	if l.clouds != nil && l.clouds.parent != l.units.port {
		if err = l.clearCloudFog(); err != nil {
			return err
		}
	}
	if l.clouds == nil {
		execution, e := l.window.VertexExecutionState()
		if e != nil {
			return e
		}
		c := &cloudLayer{parent: l.units.port}
		if execution.Backend == RendererCompatibility {
			c.classic = true
			l.clouds = c
			return nil
		}
		l.clouds = c
		c.history, l.inheritedFog = l.inheritedFog, cloudHistory{}
	}
	c := l.clouds
	if c.classic {
		return l.setCloudGround(false)
	}
	grid, _ := l.source.LightingSource()
	v := l.source.Fog()
	if grid == nil || v == nil || grid.PlotGrid() != v.Size() {
		return errors.New("cloud mask does not match applied WORLD grid")
	}
	if err = c.bindMask(l, v, grid); err != nil {
		return errors.Join(err, l.clearCloudFog())
	}
	if err = l.setCloudGround(true); err != nil {
		return errors.Join(err, l.clearCloudFog())
	}
	return nil
}

func newPlotMask(w *Window, size image.Point, data []byte) (*C.x5_texture, error) {
	var failure C.x5_win_error

	mask := C.x5_texture_dds(w.native, (*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(len(data)), C.uint32_t(size.X), C.uint32_t(size.Y), 5, 0, &failure)
	if mask == nil {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	return mask, nil
}

func cloudQuads() plotGeometry {
	g := screenQuad()
	n := len(g.point)
	g.point = append(g.point, g.point...)
	g.uv = append(g.uv, g.uv...)
	for i := range n {
		g.point[i][2] = 1
	}
	for _, index := range g.indices {
		g.indices = append(g.indices, index+int32(n))
	}
	return g
}

func (l *Land) buildCloudMesh(c *cloudLayer, edges []cloudEdge) error {
	g, err := l.cloudGeometry(edges)
	if err != nil {
		return err
	}
	if c.draw != nil {
		c.draw.release(l.window, true)
	}
	s := scene{w: l.window}
	c.draw = &spatialFigure{parts: []spatialPart{{node: s.add(c.parent, "MeshInstance3D")}}}
	part := &c.draw.parts[0]
	s.set(part.node, "set_layer_mask", mappedOverlayLayer)
	s.set(part.node, "set_cast_shadows_setting", 0)
	if s.err != nil {
		return s.err
	}
	code := strings.Replace(cloudFogShader, "void vertex()", spatialDisplayRGB+"\nvoid vertex()", 1)
	if err := l.uploadPlotMesh(part, g, cachedTexture{}, code); err != nil {
		return err
	}
	var failure C.x5_win_error
	if C.x5_screen_space_mesh(part.mesh, unsafe.Pointer(part.node), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}

	s.set(part.material, "set_render_priority", groundAnnotationPriority(-125, true)+1)
	return s.err
}
