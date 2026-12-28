//go:build libgodot && linux && amd64 && cgo

package window

/*
#include <stdlib.h>
#include "texture.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc/theme"
)

var toggleSlots = [...]string{"unchecked", "checked", "unchecked_disabled", "checked_disabled",
	"radio_unchecked", "radio_checked", "radio_unchecked_disabled", "radio_checked_disabled"}

type toggleVisualOwner struct {
	current    func() bool
	scene      func() scene
	fail       func(*scene, error)
	keepSignal func(cgo.Handle)
}

func (s *scene) tabToggleOwner() toggleVisualOwner {
	tree, window := s.tree, s.w
	mount := tree.tabMount
	return toggleVisualOwner{
		current: func() bool { t := window.gui; return t.alive() && t.tabMount == mount },
		scene:   func() scene { return scene{w: window, tree: window.gui} },
		fail: func(view *scene, err error) {
			if err != nil {
				view.tree.inputError = err
			}
		},
		keepSignal: func(h cgo.Handle) { tree.textSignals = append(tree.textSignals, h) },
	}
}

type tabToggleSkin struct {
	style                     theme.Style
	control                   nodeRef
	caption                   *tabToggleCaption
	bound                     [len(toggleSlots)]string
	dirty, down, windowActive bool
	radioAliases              bool
}

func (s *scene) tabToggleIcons(node nodeRef, style theme.Style) (*tabToggleSkin, error) {
	skin, err := s.bindOwnedToggleSkin(node, style, false, node, s.tabToggleOwner())
	if err != nil {
		return nil, err
	}
	s.tree.buttons = append(s.tree.buttons, &buttonVisual{control: node, toggle: skin})
	return skin, s.err
}

func (s *scene) bindOwnedToggleSkin(node nodeRef, style theme.Style, radioAliases bool, control nodeRef, owner toggleVisualOwner) (*tabToggleSkin, error) {
	skin := &tabToggleSkin{style: style, control: control, dirty: true, radioAliases: radioAliases}
	if control != nil {
		s.set(node, "add_theme_constant_override", "icon_max_width", 0)
		s.set(node, "set_expand_icon", false)
	}
	if e := skin.bind(s, node, false, false, false); e != nil {
		return nil, e
	}

	for _, signal := range []string{"mouse_entered", "mouse_exited", "focus_entered", "focus_exited", "button_down", "button_up"} {
		if !s.checkNativeGuard() {
			return nil, s.err
		}
		handle := cgo.NewHandle(func(string) {
			skin.dirty = true
			switch signal {
			case "button_down":
				skin.down = true
			case "button_up":
				skin.down = false
			}
			if skin.control == nil {
				return
			}

			if !owner.current() {
				return
			}
			view := owner.scene()
			owner.fail(&view, skin.update(&view, node, skin.windowActive))
		})
		owner.keepSignal(handle)
		s.listenText(node, signal, false, handle)
	}
	return skin, s.err
}

func (s *scene) tabToggleMetrics(node nodeRef, style theme.Style) error {
	face, _, err := style.FormButtonSize()
	if err != nil {
		return err
	}
	border, err := style.ButtonBorder()
	if err != nil {
		return err
	}
	gap, err := style.ButtonItemSpace()
	if err != nil {
		return err
	}
	if err := s.fileFont(node, face); err != nil {
		return err
	}
	if err := s.buttonContentBox(node, border); err != nil {
		return err
	}
	s.set(node, "add_theme_constant_override", "h_separation", gap)
	return s.err
}

func (t *tabToggleSkin) update(s *scene, control nodeRef, active bool) error {
	if t.control == nil && !t.dirty && t.windowActive == active {
		return nil
	}
	if t.dirty || t.windowActive != active {
		t.dirty = false
		t.windowActive = active
		focused := active && s.integer(control, "has_focus") != 0
		hovered := active && s.integer(control, "is_hovered") != 0
		if err := t.bind(s, control, focused, hovered, active && t.down); err != nil {
			return err
		}
	}

	return t.refreshCaption(s)
}

func (t *tabToggleSkin) bind(s *scene, node nodeRef, focus, over, down bool) error {
	atlases := map[string]*image.NRGBA{}
	slots := toggleSlots[:4]
	if t.control != nil {
		slots = toggleSlots[:]
	}
	for i, slot := range slots {
		state := ""
		if i%2 == 1 {
			state = "Toggle"
		}
		if focus {
			state += "Focus"
		}
		switch {
		case i%4 >= 2:
			state += "Disable"
		case down:
			state += "Press"
		case over:
			state += "Rollover"
		}
		if state == "" {
			state = "Default"
		}
		if t.bound[i] == state {
			continue
		}
		icon, e := s.w.toggleIcon(t.style, state, atlases)
		if e != nil {
			return e
		}
		if t.radioAliases && t.control == nil {
			slot = "radio_" + slot
		}
		if !s.checkNativeGuard() {
			return s.err
		}
		name := C.CString(slot)
		var fail C.x5_win_error
		var ok C.int
		callErr := s.w.withNativeCall(func() {
			ok = C.x5_theme_icon(s.w.native, unsafe.Pointer(node), name, icon.ref, &fail)
		})
		C.free(unsafe.Pointer(name))
		if ok == 0 {
			s.err = errors.New(C.GoString(&fail.text[0]))
		}
		s.err = errors.Join(s.err, callErr)
		if !s.checkNativeGuard() {
			return s.err
		}
		t.bound[i] = state
	}
	return s.err
}

func validateToggleImages(style theme.Style) error {
	for _, toggle := range []string{"", "Toggle"} {
		for _, focus := range []string{"", "Focus"} {
			for _, mode := range []string{"", "Disable", "Press", "Rollover"} {
				state := toggle + focus + mode
				if state == "" {
					state = "Default"
				}
				size, layers, err := style.ToggleImage(state)
				if err != nil {
					return err
				}
				if err = validateToggleGlyph(size, layers); err != nil {
					return fmt.Errorf("%s: %w", state, err)
				}
			}
		}
	}
	return nil
}

func (w *Window) toggleIcon(style theme.Style, state string, atlases map[string]*image.NRGBA) (cachedTexture, error) {
	key := "toggle:" + style.Layer + "/" + style.File + ":" + style.Name + ":" + state
	if t, ok := w.textures.byPath[key]; ok {
		return t, nil
	}
	size, layers, e := style.ToggleImage(state)
	if e != nil {
		return cachedTexture{}, e
	}
	glyph, e := renderToggleGlyph(size, layers, func(layer theme.PanelLayer) (*image.NRGBA, error) {
		path := layer.Namespace + "/" + layer.Path
		if atlas, ok := atlases[path]; ok {
			return atlas, nil
		}
		atlas, _, _, e := w.readThemeImage(layer)
		if e == nil {
			atlases[path] = atlas
		}
		return atlas, e
	})
	if e != nil {
		return cachedTexture{}, fmt.Errorf("%s: %w", state, e)
	}
	ref, e := textureBytes(w, glyph.Pix, size.X, size.Y, 5)
	if e != nil {
		return cachedTexture{}, e
	}
	t := cachedTexture{ref: ref, info: SceneTexture{Path: key, Width: uint32(size.X), Height: uint32(size.Y)}}
	w.textures.byPath[key] = t
	return t, nil
}
