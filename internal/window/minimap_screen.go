//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
#include "pointer.h"
*/
import "C"
import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/minimap"
	"errors"
	"image"
	"runtime/cgo"
	"unsafe"
)

type mapTexture struct {
	ref   *C.x5_rgba_surface
	users int
}

func (m *screenMinimap) release() {
	if m.texture != nil {
		m.texture.users--
		if m.texture.users == 0 {
			C.x5_rgba_end(m.texture.ref)
		}
		m.texture = nil
	}
}

type screenMinimap struct {
	handle      uint64
	texture     *mapTexture
	node        nodeRef
	source      gfc.Minimap
	pixels      *image.NRGBA
	sampler     minimap.Sampler
	last        minimap.Composite
	initialized bool
	viewport    *minimap.Viewport
	outlines    []minimap.Outline
	strokes     []nodeRef
}

func (s *scene) addMinimap(parent nodeRef, handle uint64, src gfc.Minimap) nodeRef {
	if src.Hidden || src.Grid() == (image.Point{}) {
		return nil
	}
	bounds := src.Bounds
	pos := vec2{bounds[0], bounds[2]}
	var root nodeRef
	if s.tree.signal != 0 || src.External {
		control := s.add(parent, "Control")
		s.set(control, "set_position", pos)
		s.set(control, "set_size", vec2{bounds[1] - bounds[0], bounds[3] - bounds[2]})
		root = control
		if s.tree.signal == 0 {
			s.set(control, "set_mouse_filter", 2)
		} else {
			s.set(control, "set_mouse_filter", 0)
			var fail C.x5_win_error
			if !s.checkNativeGuard() {
				return nil
			}
			if C.x5_minimap_pointer(s.w.native, unsafe.Pointer(control), C.uintptr_t(s.tree.signal), C.uint64_t(handle), &fail) == 0 {
				s.err = errors.New(C.GoString(&fail.text[0]))
				return nil
			}
		}
		parent = control
		pos = vec2{}
	}
	n := s.add(parent, "TextureRect")
	if root == nil {
		root = n
	}
	s.set(n, "set_expand_mode", 1)
	s.set(n, "set_mouse_filter", 2)
	s.set(n, "set_position", pos)
	s.set(n, "set_size", vec2{src.Bounds[1] - src.Bounds[0] - 1, src.Bounds[3] - src.Bounds[2] - 1})
	s.set(n, "set_texture_filter", 1)

	if !s.checkNativeGuard() {
		return nil
	}
	m := &screenMinimap{handle: handle, node: n, source: src}
	if previous := s.w.gui; previous != nil {
		for _, p := range previous.maps {
			if p.handle == handle && p.texture != nil && p.last.Base == src.Base() {
				var failure C.x5_win_error
				if C.x5_rgba_bind(s.w.native, unsafe.Pointer(n), p.texture.ref, &failure) == 0 {
					s.err = errors.New(C.GoString(&failure.text[0]))
					return nil
				}
				m.texture = p.texture
				m.texture.users++
				m.last = p.last
				m.initialized = true
				break
			}
		}
	}
	s.tree.maps = append(s.tree.maps, m)
	if s.err == nil {
		s.err = m.update(s.w)
	}
	return root
}
func (m *screenMinimap) update(w *Window) error {
	src := m.source
	base, frame := src.Base(), src.Frame()
	if base == nil || frame == nil {
		return nil
	}
	sample := minimap.Composite{Base: base, Frame: frame, Section: src.Section, Size: image.Pt(int(src.Bounds[1]-src.Bounds[0]), int(src.Bounds[3]-src.Bounds[2])), Mode: int(src.Mode), Linear: w.textures.catalog.MinimapLinear()}
	if err := m.publish(w, sample); err != nil {
		return err
	}
	return m.drawViewport(w, src.Viewport())
}

