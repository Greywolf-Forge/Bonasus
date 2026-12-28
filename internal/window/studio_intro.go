//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"time"
	"unsafe"

	"bonasusx5/media/greywolf-forge"
)

type StudioIntro struct {
	active, skipped bool
}

func (s *StudioIntro) Input(v GroundEvent) bool {
	if !s.active {
		return false
	}
	if !v.Pressed && (v.Button >= 1 && v.Button <= 3 || v.Key == "KB_ESCAPE" ||
		v.Key == "KB_SPACE" || v.Key == "KB_RETURN" || v.Key == "KB_NUMPADENTER") {
		s.skipped = true
	}
	return true
}

func (s *StudioIntro) Play(w *Window) error {
	if err := w.check(); err != nil {
		return err
	}
	var parent unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_scene_parent(w.native, &parent, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	scene := scene{w: w}
	root := scene.add(nodeRef(parent), "ColorRect")
	if root != nil {
		defer C.x5_scene_destroy(w.native, unsafe.Pointer(root))
	}
	scene.set(root, "set_color", rgba{0, 0, 0, 1})
	scene.set(root, "set_mouse_filter", 2)
	scene.set(root, "set_anchors_and_offsets_preset", 15)
	image := scene.add(root, "TextureRect")
	scene.set(image, "set_expand_mode", 1)
	scene.set(image, "set_stretch_mode", 5)
	scene.set(image, "set_mouse_filter", 2)
	scene.set(image, "set_anchors_and_offsets_preset", 15)
	if scene.err != nil {
		return scene.err
	}
	*s = StudioIntro{active: true}
	defer func() { s.active = false }()
	p := w.startVideo(forge.Name, forge.Open)
	p.refs++
	defer p.release()
	control := videoControl{player: p, image: image}
	tick := time.NewTicker(time.Second / 60)
	defer tick.Stop()

	timeout := time.NewTimer(forge.Duration + 3*time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-timeout.C:
			fmt.Fprintln(os.Stderr, "Studio intro timed out")
			return nil
		case now := <-tick.C:
			first := p.frames == 0
			if err := control.advance(w, now); err != nil {
				fmt.Fprintf(os.Stderr, "Studio intro unavailable: %v\n", err)
				return nil
			}
			closed, err := w.Step()
			if err != nil {
				return err
			}
			if closed {
				return ErrClosed
			}
			if s.skipped {
				fmt.Fprintf(os.Stderr, "Studio intro skipped at frame %d\n", p.lastFrame)
				return nil
			}
			if first && p.frames == 1 {
				fmt.Fprintf(os.Stderr, "Studio intro %s: %dx%d audio=%t\n", p.source, p.info.Width, p.info.Height, p.voice != nil)
			}
			if p.eof && !now.Before(p.epoch.Add(p.info.Duration)) && (p.voice == nil || p.voice.State().Drained) {
				fmt.Fprintf(os.Stderr, "Studio intro complete: decoded=%d presented=%d skipped=%d elapsed=%s\n", p.decoded, p.frames, p.skipped, now.Sub(p.epoch))
				return nil
			}
		}
	}
}
