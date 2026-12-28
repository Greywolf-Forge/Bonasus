//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
#include "scene.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"runtime/cgo"
	"slices"
	"time"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type buttonSkin struct {
	slot      map[string]int
	materials [][]theme.PanelLayer
	planSize  [2]int
	plans     [][]themeDraw
	err       error
}

type buttonSkinKey struct {
	style      theme.Style
	styleImage bool
}

func (w *Window) buttonSkin(st theme.Style, styleImage bool) *buttonSkin {
	key := buttonSkinKey{st, styleImage}
	if b := w.buttonSkins[key]; b != nil {
		return b
	}
	if w.buttonSkins == nil {
		w.buttonSkins = map[buttonSkinKey]*buttonSkin{}
	}
	b := &buttonSkin{slot: map[string]int{}}
	w.buttonSkins[key] = b
	backgrounds, err := st.ButtonBackgrounds()
	if err != nil {
		b.err = err
		return b
	}
	for _, prefix := range []string{"", "Toggle", "Focus", "ToggleFocus", "Inactive", "InactiveToggle", "Winoff", "WinoffToggle"} {
		for _, suffix := range []string{"", "Press", "Rollover", "Disable"} {
			name := prefix + suffix
			if name == "" {
				name = "Default"
			}
			layers, err := backgrounds.Resolve(name, suffix == "Rollover")
			if err != nil {
				b.err = err
				return b
			}
			if styleImage {
				img, err := st.ButtonImage(name, suffix == "Rollover")
				if err != nil {
					b.err = err
					return b
				}
				if img != nil {
					layers = append(slices.Clip(layers), *img)
				}
			}
			slot := slices.IndexFunc(b.materials, func(existing []theme.PanelLayer) bool { return slices.Equal(existing, layers) })
			if slot < 0 {
				slot = len(b.materials)
				b.materials = append(b.materials, layers)
			}
			b.slot[name] = slot
		}
	}
	return b
}

type flowButtonSkin struct {
	point     *theme.ButtonContent
	header    *tableHeaderContent
	palette   theme.ButtonCaptionPalette
	report    SceneReport
	label     nodeRef
	name      string
	size      [2]int
	dirty     bool
	lastState string
}

type fixedButtonSkin struct {
	plans  [][]themeDraw
	report SceneReport
}

type buttonVisual struct {
	windowActive bool
	toggle       *tabToggleSkin
	fixed        *fixedButtonSkin
	retained     *resizeSkin
	flow         *flowButtonSkin
	content      *attachedButtonContent
	control      nodeRef
	skin         *buttonSkin
	nodes        []nodeRef
	toggles      bool
	current      int
}

func (s *scene) prepareFixedButton(v gfc.ScreenWidget, report *SceneReport) (*buttonSkin, [][]themeDraw, error) {
	b := s.w.buttonSkin(v.NamedStyle, v.Art == "")
	pending := func(reason string) {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s (%s: %s)", v.Name, v.NamedStyle.Name, reason))
	}
	if b.err != nil {
		pending(b.err.Error())
		return nil, nil, nil
	}
	plans, why, err := s.planButton(b, int(v.Rect.Width), int(v.Rect.Height))
	if err != nil {
		return nil, nil, err
	}
	if why != "" {
		pending(why)
		return nil, nil, nil
	}
	return b, plans, nil
}

type fixedPaintKey struct {
	screen, activation uint64
	name               string
	width, height      int32
	skin               *buttonSkin
}

type fixedPaint struct {
	visual   *buttonVisual
	state    int
	textures []SceneTexture
}

func (s *scene) drawButtonSkin(node nodeRef, screen, activation uint64, v gfc.ScreenWidget, report *SceneReport) error {
	return s.drawButtonSkinContent(node, screen, activation, v, report, nil)
}

func (s *scene) drawButtonSkinContent(node nodeRef, screen, activation uint64, v gfc.ScreenWidget, report *SceneReport, content *attachedButtonContent) error {
	return s.mountFixedButtonSkin(node, screen, activation, v, report, content, func(b *buttonVisual) { s.tree.buttons = append(s.tree.buttons, b) })
}

