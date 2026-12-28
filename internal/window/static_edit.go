//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "font.h"
#include "pointer.h"
#include "gfc_signal.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/gfc/theme"
)

type staticEditState struct {
	Full, Client, Content, Offset [2]int32
	Scroll                        [2]staticEditRangeState
	Bars                          gfc.StaticEditPresence
	Pending                       bool
}
type staticEdit struct {
	window            *Window
	document          *staticDocument
	contents          *staticDocumentContents
	bindings          []cgo.Handle
	nativeReport      SceneReport
	input             gfc.Input
	links             caption.LinkDocument
	linkOpenings      map[int]int
	linkColors        [3][4]uint8
	linkHover         int
	tree              *DialogTree
	widget            gfc.ScreenWidget
	key               controlKey
	root, clip, label nodeRef
	bar               [2]nodeRef
	arrows            [2][2]*staticEditArrow
	middle            [2]*staticEditMiddle
	metrics           theme.StaticEditMetrics
	font              *titleFont
	state             staticEditState
	providerWidth     int32
	textHeight        int32
}

func (w *Window) staticEditInkX(font *titleFont) (int32, error) {
	if font.inkX != nil {
		return *font.inkX, nil
	}
	code := C.uint32_t('X')
	var rows *C.x5_outline_glyph
	var limit C.int
	var failure C.x5_win_error
	raw := font.sourceData
	batch := C.x5_font_outlines(w.native, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(raw))), C.size_t(len(raw)), C.int(font.sourceIndex), C.int(font.face.info.Face.Size), C.int(font.metrics.Height()), C.int(font.metrics.Descent), font.face.synthesis.flags(), &code, 1, &rows, &limit, &failure)
	if batch == nil {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_outlines_drop(batch)
	if rows == nil || rows.mapped == 0 {
		return 0, fmt.Errorf("StaticEdit class font has no qualified X glyph")
	}
	width := int32(rows.width)
	if width < 0 {
		return 0, fmt.Errorf("StaticEdit glyph ink width is negative")
	}
	font.inkX = &width
	return width, nil
}

func (s *scene) staticEditQueries(screen uint64, v gfc.ScreenWidget) (preferred, minimum [2]int, err error) {
	m, e := v.NamedStyle.StaticEditMetrics()
	if e != nil {
		return preferred, minimum, e
	}
	face, e := v.NamedStyle.EditFont()
	if e != nil {
		return preferred, minimum, e
	}
	font, e := s.w.titleFont(face)
	if e != nil {
		return preferred, minimum, e
	}
	ink, e := s.w.staticEditInkX(font)
	if e != nil {
		return preferred, minimum, e
	}
	bars := gfc.StaticEditPresence{}
	if s.tree != nil {
		if p, ok := s.tree.scrollPositions[controlKey{screen, v.Allocation()}]; ok && p.edit != nil {
			bars = p.edit.Bars
		}
	}
	q1, q2, e := m.FullQueries(ink, font.metrics.Height(), font.metrics.MaxWidth, bars.Horizontal, bars.Vertical)
	for i := range 2 {
		preferred[i] = int(q1[i])
		minimum[i] = int(q2[i])
	}
	return preferred, minimum, e
}

func staticEditJustify(raw int32) int32 {
	if raw&1 != 0 {
		return 1
	}
	if raw&2 != 0 {
		return 2
	}
	if raw&4 != 0 {
		return 4
	}
	return 1
}

func (c *staticEdit) signal(s *scene, node nodeRef, name string, callback func(int32)) {
	if s.err != nil {
		return
	}
	h := cgo.NewHandle(callback)
	c.keepSignal(h)
	signal := C.CString(name)
	defer C.free(unsafe.Pointer(signal))
	var fail C.x5_win_error
	if C.x5_scene_listen(s.w.native, unsafe.Pointer(node), signal, C.uintptr_t(h), 0, 0, &fail) == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
	}
}

