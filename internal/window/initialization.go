//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
#include "texture.h"
*/
import "C"

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/nap"
	"errors"
	"unsafe"
)

func (b *LoadingBackground) ShowInitialization(w *Window, catalog *assets.Catalog) error {
	if err := b.Close(); err != nil {
		return err
	}
	if err := w.Clear(0, 0, 0); err != nil {
		return err
	}
	file, src, err := catalog.OpenUI("res/CivIV-INIT.bmp")
	if err != nil {
		return err
	}
	bmp, err := nap.DecodeCanvasBMP(file, src.Size)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	width, height := int(bmp.MipMaps[0].Width), int(bmp.MipMaps[0].Height)
	texture, err := textureBytes(w, bmp.Pixels, width, height, 4)
	if err != nil {
		return err
	}
	defer C.x5_texture_drop(texture)
	var parent unsafe.Pointer
	var fail C.x5_win_error
	if C.x5_scene_parent(w.native, &parent, &fail) == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	s := scene{w: w}
	b.window = w
	b.root = s.add(nodeRef(parent), "TextureRect")
	s.set(b.root, "set_mouse_filter", 2)
	s.set(b.root, "set_expand_mode", 1)
	s.set(b.root, "set_anchors_and_offsets_preset", 8)
	for i, offset := range []float64{-float64(width) / 2, -float64(height) / 2, float64(width) / 2, float64(height) / 2} {
		s.set(b.root, "set_offset", i, offset)
	}
	if s.err != nil {
		return errors.Join(s.err, b.Close())
	}
	if C.x5_texture_bind(w.native, unsafe.Pointer(b.root), texture, &fail) == 0 {
		return errors.Join(errors.New(C.GoString(&fail.text[0])), b.Close())
	}
	label := s.add(b.root, "Label")
	s.set(label, "set_mouse_filter", 2)
	s.set(label, "set_horizontal_alignment", 1)
	s.set(label, "set_vertical_alignment", 1)

	s.set(label, "set_position", vec2{.2 * float32(width), .66 * float32(height)})
	s.set(label, "set_size", vec2{.6 * float32(width), .12 * float32(height)})
	s.set(label, "set_text", "Init Python")
	if s.err != nil {
		return errors.Join(s.err, b.Close())
	}
	return nil
}