func (s *scene) mountFixedButtonSkin(node nodeRef, screen, activation uint64, v gfc.ScreenWidget, report *SceneReport, content *attachedButtonContent, retain func(*buttonVisual)) error {
	b, plans, err := s.prepareFixedButton(v, report)
	if err != nil || b == nil {
		if err == nil && content != nil {
			return fmt.Errorf("attached button skin %s could not be prepared: %v", v.NamedStyle.Name, report.PendingGraphics)
		}
		return err
	}
	var failure C.x5_win_error
	if C.x5_blank_button(s.w.native, unsafe.Pointer(node), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	visual := &buttonVisual{control: node, skin: b, toggles: v.Kind == "ArtCheck", current: b.slot["Default"], content: content}
	if content != nil {
		content.visual = visual
	}
	if v.Disabled {
		visual.current = b.slot["Disable"]
	} else if v.Checked {
		visual.current = b.slot["Toggle"]
	}
	if content != nil && v.Checked && v.Disabled {
		visual.current = b.slot["ToggleDisable"]
	}
	visual.fixed = &fixedButtonSkin{plans: plans}
	visual.nodes = make([]nodeRef, len(plans))
	if !v.Hidden {
		key := fixedPaintKey{screen, activation, v.Name, v.Rect.Width, v.Rect.Height, b}
		retain := screen != 0 && activation != 0 && v.Name != "" && len(plans[visual.current]) != 0
		start := len(report.Textures)

		if prev := s.previous; retain && prev != nil && s.tree.frame.SameOwner(prev.frame) {
			old, ok := prev.fixedPaint[key]
			if ok && old.state == visual.current && old.visual.current == old.state {
				art := old.visual.nodes[old.state]
				visual.nodes[visual.current] = art
				s.tree.transfers = append(s.tree.transfers, subtreeTransfer{container: art, from: old.visual.control, to: node, kind: transferButtonSkin})
				report.Textures = append(report.Textures, old.textures...)
			}
		}
		if visual.nodes[visual.current] == nil {
			if err := visual.showFixedState(s, visual.current, report); err != nil {
				return err
			}
		}
		if retain {
			if s.tree.fixedPaint == nil {
				s.tree.fixedPaint = make(map[fixedPaintKey]fixedPaint)
			}
			s.tree.fixedPaint[key] = fixedPaint{visual, visual.current, slices.Clone(report.Textures[start:])}
		}
	}
	if s.err != nil {
		return s.err
	}
	if content != nil {
		key, idx := "Default", 0
		if v.Checked {
			key, idx = "Toggle", 8
		}
		if v.Disabled {
			if key == "Default" {
				key = "Disable"
			} else {
				key += "Disable"
			}
			idx += 2
		}
		if err := content.refresh(s, key, idx, false, v.Checked); err != nil {
			return err
		}
	}
	if len(plans) > 1 || v.Hidden || content != nil {
		retain(visual)
	}
	if content != nil && content.text {
		visual.observeCaption(s)
	}
	if v.EndTurnButton {
		return s.drawEndEye(node, screen, v, report)
	}
	return s.err
}
func (s *scene) planButton(b *buttonSkin, width, height int) ([][]themeDraw, string, error) {
	size := [2]int{width, height}
	if size == b.planSize && b.plans != nil {
		return b.plans, "", nil
	}
	plans := make([][]themeDraw, len(b.materials))
	for i, layers := range b.materials {
		p, why, err := s.planLayers(layers, width, height, 0)
		if err != nil || why != "" {
			return nil, why, err
		}
		plans[i] = p
	}
	b.planSize, b.plans = size, plans
	return plans, "", nil
}

func (b *buttonVisual) showFixedState(s *scene, state int, report *SceneReport) error {
	node, err := s.paintLayers(b.control, b.fixed.plans[state], report)
	if err != nil {
		return err
	}
	b.nodes[state] = node

	s.set(b.control, "move_child", node, 0)
	return s.err
}

func (s *scene) buttonContentBox(control nodeRef, border [4]int32) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	var fail C.x5_win_error
	var ok C.int
	callErr := s.w.withNativeCall(func() {
		ok = C.x5_button_content_box(s.w.native, unsafe.Pointer(control), (*C.int32_t)(unsafe.Pointer(&border[0])), &fail)
	})
	if ok == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
	}
	s.err = errors.Join(s.err, callErr)
	s.checkNativeGuard()
	return s.err
}

