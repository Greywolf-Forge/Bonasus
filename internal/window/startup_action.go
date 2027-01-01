//go:build libgodot && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"context"
	"errors"
	"time"

	"bonasusx5/internal/gfc"
)

type StartupAction struct {
	Product, Target, Detail string
	Busy, Retry             string
	ConfirmOnly             bool
	Run                     func(context.Context) string
}

func (s *scene) startupAction(root nodeRef, page ChoicePage, listen func(nodeRef, string, func()), finish func(int)) (func(), func(), error) {
	a := page.Startup
	if (a.Run == nil) != a.ConfirmOnly || page.Accept == "" || page.Back == "" {
		return nil, nil, errors.New("incomplete startup prompt")
	}
	s.set(root, "set_anchors_and_offsets_preset", 15)
	rect := func(x, y, w, h int32) gfc.Rect { return gfc.Rect{X: x, Y: y, Width: w, Height: h} }
	box := func(r gfc.Rect, c rgba) {
		n := s.add(root, "ColorRect")
		s.set(n, "set_color", c)
		s.place(n, r)
	}
	const width = 600
	gold := rgba{.97, .78, .44, 1}
	white := rgba{.97, .97, .99, 1}
	dim := rgba{.76, .81, .9, 1}
	box(rect(0, 0, width, 300), rgba{.07, .11, .18, 1})
	box(rect(0, 0, width, 53), rgba{.105, .157, .24, 1})
	box(rect(0, 52, width, 1), rgba{.41, .35, .25, 1})
	label := func(r gfc.Rect, size int, text string, color rgba) nodeRef {
		n := s.add(root, "Label")
		s.set(n, "set_text", text)
		s.set(n, "add_theme_font_size_override", "font_size", size)
		s.set(n, "add_theme_color_override", "font_color", color)
		s.set(n, "set_vertical_alignment", 1)
		s.set(n, "set_mouse_filter", 2)
		s.place(n, r)
		return n
	}
	label(rect(26, 0, 296, 52), 18, a.Product, gold)
	target := label(rect(320, 0, 254, 52), 14, a.Target, dim)
	s.set(target, "set_horizontal_alignment", 2)
	label(rect(26, 69, 548, 39), 23, page.Title, white)
	label(rect(26, 114, 548, 55), 16, page.Message, white)
	status := label(rect(26, 172, 548, 49), 14, a.Detail, dim)
	button := func(x, w int32, caption string) nodeRef {
		n := s.add(root, "Button")
		s.set(n, "set_text", caption)
		s.set(n, "add_theme_font_size_override", "font_size", 16)
		s.place(n, rect(x, 235, w, 42))
		return n
	}
	cancel := button(237, 125, page.Back)
	accept := button(374, 200, page.Accept)
	s.set(accept, "add_theme_color_override", "font_color", gold)
	s.menuFocusOrder([]nodeRef{cancel, accept})
	s.set(cancel, "grab_focus")

	var result chan string
	var stop context.CancelFunc
	var next time.Time
	var dots int
	closed := false
	dismiss := func() {
		if !closed {
			closed = true
			finish(-1)
		}
	}
	listen(cancel, "pressed", dismiss)
	s.modalCancel(root, false, dismiss)
	listen(accept, "pressed", func() {
		if result != nil || closed {
			return
		}
		if a.ConfirmOnly {
			closed = true
			finish(0)
			return
		}
		ctx, cancelTask := context.WithCancel(context.Background())
		stop = cancelTask
		result = make(chan string, 1)
		s.set(accept, "set_disabled", true)
		s.set(cancel, "grab_focus")
		next = time.Time{}
		go func(ch chan<- string) { ch <- a.Run(ctx) }(result)
	})
	draw := func() {
		if result == nil || closed {
			return
		}
		select {
		case msg := <-result:
			stop()
			result = nil
			if msg == "" {
				closed = true
				finish(0)
				return
			}
			s.set(status, "set_text", msg)
			s.set(status, "add_theme_color_override", "font_color", gold)
			s.set(accept, "set_text", a.Retry)
			s.set(accept, "set_disabled", false)
		default:
			if now := time.Now(); !now.Before(next) {
				dots = dots%3 + 1
				s.set(status, "set_text", a.Busy+"..."[:dots])
				next = now.Add(400 * time.Millisecond)
			}
		}
	}
	release := func() {
		if result != nil {
			stop()
			<-result
		}
	}
	return draw, release, s.err
}
