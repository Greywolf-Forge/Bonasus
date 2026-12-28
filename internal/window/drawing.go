//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "surface.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"

	"bonasusx5/internal/gfc"
)

type lineCanvas struct {
	background nodeRef
	art        string
	texture    SceneTexture
	native     *C.x5_canvas_world
	vertices   []C.x5_world_vertex
	colors     []float32
	indices    []int32
}

func (s *scene) drawControl(parent nodeRef, owner uint64, index int, v gfc.ScreenWidget) nodeRef {
	root := s.add(parent, "Control")
	s.set(root, "set_mouse_filter", 2)
	s.set(root, "set_clip_contents", true)
	background := s.add(root, "TextureRect")
	s.set(background, "set_mouse_filter", 2)
	s.set(background, "set_expand_mode", 1)
	s.set(background, "set_stretch_mode", 0)
	s.set(background, "set_anchors_and_offsets_preset", 15)
	holder := s.add(root, "Control")
	s.set(holder, "set_mouse_filter", 2)
	s.set(holder, "set_anchors_and_offsets_preset", 15)
	if s.err != nil {
		return root
	}
	var fail C.x5_win_error
	c := &lineCanvas{background: background, native: C.x5_canvas_begin(s.w.native, unsafe.Pointer(holder), &fail)}
	if c.native == nil {
		s.err = errors.New(C.GoString(&fail.text[0]))
		return root
	}
	if s.tree.drawings == nil {
		s.tree.drawings = make(map[gfc.PaintTarget]*lineCanvas)
	}
	s.tree.drawings[gfc.PaintTarget{Owner: owner, Index: index}] = c
	s.tree.drawingOrder = append(s.tree.drawingOrder, c)
	s.err = c.paint(s, v)
	return root
}

func (c *lineCanvas) close() error {
	var fail C.x5_win_error
	if C.x5_canvas_end(c.native, &fail) == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	return nil
}
func (c *lineCanvas) flush() error {
	if len(c.indices) == 0 {
		return nil
	}
	var fail C.x5_win_error
	ok := C.x5_canvas_colored_batch(c.native, nil, unsafe.SliceData(c.vertices), (*C.float)(unsafe.Pointer(unsafe.SliceData(c.colors))), C.size_t(len(c.vertices)), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(c.indices))), C.size_t(len(c.indices)), &fail)
	c.vertices, c.colors, c.indices = c.vertices[:0], c.colors[:0], c.indices[:0]
	if ok == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	return nil
}
func (c *lineCanvas) paint(s *scene, v gfc.ScreenWidget) error {
	if c.art != v.Art {
		var texture SceneTexture
		if v.Art == "" {
			s.set(c.background, "set_texture", nodeRef(nil))
			if s.err != nil {
				return s.err
			}
		} else {
			var err error
			texture, err = s.attachButtonArt(c.background, v.Art)
			if err != nil {
				return err
			}
		}
		c.texture, c.art = texture, v.Art
	}
	var fail C.x5_win_error
	if C.x5_canvas_clear(c.native, &fail) == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	var err error
	v.Drawing.Paint(func(line gfc.DrawLine) {
		if err != nil {
			return
		}
		points, visible := line.Quad(v.Rect.Width, v.Rect.Height)
		if !visible {
			return
		}

		if len(c.indices) > math.MaxInt32-6 {
			if err = c.flush(); err != nil {
				return
			}
		}
		first := int32(len(c.vertices))
		for i := 0; i < 4; i++ {
			c.vertices = append(c.vertices, C.x5_world_vertex{x: C.float(points[2*i]), y: C.float(points[2*i+1])})
			for _, channel := range line.Color {
				c.colors = append(c.colors, float32(channel)/255)
			}
		}
		c.indices = append(c.indices, first, first+1, first+2, first, first+2, first+3)
	})
	if err != nil {
		return err
	}
	return c.flush()
}