func (s *scene) buttonWindowActive(control nodeRef) (bool, error) {
	if !s.checkNativeGuard() {
		return false, s.err
	}
	var active C.int
	var failure C.x5_win_error
	if C.x5_button_window_focus(s.w.native, unsafe.Pointer(control), &active, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
	}
	return active != 0, s.err
}

func (s *scene) flowButton(control, label nodeRef, style theme.Style, name string, header *tableHeaderContent) error {
	return s.skinFlowButton(&buttonVisual{control: control}, label, style, name, header)
}

func (s *scene) skinFlowButton(b *buttonVisual, label nodeRef, style theme.Style, name string, header *tableHeaderContent) error {
	control := b.control
	if style.Name == "" {
		return nil
	}
	standard, err := style.StandardButtonPaint()
	if err != nil {
		return err
	}
	if !standard {
		labelPaint, err := style.LabelButtonPaint()
		if err != nil || !labelPaint {
			return err
		}
	}
	palette, err := style.ButtonCaptionPalette()
	if err != nil {
		return err
	}
	if b.content != nil {
		b.content.palette = palette
	}
	border, err := style.ButtonBorder()
	if err != nil {
		return err
	}
	if err := s.buttonContentBox(control, border); err != nil {
		return err
	}
	flow := &flowButtonSkin{header: header, label: label, name: name, dirty: true, palette: palette}
	b.flow = flow
	if standard {
		b.skin = s.w.buttonSkin(style, false)
		if b.skin.err != nil {
			return b.skin.err
		}
		b.current = b.skin.slot["Default"]
	}
	s.tree.buttons = append(s.tree.buttons, b)
	if b.content != nil {
		b.content.visual = b
		b.observeCaption(s)
	}
	if !standard && header == nil {
		flow.dirty = false
		return nil
	}
	handle := cgo.NewHandle(func(string) { flow.dirty = true })
	s.tree.textSignals = append(s.tree.textSignals, handle)
	s.listenText(control, "resized", false, handle)
	return s.err
}

func (b *buttonVisual) resize(s *scene) error {
	f := b.flow
	bounds := s.observedRect(b.control)
	size := [2]int{int(bounds[2]), int(bounds[3])}
	if s.err != nil || size[0] <= 0 || size[1] <= 0 {
		return s.err
	}
	f.dirty = false
	if size == f.size {
		return nil
	}
	for _, node := range b.nodes {
		if node != nil {
			C.x5_scene_destroy(s.w.native, unsafe.Pointer(node))
		}
	}
	f.size, f.report = size, SceneReport{}
	if b.skin != nil {
		b.nodes = make([]nodeRef, len(b.skin.materials))
	}
	return nil
}

