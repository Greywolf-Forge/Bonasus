//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
#include "pointer.h"
#include "texture.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/gfc/theme"
)

type staticEditPress struct {
	input     gfc.Input
	key       controlKey
	shape     staticEditShape
	validated *gfc.Frame
}
type staticEditShape struct {
	state           staticEditState
	metrics         theme.StaticEditMetrics
	font            *titleFont
	rect            [4]float32
	height, justify int32
}

func (c *staticEdit) layoutShape() (staticEditShape, error) {
	s := c.liveScene()
	if !s.checkNativeGuard() {
		return staticEditShape{}, s.err
	}
	state := c.state

	state.Offset = [2]int32{}
	state.Scroll = [2]staticEditRangeState{}
	return staticEditShape{state: state, metrics: c.metrics, font: c.font, rect: s.observedRect(c.clip), height: c.textHeight, justify: c.widget.Justify}, s.err
}
func (c *staticEdit) cancelLinkPress() {
	w := c.window

	if c.current() && w.staticLinkPress != nil && w.staticLinkPress.key == c.key {
		w.staticLinkPress = nil
	}
}
func (w *Window) staticLinkControl() *staticEdit {
	if w.staticLinkPress == nil {
		return nil
	}
	return w.staticEditControl(w.staticLinkPress.key)
}
func (w *Window) staticEditControl(key controlKey) *staticEdit {
	for _, tree := range w.staticEditTrees() {
		for _, c := range tree.staticEdits {
			if c.key == key {
				return c
			}
		}
	}
	return nil
}

func (c *staticEdit) simpleLink(ordinal int) bool {
	if !c.links.Enabled || ordinal < 0 || ordinal >= len(c.links.Links) || !c.links.Links[ordinal].Simple {
		return false
	}

	if banks := c.window.font.game.source; banks != nil {
		for _, r := range c.links.Links[ordinal].Text {
			if r <= math.MaxUint16 && banks.Small.Font.Glyphs[uint16(r)].Symbol {
				return false
			}
		}
	}
	return true
}

func (c *staticEdit) setCaption(s *scene, label nodeRef) {
	if c.document != nil && !c.contents.centeredCaption {
		s.set(label, "set_use_bbcode", false)
		s.set(label, "set_horizontal_alignment", 0)

		s.set(label, "set_text", "")
		s.set(label, "set_text", c.widget.Text)

		colorKey := "GFC_Control_Edit_Color_Text_Default"
		if c.widget.Disabled {
			colorKey = "GFC_Control_Edit_Color_Text_Disable"
		}
		color, err := c.widget.NamedStyle.Color(colorKey)
		if err != nil {
			s.err = err
			return
		}
		s.set(label, "push_color", rgba{float32(color[0]) / 255, float32(color[1]) / 255, float32(color[2]) / 255, float32(color[3]) / 255})
		s.set(label, "pop")
		return
	}
	s.set(label, "set_use_bbcode", true)
	if strings.Contains(c.widget.Text, "<img=") || len(c.links.Links) == 0 {
		s.setFaceCaption(label, c.widget.Text, staticEditJustify(c.widget.Justify), c.widget.NamedStyle)
		return
	}
	span := func(opening int) (string, string) {
		ordinal, exists := c.linkOpenings[opening]
		if !exists {
			return "", ""
		}
		color := c.linkColors[0]
		if c.widget.Disabled {
			color = c.linkColors[2]
		} else if ordinal == c.linkHover {
			color = c.linkColors[1]
		}
		before := fmt.Sprintf("[color=#%02x%02x%02x%02x][u]", color[0], color[1], color[2], color[3])
		after := "[/u][/color]"
		if c.simpleLink(ordinal) {
			token := fmt.Sprintf("gfc_link_%d", ordinal)
			before += "[url href=" + token + " underline=never tooltip=" + token + "]"
			after = "[/url]" + after
		}
		return before, after
	}

	bb, _ := caption.FormatLinked(c.widget.Text, staticEditJustify(c.widget.Justify), false, s.w.glyphForeground, s.faceSpan(c.widget.NamedStyle), span)
	s.set(label, "set_text", bb)
}

func (c *staticEdit) setLinkHover(ordinal int) {
	if ordinal == c.linkHover {
		return
	}
	c.linkHover = ordinal
	s := c.liveScene()
	c.setCaption(&s, c.label)
	if s.err != nil {
		c.fail(s.err)
	}
}

