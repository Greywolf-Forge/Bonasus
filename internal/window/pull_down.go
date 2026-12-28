//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pull_down.h"
#include "gfc_signal.h"
#include "scene.h"
#include "texture.h"
#include <stdlib.h>
*/
import "C"
import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"errors"
	"runtime/cgo"
	"unsafe"
)

type pullDownButton struct {
	node    nodeRef
	face    *comboFace
	form    *DialogTree
	formKey formPullDownKey
	key     sliderKey
	input   gfc.Input
	data    *gfc.PullDown
	style   theme.Style
	enabled bool
}

type nativePullDown struct {
	window                         *Window
	retired, closePending, closing bool
	button                         *pullDownButton
	menu                           nodeRef
	key                            sliderKey
	input                          gfc.Input
	signal                         cgo.Handle
	skin                           *comboPopupSkin
	notices                        []cgo.Handle
}

func (w *Window) currentPullDown(b *pullDownButton) *pullDownButton {
	if b == nil || !w.gui.alive() {
		return nil
	}
	if b.form != nil {
		t := b.form
		if w.gui.popup != t || !t.alive() || t.inputError != nil ||
			!t.frame.SameOwner(w.gui.frame) || t.frontForm() != b.formKey.handle {
			return nil
		}
		return t.formPullDowns[b.formKey]
	}
	if !w.gui.frame.SameOwner(b.input.Frame) {
		return nil
	}
	return w.gui.pullDowns[b.key]
}
func (w *Window) usablePullDown(s *scene, b *pullDownButton) *pullDownButton {
	current := w.currentPullDown(b)
	if current == nil || !current.enabled || s.integer(current.node, "is_visible_in_tree") == 0 {
		return nil
	}
	return current
}

func (w *Window) closePullDown() {
	if p := w.pullDown; p != nil {
		if err := p.close(); err != nil {
			w.guiFailure = errors.Join(w.guiFailure, err)
		}
	}
}

func (p *nativePullDown) close() error {
	if p == nil || p.menu == nil || p.closing {
		return nil
	}
	w := p.window
	p.retired = true
	if w.pullDown == p {
		w.pullDown = nil
	}
	if w.nativeCallDepth != 0 {
		if !p.closePending {
			p.closePending = true
			w.nativeRetirements = append(w.nativeRetirements, p)

			s := scene{w: w}
			s.set(p.menu, "hide")
			return s.err
		}
		return nil
	}
	return p.finishNativeRetirement()
}

func (p *nativePullDown) finishNativeRetirement() error {
	if p.menu == nil || p.closing {
		return nil
	}
	p.closePending, p.closing = false, true
	defer func() { p.closing = false }()
	err := p.window.destroySceneNode(p.menu)
	p.menu = nil
	if p.skin != nil && p.skin.client != nil {
		if cleanup := p.skin.client.closeChildren(p.window); cleanup != nil {
			return errors.Join(err, cleanup)
		}
	}
	for _, h := range p.notices {
		h.Delete()
	}
	p.notices = nil
	p.skin = nil
	if p.signal != 0 {
		p.signal.Delete()
		p.signal = 0
	}
	return err
}

func (p *nativePullDown) check() error {
	if p.retired || p.menu == nil || p.window.pullDown != p {
		return errors.New("retired native pull-down")
	}
	b := p.window.currentPullDown(p.button)
	if b == nil || !b.enabled {
		return errors.New("retired native pull-down owner")
	}
	return nil
}

func (w *Window) updatePullDown() error {
	p := w.pullDown
	if p == nil {
		return nil
	}

	s := scene{w: w}
	if s.integer(p.menu, "is_visible") == 0 {
		return errors.Join(s.err, p.close())
	}
	b := w.usablePullDown(&s, p.button)
	if b == nil {
		return errors.Join(s.err, p.close())
	}
	s.nativeGuard = p.check

	if !b.face.state.PopupOpen {
		if err := b.refreshFace(&s); err != nil {
			return err
		}
	}
	if p.skin.count == len(b.data.Items) {
		return nil
	}
	for i := p.skin.count; i < len(b.data.Items); i++ {
		s.set(p.menu, "add_item", b.data.Items[i].Text, i)
		if s.err != nil {
			return s.err
		}
	}
	return p.skin.bindItems(&s, len(b.data.Items))
}