func (m *screenMinimap) drawViewport(w *Window, viewport *minimap.Viewport) error {
	if m.viewport == viewport {
		return nil
	}
	b := m.source.Bounds
	m.outlines = viewport.Outlines(m.source.Section, b[1]-b[0], b[3]-b[2], m.outlines)
	s := scene{w: w}
	i := 0
	draw := func(points [][2]float32, closePath bool) error {
		if i == len(m.strokes) {
			if i == 0 {
				s.set(m.node, "set_clip_contents", true)
			}
			n := s.add(m.node, "Line2D")
			s.set(n, "set_default_color", rgba{1, 1, 1, 1})
			s.set(n, "set_width", 1.0)
			if s.err != nil {
				return s.err
			}
			m.strokes = append(m.strokes, n)
		}
		n := m.strokes[i]
		s.set(n, "clear_points")
		for _, p := range points {
			s.set(n, "add_point", vec2{p[0], p[1]})
		}
		if closePath {
			s.set(n, "add_point", vec2{points[0][0], points[0][1]})
		}
		s.set(n, "set_visible", true)
		i++
		return s.err
	}
	for _, outline := range m.outlines {
		if err := draw(outline.Box[:], true); err != nil {
			return err
		}
		if outline.Heading {
			if err := draw(outline.Arrow[:], false); err != nil {
				return err
			}
		}
	}
	for ; i < len(m.strokes); i++ {
		s.set(m.strokes[i], "set_visible", false)
	}
	if s.err == nil {
		m.viewport = viewport
	}
	return s.err
}

func (m *screenMinimap) publish(w *Window, sample minimap.Composite) error {
	if m.initialized && sample == m.last {
		return nil
	}
	img, err := m.sampler.ImageInto(sample, m.pixels)
	if err != nil {
		return err
	}
	data := (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(img.Pix)))
	count := C.size_t(len(img.Pix))
	var failure C.x5_win_error

	if m.texture != nil && m.texture.users == 1 && m.last.Size == sample.Size {
		if C.x5_rgba_update(w.native, m.texture.ref, data, count, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
	} else {
		tex := C.x5_rgba_begin(w.native, C.uint32_t(img.Rect.Dx()), C.uint32_t(img.Rect.Dy()), data, count, &failure)
		if tex == nil {
			return errors.New(C.GoString(&failure.text[0]))
		}
		if C.x5_rgba_bind(w.native, unsafe.Pointer(m.node), tex, &failure) == 0 {
			C.x5_rgba_end(tex)
			return errors.New(C.GoString(&failure.text[0]))
		}
		m.release()
		m.texture = &mapTexture{ref: tex, users: 1}
	}
	m.pixels = img
	m.last = sample
	m.initialized = true
	return nil
}

func (w *Window) UpdateMinimaps() error {
	if err := w.check(); err != nil {
		return err
	}
	return w.updateMinimaps()
}

func (w *Window) updateMinimaps() error {
	if w.gui == nil {
		return nil
	}
	for _, m := range w.gui.maps {
		if e := m.update(w); e != nil {
			return e
		}
	}
	return nil
}

//export x5_go_minimap_pointer
func x5_go_minimap_pointer(token C.uintptr_t, handle C.uint64_t, x, y C.float, drag C.int) {
	bound := cgo.Handle(token).Value().(*signalTarget)
	if !bound.alive() {
		return
	}
	for _, m := range bound.tree.maps {
		if m.handle != uint64(handle) {
			continue
		}
		b := m.source.Bounds
		if x < 0 || y < 0 || float32(x) >= b[1]-b[0] || float32(y) >= b[3]-b[2] {
			return
		}
		if drag != 0 && m.source.External {
			return
		}
		section := m.source.Section
		if m.initialized {
			section = m.last.Section
		}
		input := gfc.Input{Frame: bound.frame, Dialog: m.handle, Minimap: &gfc.MinimapPointer{Local: [2]float32{float32(x), float32(y)}, Section: section, Drag: drag != 0}}
		bound.inbox.Post(input)
		return
	}
}