func (s *scene) drawStaticEdit(parent nodeRef, scr gfc.Screen, index int, v gfc.ScreenWidget) (nodeRef, error) {
	m, e := v.NamedStyle.StaticEditMetrics()
	if e != nil {
		return nil, e
	}
	face, e := v.NamedStyle.EditFont()
	if e != nil {
		return nil, e
	}
	font, e := s.w.titleFont(face)
	if e != nil {
		return nil, e
	}
	ink, e := s.w.staticEditInkX(font)
	if e != nil {
		return nil, e
	}
	_, minimum, e := m.Queries(ink, font.metrics.Height(), font.metrics.MaxWidth)
	if e != nil {
		return nil, e
	}
	c := &staticEdit{window: s.w, tree: s.tree, widget: v, key: controlKey{scr.Handle(), v.Allocation()}, metrics: m, font: font, providerWidth: minimum[0], linkHover: -1}
	c.input = gfc.Input{Frame: s.tree.frame, Dialog: scr.Handle(), Control: s.tree.logicalSlot(scr.Handle(), index)}
	c.links = caption.PrepareLinks(v.Text)
	c.linkOpenings = make(map[int]int)
	for ordinal, link := range c.links.Links {
		c.linkOpenings[link.Opening] = ordinal
	}
	if len(c.links.Links) != 0 {
		for i, key := range []string{"GFC_Control_Color_Link_Default", "GFC_Control_Color_Link_Rollover", "GFC_Control_Color_Link_Disable"} {
			c.linkColors[i], e = v.NamedStyle.Color(key)
			if e != nil {
				return nil, e
			}
		}
	}
	if p, exists := s.tree.scrollPositions[c.key]; exists && p.edit != nil {
		c.state = *p.edit
	} else {
		c.state.Content = minimum
	}
	root, err := s.buildStaticEdit(parent, c)
	if err != nil {
		return root, err
	}
	s.tree.staticEdits = append(s.tree.staticEdits, c)
	s.tree.scrollPositions[c.key] = scrollPosition{name: v.Name, edit: &c.state}
	s.tree.scrolls = append(s.tree.scrolls, scrollNode{key: c.key, read: func() scrollPosition {
		return scrollPosition{name: v.Name, x: int(c.state.Offset[0]), y: int(c.state.Offset[1]), edit: &c.state}
	}})
	return root, nil
}

