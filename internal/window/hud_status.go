//go:build libgodot && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"image"

	"bonasusx5/internal/gametext"
)

type HUDStatus struct {
	Timer, Center string
	Font          *gametext.BitmapBank
}

type hudStatusLayer struct {
	root          nodeRef
	art           canvasActor
	value         HUDStatus
	width, height int
}

func (v HUDStatus) layout() (glyphBatch, error) {
	var batch glyphBatch
	if v.Timer == "" && v.Center == "" {
		return batch, nil
	}
	if v.Font == nil || v.Font.Font == nil || v.Font.Font.Atlas == nil || v.Font.SHA == "" {
		return batch, errors.New("HUD status requires the active GameFont atlas")
	}
	if v.Timer != "" {
		run, err := v.Font.Font.RightAligned(v.Timer)
		if err != nil {
			return batch, err
		}
		batch.add(run, 1010.5, -73.5, 1)
	}
	if v.Center != "" {
		run, err := v.Font.Font.Centered(v.Center)
		if err != nil {
			return batch, err
		}
		batch.add(run, 512.5, -553.5, 1)
	}
	return batch, nil
}

func (t *DialogTree) ShowHUDStatus(v HUDStatus, width, height int) error {
	h := &t.hudStatus
	empty := v.Timer == "" && v.Center == ""
	if empty && h.root == nil {
		return nil
	}
	if !t.alive() || t.window.gui != t || width <= 0 || height <= 0 {
		return errors.New("HUD status requires the active GFC viewport")
	}
	if h.value == v && h.width == width && h.height == height {
		return nil
	}
	batch, err := v.layout()
	if err != nil {
		return err
	}
	s := scene{w: t.window, tree: t}
	if h.root == nil {
		h.root = s.add(t.root, "Control")
		s.set(h.root, "set_mouse_filter", 2)
		s.set(t.root, "move_child", h.root, min(1, len(t.window.screenRoots)))
	}
	s.set(h.root, "set_scale", vec2{float32(width) / 1024, float32(height) / 768})
	if s.err != nil {
		return s.err
	}
	var next canvasActor
	if !empty {
		texture, err := s.w.bitmapTexture("city-ffont:"+v.Font.SHA, []*image.NRGBA{v.Font.Font.Atlas})
		if err != nil {
			return err
		}
		next.node = h.root
		if err = s.w.canvasBatch(&next, texture, batch.vertices, batch.colors, batch.indices, 0, false); err != nil {
			return errors.Join(err, next.release(nil))
		}
	}
	err = h.art.release(nil)
	h.art, h.value, h.width, h.height = next, v, width, height
	return err
}
