//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
*/
import "C"
import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bytes"
	"errors"
	"fmt"
	"image"
	"math"
	"unsafe"
)

func imageSlot(value, extent float32, inner bool) float32 {
	a := math.Abs(float64(value))
	if math.Abs(a-1) < .005 || inner && math.Abs(a-.5) < .005 {
		return float32(math.Copysign(float64(extent*.5), float64(value)))
	}
	return value
}
func (s *scene) imageBackground(parent nodeRef, path string, w, h float32, report *SceneReport) error {
	c := &s.w.textures
	if c.catalog == nil {
		return errors.New("no graph InterfaceArt source")
	}
	model := c.screenImages[path]
	if model == nil {
		var err error
		model, err = nap.LoadRest(c.catalog, path)
		if err != nil {
			return err
		}
		if c.screenImages == nil {
			c.screenImages = make(map[string]*nap.RestModel)
		}
		c.screenImages[path] = model
	}
	var interior bool
	for _, sh := range model.Shapes {
		if sh.Hidden || sh.Name != "Interior" && sh.Name != "Border" {
			continue
		}
		inside := sh.Name == "Interior"
		interior = interior || inside
		d := sh.Data
		if sh.Material == nil || sh.Texturing == nil || len(sh.Texturing.Textures) == 0 || len(sh.TextureFiles) == 0 || sh.TextureFiles[0] == "" || sh.Shader != "" || sh.Bones != 0 {
			return fmt.Errorf("unsupported Image surface %s/%s", path, sh.Name)
		}
		tex := sh.Texturing.Textures[0]
		if !tex.Enabled || tex.HasTransform || int(tex.UVSet) >= len(d.UVSets) || sh.Texturing.ApplyMode != 2 || tex.Clamp != 3 || tex.Filter != 2 || sh.Alpha != nil && sh.Alpha.Flags != 4333 {
			return fmt.Errorf("unsupported Image material %s/%s", path, sh.Name)
		}
		uv := d.UVSets[tex.UVSet]
		if len(uv) != len(d.Vertices) {
			return errors.New("invalid image UV stream")
		}
		vertices := make([]vec2, len(d.Vertices))
		for i, p := range d.Vertices {
			corner := inside || math.Abs(math.Abs(float64(p.X))-.5) < .005 && math.Abs(math.Abs(float64(p.Z))-.5) < .005
			vertices[i] = vec2{imageSlot(p.X, w, corner) + w*.5*sh.LocalTranslation.X, -imageSlot(p.Z, h, corner) - h*.5*sh.LocalTranslation.Z}
		}
		t, e := s.w.loadModelTexture(path, sh.TextureFiles[0])
		if e != nil {
			return e
		}
		report.Textures = append(report.Textures, t.info)
		for k := 0; k < len(d.TriangleIndices); k += 3 {
			ids := d.TriangleIndices[k : k+3]
			a, b, c := vertices[ids[0]], vertices[ids[1]], vertices[ids[2]]
			if (b.X-a.X)*(c.Y-a.Y) == (b.Y-a.Y)*(c.X-a.X) {
				continue
			}
			var xy, coords [6]C.float
			for j, id := range ids {
				p := vertices[id]
				xy[j*2], xy[j*2+1] = C.float(p.X), C.float(p.Y)
				coords[j*2], coords[j*2+1] = C.float(uv[id].X*float32(t.info.Width)), C.float(uv[id].Y*float32(t.info.Height))
			}
			poly := s.add(parent, "Polygon2D")
			s.set(poly, "set_texture_filter", 4)
			s.set(poly, "set_texture_repeat", 2)
			color := sh.Material.Emissive
			s.set(poly, "set_color", rgba{color.X, color.Y, color.Z, sh.Material.Alpha})
			if s.err != nil {
				return s.err
			}
			var f C.x5_win_error
			if C.x5_polygon_triangle(s.w.native, unsafe.Pointer(poly), t.ref, &xy[0], &coords[0], &f) == 0 {
				return errors.New(C.GoString(&f.text[0]))
			}
		}
	}
	if !interior {
		return fmt.Errorf("Image %q has no Interior geometry", path)
	}
	return nil
}
func (s *scene) drawGraph(parent nodeRef, key gfc.PaintTarget, v gfc.ScreenWidget, report *SceneReport) (nodeRef, error) {

	clear, err := s.w.sourceRendererClear.snapshot()
	if err != nil {
		return nil, err
	}
	root := s.add(parent, "ColorRect")
	c := clear.rgba
	s.set(root, "set_color", rgba{c[0], c[1], c[2], c[3]})
	s.set(root, "set_mouse_filter", 2)
	s.set(root, "set_clip_contents", true)
	view := &graphView{root: root}
	if s.tree.graphs == nil {
		s.tree.graphs = make(map[gfc.PaintTarget]*graphView)
	}
	s.tree.graphs[key] = view
	g := v.Graph
	w, h := g.Bounds[2], g.Bounds[3]
	if w <= 0 || h <= 0 {
		return root, nil
	}
	if e := s.imageBackground(root, v.Art, w, h, report); e != nil {
		return root, e
	}
	if w > 30 && h > 30 {
		view.plot = s.add(root, "Control")
		s.set(view.plot, "set_mouse_filter", 2)
		s.set(view.plot, "set_position", vec2{15, 15})
		s.set(view.plot, "set_size", vec2{w - 30, h - 30})
		view.layers = make(map[int]graphTexture)
	}
	for axis := range g.Label {
		n := s.add(root, "RichTextLabel")
		s.set(n, "set_use_bbcode", true)
		s.set(n, "set_mouse_filter", 2)
		s.set(n, "set_scroll_active", false)
		s.set(n, "set_fit_content", true)
		s.set(n, "set_autowrap_mode", 0)
		s.set(n, "add_theme_font_size_override", "normal_font_size", s.w.captionSize())
		view.labels[axis] = n
		if axis == 0 {
			s.set(n, "set_size", vec2{w, 0})
			s.set(n, "set_position", vec2{0, h - 15})
		} else {
			s.set(n, "set_size", vec2{h, 0})
			s.set(n, "set_position", vec2{-h / 2, h / 2})
			s.set(n, "set_pivot_offset", vec2{h / 2, 0})
			s.set(n, "set_rotation", float64(-math.Pi/2))
		}
	}
	return root, view.paint(s, g)
}