func (p *nativePullDown) bindPaint(s *scene) {
	observe := func(node nodeRef, name string, use func(*scene) error) {
		s.noticeRetained(node, name, func() {
			if p.check() != nil {
				return
			}
			w := p.window
			view := scene{w: w, nativeGuard: p.check}
			err := use(&view)
			if err == nil {
				err = view.err
			}
			if err != nil && !p.retired && w.gui.alive() && w.gui.inputError == nil {
				w.gui.inputError = err
			}
		}, func(h cgo.Handle) { p.notices = append(p.notices, h) })
	}
	p.skin.bind(func() nodeRef {
		if b := p.window.currentPullDown(p.button); b != nil {
			return b.node
		}
		return nil
	}, observe, func(v *scene) error {
		if b := p.window.currentPullDown(p.button); b != nil {
			if err := b.refreshFace(v); err != nil {
				return err
			}
		}
		return p.skin.refresh(v, false, false)
	}, func(v *scene) error {
		b := p.window.currentPullDown(p.button)
		if b == nil || len(b.data.Items) < p.skin.count {
			return errors.New("missing live pull-down rows")
		}

		return p.skin.drawText(v, p.skin.count, func(i int) string { return b.data.Items[i].Text })
	})
}

func (w *Window) openPullDown(b *pullDownButton) (err error) {

	callErr := w.withNativeCall(func() { err = w.mountPullDown(b) })
	return errors.Join(err, callErr)
}

func (w *Window) mountPullDown(b *pullDownButton) error {
	s := scene{w: w}
	if w.usablePullDown(&s, b) != b {
		return s.err
	}
	w.closePullDown()
	if w.pullDown != nil || w.usablePullDown(&s, b) != b {
		return s.err
	}
	menu := s.make("PopupMenu")
	if s.err != nil {
		return s.err
	}
	p := &nativePullDown{window: w, key: b.key, input: b.input, menu: menu, button: b}
	w.pullDown = p
	s.nativeGuard = p.check
	var parent unsafe.Pointer
	var f C.x5_win_error
	errNative := func() error { return errors.Join(errors.New(C.GoString(&f.text[0])), p.close()) }
	if C.x5_scene_parent(w.native, &parent, &f) == 0 {
		return errNative()
	}
	s.set(nodeRef(parent), "add_child", menu)
	for i, item := range b.data.Items {
		s.set(menu, "add_item", item.Text, i)
	}
	if !s.checkNativeGuard() {
		return errors.Join(s.err, p.close())
	}
	skin, err := s.mountComboPopup(menu, b.style, len(b.data.Items))
	if err != nil {
		return errors.Join(err, p.close())
	}
	p.skin = skin
	p.bindPaint(&s)
	if s.err != nil {
		return errors.Join(s.err, p.close())
	}
	p.signal = cgo.NewHandle(func(ordinal int32) {
		if p.check() != nil {
			return
		}

		view := scene{w: w, nativeGuard: p.check}
		current := w.usablePullDown(&view, p.button)
		if view.err != nil {
			if p.button.form != nil {
				p.button.form.inputError = view.err
			} else if w.gui != nil {
				w.gui.inputError = view.err
			}
			return
		}
		if current == nil || ordinal < 0 || int64(ordinal) >= int64(p.skin.count) ||
			int64(ordinal) >= int64(len(current.data.Items)) {
			return
		}
		if current.form != nil {
			view.tree = current.form
			current.data.Selected = ordinal
			view.set(current.face.caption, "set_text", current.data.Items[ordinal].Text)
			view.set(current.node, "set_accessibility_name", current.data.Items[ordinal].Text)
			current.form.inputError = view.err
			return
		}
		input := current.input
		input.Value = ordinal
		w.input.Post(input)
	})
	name := C.CString("id_pressed")
	defer C.free(unsafe.Pointer(name))
	if s.err != nil {
		return errors.Join(s.err, p.close())
	}
	if C.x5_scene_listen(w.native, unsafe.Pointer(menu), name, C.uintptr_t(p.signal), C.uint64_t(p.input.Dialog), C.int64_t(p.input.Control), &f) == 0 {
		return errNative()
	}
	if b.data.Selected >= 0 {
		s.set(menu, "set_focused_item", b.data.Selected)
		s.set(menu, "scroll_to_item", b.data.Selected)
	}
	if s.err != nil {
		return errors.Join(s.err, p.close())
	}
	if C.x5_combo_open(w.native, unsafe.Pointer(menu), unsafe.Pointer(b.node), &f) == 0 {
		return errNative()
	}
	if !s.checkNativeGuard() {
		return errors.Join(s.err, p.close())
	}
	return nil
}
func (s *scene) drawPullDown(parent nodeRef, screen gfc.Screen, index int, v gfc.ScreenWidget) nodeRef {
	root := s.add(parent, "Button")
	w := s.w
	b := &pullDownButton{node: root, key: sliderKey{screen.Handle(), screen.Activation(), v.Allocation()}, input: gfc.Input{Frame: s.tree.frame, Dialog: screen.Handle(), Control: index}, data: v.PullDown, style: v.NamedStyle, enabled: !v.Disabled && !v.Hidden && v.HitTest != 3 && v.HitTest != 4}
	if b.data == nil {
		s.err = errors.New("screen pull-down has no item owner")
		return root
	}
	if s.tree.pullDowns == nil {
		s.tree.pullDowns = map[sliderKey]*pullDownButton{}
	}
	s.tree.pullDowns[b.key] = b
	s.mountPullDownFace(b, v.Rect, v.Disabled)
	if s.err != nil {
		return root
	}
	if b.enabled && w.input != nil {
		h := cgo.NewHandle(func(string) {
			if err := w.openPullDown(b); err != nil && w.gui != nil {
				w.gui.inputError = err
			}
		})
		s.tree.textSignals = append(s.tree.textSignals, h)
		s.listenText(root, "pressed", false, h)
	}
	return root
}

