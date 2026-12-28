//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"image"
	"math"
	"runtime/cgo"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type attachedButtonContent struct {
	geometry            theme.ButtonAttachment
	style               theme.Style
	palette             theme.ButtonCaptionPalette
	caption             *sourceButtonCaption
	visual              *buttonVisual
	control, clip, body nodeRef
	natural             image.Point
	text                bool
	fixedBounds         bool
	lastSize            image.Point
	lastState           string
	lastDown            bool
}

func (s *scene) attachedButtonText(style theme.Style, text string) ([2]int, *titleFont, error) {
	face, _, err := style.FormButtonSize()
	if err != nil {
		return [2]int{}, nil, err
	}
	font, err := s.w.titleFont(face)
	if err != nil {
		return [2]int{}, nil, err
	}
	if text == "" {
		return [2]int{}, font, nil
	}
	s.setFaceCaption(font.probe, text, 1, style)
	n := [2]int{s.integer(font.probe, "get_content_width"), s.integer(font.probe, "get_content_height")}
	if n[0] < 0 || n[1] < 0 || n[0] > math.MaxInt32 || n[1] > math.MaxInt32 {
		return n, nil, fmt.Errorf("invalid attached button text extent %v", n)
	}
	return n, font, s.err
}

func (s *scene) attachedButtonImage(w gfc.ScreenWidget, g theme.ButtonAttachment) ([2]int, error) {
	n := [2]int{int(w.ImageSize[0]), int(w.ImageSize[1])}
	fallback := g.ImageSize
	if w.Art != "" {
		info, err := s.attachButtonArt(nil, w.Art)
		if err != nil {
			return n, err
		}
		fallback = info.naturalImageSize()
	} else if (n[0] < 1 && fallback[0] < 1) || (n[1] < 1 && fallback[1] < 1) {
		layer, err := w.NamedStyle.ButtonImage("Default", false)
		if err != nil {
			return n, err
		}
		if layer != nil {
			tex, err := s.w.themeImage(*layer)
			if err != nil {
				return n, err
			}
			if int(tex.info.Width)%layer.Columns != 0 || int(tex.info.Height)%layer.Rows != 0 {
				return n, fmt.Errorf("invalid attached button image atlas")
			}
			natural := [2]int{int(tex.info.Width) / layer.Columns, int(tex.info.Height) / layer.Rows}
			for i := range fallback {
				if fallback[i] < 1 {
					fallback[i] = natural[i]
				}
			}
		}
	}
	for i := range n {
		if n[i] < 1 {
			n[i] = fallback[i]
		}
	}
	return n, nil
}

func attachedButtonGeometry(style theme.Style) (theme.ButtonAttachment, error) {
	g, err := style.AttachedButton()
	if err != nil {
		return g, err
	}

	for _, prefix := range []string{"", "Toggle", "Focus", "ToggleFocus", "Inactive", "InactiveToggle", "Winoff", "WinoffToggle"} {
		for _, suffix := range []string{"", "Press", "Rollover", "Disable"} {
			state := prefix + suffix
			if state == "" {
				state = "Default"
			}
			layer, err := style.ButtonImage(state, suffix == "Rollover")
			if err != nil {
				return g, err
			}
			if layer != nil {
				return g, fmt.Errorf("attached button theme foreground requires separate content qualification: %s/%s", style.Name, state)
			}
		}
	}
	return g, nil
}

func (c *attachedButtonContent) mountClip(s *scene) {
	c.clip = s.add(c.control, "Control")
	s.set(c.clip, "set_mouse_filter", 2)
	s.set(c.clip, "set_clip_contents", true)
}

func (c *attachedButtonContent) mountArt(s *scene, art string) (SceneTexture, error) {
	c.body = s.add(c.clip, "TextureRect")
	s.set(c.body, "set_mouse_filter", 2)
	s.set(c.body, "set_expand_mode", 1)
	s.set(c.body, "set_stretch_mode", 0)
	return s.attachButtonArt(c.body, art)
}