func (b *buttonVisual) refresh(s *scene, focusedWindow bool) {
	b.windowActive = focusedWindow
	if b.toggle != nil {
		if e := b.toggle.update(s, b.control, focusedWindow); e != nil {
			s.err = e
		}
		return
	}
	if s.integer(b.control, "is_visible_in_tree") == 0 {
		return
	}
	if b.flow != nil && b.flow.dirty {
		if err := b.resize(s); err != nil {
			s.err = err
			return
		}
	}
	key := ""
	idx := 0
	if !focusedWindow {
		idx = 24
		key = "Winoff"
	}
	checked := b.toggles && s.integer(b.control, "is_pressed") != 0
	if checked {
		if focusedWindow {
			idx = 8
		} else {
			idx = 28
		}
		key += "Toggle"
	}
	if focusedWindow && s.integer(b.control, "has_focus") != 0 {
		idx += 4
		key += "Focus"
	}
	mode := s.integer(b.control, "get_draw_mode")
	pressed := focusedWindow && s.w.buttonPointer.over == b.control || !checked && (mode == 1 || mode == 4)
	rollover := mode == 2 || mode == 4
	if known, armed := s.plainButtonHold(b); known && focusedWindow {
		pressed = armed

		rollover = true
	}
	switch {
	case mode == 3:
		idx += 2
		key += "Disable"
	case pressed:
		idx++
		key += "Press"
	case rollover:
		idx += 3
		key += "Rollover"
	}
	if key == "" {
		key = "Default"
	}
	if b.content != nil {
		if err := b.content.refresh(s, key, idx, rollover, checked || idx%4 == 1); err != nil {
			s.err = err
			return
		}
	}
	if f := b.flow; f != nil && f.header != nil {
		size := image.Pt(f.size[0], f.size[1])
		if f.lastState != key || size != f.header.lastSize {
			if err := f.header.refresh(s, key, rollover, idx%4 == 1, size, &f.report); err != nil {
				s.err = err
				return
			}
		}
	}
	if f := b.flow; f != nil && b.content == nil && f.lastState != key {
		state, e := f.palette.Resolve(idx, rollover)
		if e != nil {
			s.err = e
			return
		}
		col := func(v [4]uint8) rgba {
			return rgba{float32(v[0]) / 255, float32(v[1]) / 255, float32(v[2]) / 255, float32(v[3]) / 255}
		}
		if f.label == b.control {
			for _, slot := range []string{"font_color", "font_focus_color", "font_hover_color", "font_pressed_color", "font_hover_pressed_color", "font_disabled_color"} {
				s.set(f.label, "add_theme_color_override", slot, col(state.Text))
			}
		} else {
			s.set(f.label, "add_theme_color_override", "default_color", col(state.Text))
			s.set(f.label, "add_theme_color_override", "font_shadow_color", col(state.Shadow))
		}
		if f.point != nil {
			s.set(f.label, "set_position", pointCaptionOffset(f.point, idx%4 == 1))
		}
		f.lastState = key
	}
	if b.retained != nil {
		if s.err == nil {
			size := b.content.lastSize
			s.err = b.retained.show(s, key, gfc.Rect{Width: int32(size.X), Height: int32(size.Y)})
		}
		return
	}
	if len(b.nodes) == 0 {
		return
	}
	next := b.skin.slot[key]

	if b.fixed != nil && b.nodes[next] == nil {
		if err := b.showFixedState(s, next, &b.fixed.report); err != nil {
			s.err = err
			return
		}
	}
	if f := b.flow; f != nil && b.nodes[next] == nil {
		plans, why, e := s.planLayers(b.skin.materials[next], f.size[0], f.size[1], 0)
		if e != nil {
			s.err = e
			return
		}
		if why != "" {
			f.report.PendingGraphics = append(f.report.PendingGraphics, fmt.Sprintf("%s %s (%s)", f.name, key, why))
		}
		b.nodes[next], e = s.paintLayers(b.control, plans, &f.report)
		if e != nil {
			s.err = e
			return
		}
		s.set(b.nodes[next], "set_draw_behind_parent", true)
	}
	if next != b.current {
		if b.nodes[b.current] != nil {
			s.set(b.nodes[b.current], "set_visible", false)
		}
		s.set(b.nodes[next], "set_visible", true)
		b.current = next
	}
}
func (w *Window) advanceSkins(now time.Time) error {
	if w.skinTime.IsZero() {
		w.skinTime = now
	}
	dt := now.Sub(w.skinTime)
	w.skinTime = now
	wrapped := w.eyeClock.tick(dt)
	if err := w.advanceNativeTables(); err != nil {
		return err
	}
	main := w.gui
	if !main.alive() {
		return nil
	}
	trees := []*DialogTree{main, main.popup}
	for _, tree := range trees {
		if !tree.alive() {
			continue
		}
		s := scene{w: w, tree: tree}
		if err := tree.tabMount.observeSourceScrolls(&s); err != nil {
			return err
		}
		if err := s.refreshPixelScrolls(tree.screenScrolls); err != nil {
			return err
		}
		for _, list := range tree.textListScrolls {
			if err := list.refresh(&s); err != nil {
				return err
			}
		}
		for _, row := range tree.textListRows {
			if err := errors.Join(row.refresh(&s), s.err); err != nil {
				return err
			}
		}
		for _, table := range tree.tableViews {
			if err := errors.Join(table.refresh(&s), s.err); err != nil {
				table.source.owner.fail(err)
				return err
			}
		}
		for _, inner := range tree.tableInners {
			if err := errors.Join(inner.refresh(&s), s.err); err != nil {
				return err
			}
		}
		if err := s.refreshSurfaces(tree.formSurfaces); err != nil {
			return err
		}
		if err := tree.tabMount.advanceSourceScrolls(&s, tree.frame); err != nil {
			return err
		}
		for _, control := range tree.tabValues {
			if control.slider != nil {
				if err := errors.Join(control.slider.refresh(&s), s.err); err != nil {
					return err
				}
			}
		}
		if tree.tabMount != nil {
			for _, dock := range tree.tabMount.windows {
				size := s.vector2(dock.title, "get_size")
				if s.err != nil {
					return s.err
				}
				if err := dock.label.refreshTitle(&s, size.X); err != nil {
					return err
				}
			}
			for _, skin := range tree.tabMount.skins {
				if err := errors.Join(skin.refresh(&s), s.err); err != nil {
					return err
				}
			}
		}
		if !s.checkNativeGuard() {
			return s.err
		}
	}
	if main.popup.alive() {
		if err := main.popup.observeResolutionChild(); err != nil {
			return err
		}
	}
	if err := main.nativeError(); err != nil {
		return err
	}
	if main.statefulControls() || main.popup.statefulControls() {
		var active C.int
		var failure C.x5_win_error
		if C.x5_button_window_focus(w.native, unsafe.Pointer(main.root), &active, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		for _, tree := range trees {
			if tree.alive() {
				view := scene{w: w, tree: tree}
				if err := errors.Join(tree.paintControls(&view, active != 0), view.err); err != nil {
					return err
				}
			}
		}
	}
	s := scene{w: w, tree: main}
	for _, label := range main.endMessages {
		if !s.checkNativeGuard() {
			return s.err
		}
		s.paintEndMessage(label)
	}
	for i := range main.eyes {
		if !s.checkNativeGuard() {
			return s.err
		}
		main.eyes[i].draw(&s, w.eyeClock, wrapped)
	}
	s.checkNativeGuard()
	return s.err
}

func (b *buttonVisual) observeCaption(s *scene) {
	w := s.w
	for _, signal := range []string{"resized", "mouse_entered", "mouse_exited", "focus_entered", "focus_exited", "button_down", "button_up"} {
		s.notice(b.control, signal, func() {
			if w.gui == nil {
				return
			}
			for _, tree := range []*DialogTree{w.gui, w.gui.popup} {
				if !tree.alive() {
					continue
				}
				if tree.inputError != nil {
					return
				}
				for _, candidate := range tree.buttons {
					if candidate == b {
						view := scene{w: w, tree: tree}
						b.refresh(&view, b.windowActive)
						if view.err != nil {
							tree.inputError = view.err
						}
						return
					}
				}
			}
		})
	}
}

func (t *DialogTree) refreshButtonVisuals(s *scene) error {
	if len(t.buttons) == 0 {
		return s.err
	}
	var active C.int
	var failure C.x5_win_error
	if C.x5_button_window_focus(s.w.native, unsafe.Pointer(t.root), &active, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	view := *s
	view.tree = t
	for _, b := range t.buttons {
		if b.toggle != nil {
			continue
		}
		b.refresh(&view, active != 0)
		if view.err != nil {
			s.err = view.err
			return view.err
		}
	}
	return nil
}