func (s *scene) mountPullDownFace(b *pullDownButton, rect gfc.Rect, disabled bool) {
	s.set(b.node, "set_disabled", disabled)
	face, err := s.newComboFace(b.node, b.style, disabled, [2]int32{rect.Width, rect.Height}, nil)
	if err != nil {
		s.err = err
		return
	}
	b.face = face
	if i := b.data.Selected; i >= 0 && int64(i) < int64(len(b.data.Items)) {
		s.set(face.caption, "set_text", b.data.Items[i].Text)
	}
	t, w := s.tree, s.w
	face.observeFace(func(n nodeRef, name string, use func(*scene) error) {
		s.notice(n, name, func() {
			if !t.current() || t.inputError != nil || w.currentPullDown(b) != b {
				return
			}
			view := scene{w: w, tree: t}
			if err := use(&view); err != nil {
				t.inputError = err
			}
		})
	}, b.refreshFace)
}

func (b *pullDownButton) refreshFace(s *scene) error {
	var menu nodeRef

	if p := s.w.pullDown; b.enabled && p != nil && !p.retired && s.w.currentPullDown(p.button) == b {
		menu = p.menu
	}
	rect := s.observedRect(b.node)
	if s.err != nil {
		return s.err
	}
	return b.face.paint(s, [2]int32{int32(rect[2]), int32(rect[3])}, menu)
}

type comboLayout struct {
	arrowStyle           theme.Style
	body, arrow, caption gfc.Rect
}

func comboFaceState(disabled bool) string {
	if disabled {
		return "Disable"
	}
	return "Default"
}

func comboFaceGeometry(style theme.Style, width, height int32) (out comboLayout, err error) {
	arrow, aw, _, margin, err := style.ComboButton()
	if err != nil {
		return out, err
	}
	out.arrowStyle = arrow
	out.body = gfc.Rect{Width: max(0, width-aw), Height: height}
	out.arrow = gfc.Rect{X: out.body.Width, Width: aw, Height: height}
	out.caption = gfc.Rect{X: int32(margin[0]), Y: int32(margin[1]), Width: max(0, out.body.Width-int32(margin[0]+margin[2])), Height: max(0, height-int32(margin[1]+margin[3]))}
	return out, err
}