func (c *staticEdit) linkPoint(x, y float32) (int, error) {
	if math.IsNaN(float64(x)) || math.IsNaN(float64(y)) || x < 0 || y < 0 || x >= float32(c.state.Client[0]) || y >= float32(c.state.Client[1]) {
		return -1, nil
	}
	var raw *C.char
	var size C.size_t
	var failure C.x5_win_error
	if C.x5_rich_tooltip_at(c.window.native, unsafe.Pointer(c.label), C.float(x+float32(c.state.Offset[0]-c.metrics.View[0])), C.float(y+float32(c.state.Offset[1]-c.metrics.View[1])), &raw, &size, &failure) == 0 {
		return -1, errors.New(C.GoString(&failure.text[0]))
	}
	defer C.free(unsafe.Pointer(raw))
	if size == 0 {
		return -1, nil
	}
	if size > 64 {
		return -1, errors.New("unexpected StaticEdit hit metadata length")
	}
	value := C.GoStringN(raw, C.int(size))
	n, err := strconv.ParseInt(strings.TrimPrefix(value, "gfc_link_"), 10, 32)
	if err != nil || !strings.HasPrefix(value, "gfc_link_") || !c.simpleLink(int(n)) {
		return -1, errors.New("unexpected StaticEdit hit metadata")
	}
	return int(n), nil
}

func (c *staticEdit) linkReceiver() (bool, error) {
	if !c.current() || c.inputError() != nil || c.widget.Disabled || c.widget.Hidden || c.widget.HitTest == 3 || c.widget.HitTest == 4 || c.state.Pending {
		return false, nil
	}
	var active C.int
	var hover unsafe.Pointer
	var failure C.x5_win_error
	w := c.window
	if C.x5_button_window_focus(w.native, unsafe.Pointer(c.hostRoot()), &active, &failure) == 0 || C.x5_hover_control(w.native, unsafe.Pointer(c.hostRoot()), &hover, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}

	return active != 0 && nodeRef(hover) == c.clip, nil
}

func (c *staticEdit) linkPointer(event GroundEvent) bool {
	if c.document != nil {
		return false
	}
	if !event.Motion && event.Button != 1 {
		return false
	}
	if !c.current() {
		return true
	}
	if !event.Motion && !event.Pressed {

		return true
	}
	ok, err := c.linkReceiver()
	if err != nil {
		c.fail(err)
		return true
	}
	if !ok {
		c.cancelLinkPress()
		c.setLinkHover(-1)
		return true
	}
	if event.Motion && c.window.staticLinkPress != nil && c.window.staticLinkPress.key == c.key {
		return true
	}
	ordinal, err := c.linkPoint(event.X, event.Y)
	if err != nil {
		c.fail(err)
		return true
	}
	c.setLinkHover(ordinal)
	if event.Motion {
		return true
	}
	c.cancelLinkPress()
	if ordinal >= 0 {
		input := c.input
		input.Link = &gfc.LinkAddress{Ordinal: int32(ordinal)}
		if input.LinkCurrent(c.tree.frame) {
			shape, err := c.layoutShape()
			if err != nil {
				c.fail(err)
				return true
			}
			c.window.staticLinkPress = &staticEditPress{input: input, key: c.key, shape: shape, validated: c.tree.frame}
		}
	}
	s := c.liveScene()
	s.set(c.clip, "accept_event")
	if s.err != nil {
		c.fail(s.err)
	}
	return true
}

func (w *Window) checkStaticLinkCapture() error {
	press := w.staticLinkPress
	if press == nil {
		return nil
	}
	c := w.staticLinkControl()
	if c == nil || c.state.Pending {
		w.staticLinkPress = nil
		return nil
	}
	if press.validated != c.tree.frame {
		if !press.input.LinkCurrent(c.tree.frame) {
			w.staticLinkPress = nil
			return nil
		}
		press.validated = c.tree.frame
	}
	shape, err := c.layoutShape()
	if err != nil {
		return err
	}
	if shape != press.shape {
		w.staticLinkPress = nil
		return nil
	}
	var active C.int
	var failure C.x5_win_error
	if C.x5_button_window_focus(w.native, unsafe.Pointer(c.hostRoot()), &active, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if active == 0 {
		w.staticLinkPress = nil
		c.setLinkHover(-1)
	}
	return c.inputError()
}

func (w *Window) releaseStaticEditLinks(x, y float32, modifiers gfc.PointerModifiers) error {
	press := w.staticLinkPress
	c := w.staticLinkControl()
	w.staticLinkPress = nil
	if press == nil || c == nil || w.input == nil || !press.input.LinkCurrent(c.tree.frame) {
		return nil
	}
	shape, err := c.layoutShape()
	if err != nil {
		return err
	}
	if shape != press.shape {
		return nil
	}
	ok, err := c.linkReceiver()
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	ordinal, err := c.linkPoint(x-shape.rect[0], y-shape.rect[1])
	if err != nil {
		return err
	}
	if ordinal != int(press.input.Link.Ordinal) {
		return nil
	}
	input := press.input
	input.Pointer = modifiers
	w.input.Post(input)
	return nil
}