type graphView struct {
	root   nodeRef
	labels [2]nodeRef
	plot   nodeRef
	layers map[int]graphTexture
	shown  *gfc.Graph
}

type graphTexture struct {
	node nodeRef
	img  *image.NRGBA
}

func (view *graphView) paint(s *scene, g *gfc.Graph) error {
	if view.plot != nil && !g.SameRaster(view.shown) {
		grid, err := g.GridImage()
		if err != nil {
			return err
		}
		order := 0
		for i := 0; i < g.LayerCount(); i++ {
			img := g.LayerImage(i)
			if err = view.texture(s, i, order, img); err != nil {
				return err
			}
			if img != nil {
				order++
			}
		}
		if err = view.texture(s, -1, order, grid); err != nil {
			return err
		}
	}
	if view.shown == nil || view.shown.Label != g.Label {
		view.setLabels(s, g)
	}
	if s.err == nil {
		view.shown = g
	}
	return s.err
}

func (view *graphView) texture(s *scene, id, order int, img *image.NRGBA) error {
	old := view.layers[id]
	if img == old.img {
		return nil
	}
	if img == nil {
		s.w.destroySceneNode(old.node)
		delete(view.layers, id)
		return nil
	}
	if old.img != nil && bytes.Equal(old.img.Pix, img.Pix) {
		view.layers[id] = graphTexture{old.node, img}
		return nil
	}
	var f C.x5_win_error
	ref := C.x5_texture_dds(s.w.native, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(img.Pix))), C.size_t(len(img.Pix)), C.uint32_t(img.Rect.Dx()), C.uint32_t(img.Rect.Dy()), 5, 0, &f)
	if ref == nil {
		return errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_texture_drop(ref)
	n := old.node
	if n == nil {
		n = s.add(view.plot, "TextureRect")
		s.set(n, "set_mouse_filter", 2)
		s.set(n, "set_expand_mode", 1)
		s.set(n, "set_anchors_and_offsets_preset", 15)
		s.set(n, "set_texture_filter", 2)
		s.set(view.plot, "move_child", n, order)
	}
	if s.err == nil && C.x5_texture_bind(s.w.native, unsafe.Pointer(n), ref, &f) == 0 {
		s.err = errors.New(C.GoString(&f.text[0]))
	}
	if s.err != nil {
		if old.node == nil {
			s.w.destroySceneNode(n)
		}
		return s.err
	}
	view.layers[id] = graphTexture{n, img}
	return nil
}

func (view *graphView) setLabels(s *scene, g *gfc.Graph) {
	for axis, node := range view.labels {
		if node != nil {
			s.setCaption(node, g.Label[axis], 4)
			s.set(node, "set_visible", g.Label[axis] != "")
		}
	}
}

func (view *graphView) valid(s *scene, g *gfc.Graph, class func(nodeRef, string) bool) bool {
	if view == nil || !class(view.root, "ColorRect") {
		return false
	}
	if g.Bounds[2] <= 0 || g.Bounds[3] <= 0 {
		return true
	}
	for _, n := range view.labels {
		if !class(n, "RichTextLabel") || s.borrowedNode(n, "get_parent") != view.root {
			return false
		}
	}
	if g.Bounds[2] > 30 && g.Bounds[3] > 30 {
		if !class(view.plot, "Control") || s.borrowedNode(view.plot, "get_parent") != view.root || s.integer(view.plot, "get_child_count") != len(view.layers) {
			return false
		}
		for _, layer := range view.layers {
			if !class(layer.node, "TextureRect") || s.borrowedNode(layer.node, "get_parent") != view.plot {
				return false
			}
		}
	}
	return true
}