func (s *scene) buildStaticEdit(parent nodeRef, c *staticEdit) (nodeRef, error) {
	v, font := c.widget, c.font
	c.root = s.add(parent, "Control")
	s.set(c.root, "set_mouse_filter", 2)
	c.clip = s.add(c.root, "Control")
	s.set(c.clip, "set_clip_contents", true)
	s.set(c.clip, "set_mouse_filter", 0)
	c.label = s.titleLabel(c.clip, &font.face)
	s.set(c.label, "set_fit_content", false)
	s.set(c.label, "set_autowrap_mode", 3)
	s.set(c.label, "set_selection_enabled", false)
	col, e := v.NamedStyle.Color("GFC_Control_Edit_Color_Text_Default")
	if e != nil {
		return c.root, e
	}
	if v.Disabled {
		col, e = v.NamedStyle.Color("GFC_Control_Edit_Color_Text_Disable")
		if e != nil {
			return c.root, e
		}
	}
	s.set(c.label, "add_theme_color_override", "default_color", rgba{float32(col[0]) / 255, float32(col[1]) / 255, float32(col[2]) / 255, float32(col[3]) / 255})
	c.setCaption(s, c.label)
	c.resize(v.Rect)
	for axis := range 2 {
		bar := s.add(c.root, "Control")
		c.bar[axis] = bar
		s.set(bar, "set_mouse_filter", 0)
		s.set(bar, "set_focus_mode", 0)
		s.set(bar, "set_visible", false)
		if e := c.listenBarWheel(s, axis, bar); e != nil {
			return c.root, e
		}
		c.signal(s, bar, "resized", func(int32) {
			if !c.current() || c.state.Pending || !c.barVisible(axis) || c.arrows[axis][0] == nil {
				return
			}
			view := c.liveScene()
			if err := c.checkArrowBar(&view, axis); err != nil {
				c.fail(err)
			}
		})
	}
	if err := s.w.ensureControlPointer(); err != nil {
		return c.root, err
	}
	c.signal(s, c.clip, "mouse_exited", func(int32) {
		if c.current() {
			c.cancelLinkPress()
			c.setLinkHover(-1)
		}
	})
	handle := cgo.NewHandle(func(event GroundEvent) {
		if c.linkPointer(event) {
			return
		}
		if !c.current() || c.inputError() != nil || c.widget.Disabled || !event.Pressed || (event.Button != 4 && event.Button != 5) {
			return
		}

		if c.window.staticScrollPress != nil {
			view := c.liveScene()
			view.set(c.clip, "accept_event")
			if view.err != nil {
				c.fail(view.err)
			}
			return
		}
		if event.X < 0 || event.Y < 0 || event.X >= float32(c.state.Client[0]) || event.Y >= float32(c.state.Client[1]) {
			return
		}
		offset, err := gfc.StaticEditWheel(c.state.Offset, c.state.Client, c.state.Content, c.state.Bars, event.Ctrl, event.Button == 5)
		if err != nil {
			c.fail(err)
			return
		}
		c.state.Offset = offset
		view := c.liveScene()
		c.placeText(&view)
		c.syncBars(&view)
		view.set(c.clip, "accept_event")
		if view.err != nil {
			c.fail(view.err)
		}
	})
	c.keepSignal(handle)
	var fail C.x5_win_error
	if C.x5_control_local_pointer(s.w.native, unsafe.Pointer(c.clip), C.uintptr_t(handle), &fail) == 0 {
		return c.root, errors.New(C.GoString(&fail.text[0]))
	}
	if s.err != nil {
		return c.root, s.err
	}
	return c.root, c.refresh(s)
}

func (c *staticEdit) placeText(s *scene) {
	in := c.metrics.Margins()
	width := c.state.Client[0] - in[0] - in[2]
	s.place(c.clip, gfc.Rect{Width: c.state.Client[0], Height: c.state.Client[1]})
	s.place(c.label, gfc.Rect{X: c.metrics.View[0] - c.state.Offset[0], Y: c.metrics.View[1] - c.state.Offset[1], Width: width, Height: c.textHeight})
}

func (c *staticEdit) resize(rect gfc.Rect) {
	c.widget.Rect = rect
	full := [2]int32{rect.Width, rect.Height}
	if c.state.Full == full {
		return
	}
	c.cancelLinkPress()
	c.cancelArrowPress()
	c.state.Full, c.state.Client = full, full
	if c.state.Bars.Vertical {
		c.state.Client[0] -= c.metrics.Scroll[0]
	}
	if c.state.Bars.Horizontal {
		c.state.Client[1] -= c.metrics.Scroll[1]
	}
	c.state.Pending = true
	if !c.pageHeightProfile(c.window.staticScrollPress) {
		c.cancelScrollPress()
	}
}

func (c *staticEdit) syncBars(s *scene) {
	for axis, bar := range c.bar {
		if !s.checkNativeGuard() {
			return
		}
		visible := c.state.Bars.Horizontal
		if axis == 1 {
			visible = c.state.Bars.Vertical
		}
		s.set(bar, "set_visible", visible)
		if axis == 0 {
			s.place(bar, gfc.Rect{Y: c.state.Client[1], Width: c.state.Client[0], Height: c.metrics.Scroll[1]})
		} else {
			s.place(bar, gfc.Rect{X: c.state.Client[0], Width: c.metrics.Scroll[0], Height: c.state.Client[1]})
		}
		c.syncBarMiddle(s, axis)
		c.syncBarArrows(s, axis)
	}
}