func (s *scene) drawAttachedButton(parent nodeRef, scr gfc.Screen, index int, w gfc.ScreenWidget, natural [2]int, report *SceneReport, signal cgo.Handle) (nodeRef, *attachedButtonContent, error) {
	g, err := attachedButtonGeometry(w.NamedStyle)
	if err != nil {
		return nil, nil, err
	}
	palette, err := w.NamedStyle.ButtonCaptionPalette()
	if err != nil {
		return nil, nil, err
	}
	node := s.add(parent, "Button")
	s.set(node, "set_flat", true)
	content := &attachedButtonContent{geometry: g, style: w.NamedStyle, palette: palette, control: node, natural: image.Pt(natural[0], natural[1]), text: w.Kind == "ActionText"}
	content.mountClip(s)
	if content.text {
		_, font, err := s.attachedButtonText(w.NamedStyle, w.Text)
		if err != nil {
			return nil, nil, err
		}
		if err := content.setCaption(s, w.Text, font); err != nil {
			return nil, nil, err
		}
	} else {
		s.set(node, "set_toggle_mode", true)
		s.set(node, "set_pressed_no_signal", w.Checked)
		if w.Art != "" {
			info, err := content.mountArt(s, w.Art)
			if err != nil {
				return nil, nil, err
			}
			report.Textures = append(report.Textures, info)
		}
		if w.HighlightArt != "" {
			hilite := s.add(node, "TextureRect")
			s.set(hilite, "set_mouse_filter", 2)
			s.set(hilite, "set_expand_mode", 1)
			s.set(hilite, "set_stretch_mode", 0)
			info, err := s.attachButtonArt(hilite, w.HighlightArt)
			if err != nil {
				return nil, nil, err
			}
			report.Textures = append(report.Textures, info)

			s.place(hilite, gfc.Rect{Width: w.ImageSize[0], Height: w.ImageSize[1]})
			s.set(hilite, "set_visible", w.Checked)
			s.connectControl(node, "toggled", hilite, "set_visible")
		}
	}
	s.listen(node, scr.Handle(), index, "Button", signal)
	return node, content, s.err
}

func (c *attachedButtonContent) setCaption(s *scene, text string, font *titleFont) error {
	prepared, err := s.prepareSourceButtonCaption(c.style, text)
	if err != nil {
		return err
	}
	if c.caption == nil {
		c.caption = &sourceButtonCaption{}
	}
	c.caption.install(s, c.clip, font, prepared)
	c.body = c.caption.text
	s.set(c.control, "set_accessibility_name", prepared.plain)
	c.lastState = ""
	return s.err
}
func (c *attachedButtonContent) refreshNow(s *scene) error {
	if !c.text {
		return s.err
	}
	if c.visual == nil {
		return fmt.Errorf("missing attached caption paint owner")
	}
	c.visual.refresh(s, c.visual.windowActive)
	return s.err
}

func (c *attachedButtonContent) refresh(s *scene, state string, stateIndex int, rollover, down bool) error {
	r := s.observedRect(c.control)
	size := image.Pt(int(r[2]), int(r[3]))
	if c.lastState == state && c.lastSize == size && c.lastDown == down {
		return s.err
	}
	clip, body, err := c.geometry.Place(size, c.natural, c.text, down)
	if err != nil {
		return err
	}
	s.place(c.clip, gfc.Rect{X: int32(clip.Min.X), Y: int32(clip.Min.Y), Width: int32(max(0, clip.Dx())), Height: int32(max(0, clip.Dy()))})
	if c.body != nil {
		body = body.Sub(clip.Min)
		if c.text {
			if c.caption == nil {
				return fmt.Errorf("missing source attached caption")
			}
			c.caption.place(s, body)
			p, err := c.palette.Resolve(stateIndex, rollover)
			if err != nil {
				return err
			}
			if err = c.caption.paint(s, p, stateIndex%4 == 2); err != nil {
				return err
			}
		} else {
			s.place(c.body, gfc.Rect{X: int32(body.Min.X), Y: int32(body.Min.Y), Width: int32(max(0, body.Dx())), Height: int32(max(0, body.Dy()))})
		}
	}
	c.lastState, c.lastSize, c.lastDown = state, size, down
	return s.err
}