func (c *staticEdit) refresh(s *scene) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	keepPage := c.pageHeightProfile(s.w.staticScrollPress)
	c.state.Pending = false
	m := c.metrics.Margins()
	width := int64(c.state.Client[0]) - int64(m[0]) - int64(m[2])
	if width <= 0 || width > math.MaxInt32 {
		return fmt.Errorf("StaticEdit has no positive qualified wrap width")
	}
	c.cancelLinkPress()
	c.cancelArrowPress()
	if !keepPage {
		c.cancelScrollPress()
	}
	height, err := c.measure(s, int32(width))
	if err != nil {
		return err
	}
	if !s.checkNativeGuard() {
		return s.err
	}
	extent := int64(height) + int64(c.metrics.View[1]) + int64(c.metrics.View[3])
	if height < 0 || extent <= 0 || extent > math.MaxInt32 {
		return fmt.Errorf("StaticEdit formatted extent outside ordinary source coordinates")
	}
	c.textHeight = int32(height)
	content := [2]int32{c.providerWidth, int32(extent)}
	c.state.Offset = gfc.StaticEditContentOffset(c.state.Offset, c.state.Content, content, c.state.Client)
	c.state.Content = content
	client, bars, err := gfc.StaticEditBars(c.state.Client, content, c.metrics.Scroll, c.state.Bars)
	if err != nil {
		return err
	}
	c.state.Pending = client[0] != c.state.Client[0]
	if c.widget.AutoPlaced && bars != c.state.Bars {
		if c.tree.pendingAttachmentReflows == nil {
			c.tree.pendingAttachmentReflows = make(map[uint64]bool)
		}
		c.tree.pendingAttachmentReflows[c.key.screen] = true
	}
	c.state.Client, c.state.Bars = client, bars
	if keepPage && !c.pageHeightProfile(s.w.staticScrollPress) {
		c.cancelScrollPress()
	}
	c.placeText(s)
	c.syncBars(s)
	return s.err
}

func (w *Window) advanceStaticEdits() error {
	for _, d := range append([]*staticDocument(nil), w.staticDocuments...) {
		if d.retired {
			if err := d.Close(); err != nil {
				return err
			}
		}
	}
	if _, err := w.staticScrollControl(); err != nil {
		return err
	}
	if err := w.checkStaticLinkCapture(); err != nil {
		return err
	}
	var nativeQueued []*staticEdit
	for _, d := range w.staticDocuments {
		if d.err != nil {
			return d.err
		}
		if d.edit != nil && d.edit.current() && d.edit.state.Pending {
			nativeQueued = append(nativeQueued, d.edit)
		}
	}
	for _, tree := range w.staticEditTrees() {
		if tree != nil && tree.inputError != nil {
			return tree.inputError
		}
	}
	for _, tree := range w.staticEditTrees() {
		if tree == nil {
			continue
		}
		s := scene{w: w, tree: tree}
		var queued []*staticEdit
		for _, c := range tree.staticEdits {
			if c.state.Pending {
				queued = append(queued, c)
			}
		}
		pending := tree.pendingAttachmentReflows
		tree.pendingAttachmentReflows = nil
		for screen := range pending {
			layout := tree.attachmentReflows[screen]
			if layout == nil {
				tree.inputError = fmt.Errorf("missing retained StaticEdit parent layout")
				return tree.inputError
			}
			if err := layout.apply(&s); err != nil {
				tree.inputError = err
				return err
			}
		}
		for _, c := range queued {
			if !c.current() {
				continue
			}
			if err := c.refresh(&s); err != nil {
				c.fail(err)
				return err
			}
		}
	}
	for _, c := range nativeQueued {
		if !c.current() {
			continue
		}
		s := c.liveScene()
		if err := c.inputResult(c.refresh(&s)); err != nil {
			c.fail(err)
			return err
		}
	}
	return nil
}
