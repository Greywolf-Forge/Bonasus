//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"errors"
	"maps"
	"reflect"
	"runtime/cgo"
)

func (t *DialogTree) canUpdateControls(screen uint64) (bool, error) {
	w := t.window
	if screen == 0 && t.tabMount != nil ||
		w.pullDown != nil || w.staticLinkPress != nil ||
		w.buttonPointer.pressed != nil || w.alternatePointer.pressed != nil || w.nativeButtonEdge != nil || w.pendingRelease != nil {
		return false, nil
	}
	held, err := w.HeldButtons()
	if err != nil || w.staticArrowPress == nil && w.staticScrollPress == nil {
		if screen != 0 {
			held &^= w.groundInput.heldButtons()
		}
		return held == 0, err
	}
	if screen == 0 || held != 1 || w.staticArrowPress != nil && w.staticScrollPress != nil {
		return false, nil
	}
	var bar *tabScrollBar
	if p := w.staticScrollPress; p != nil {
		bar = p.panel
	} else {
		bar = w.staticArrowPress.panel
	}
	if bar != nil && bar.client.screen == t && t.current() {
		for _, n := range t.scrolls {
			if n.panel == bar.client {
				return n.key.screen != screen, nil
			}
		}
	}
	return false, nil
}

func (t *DialogTree) togglePopup(frame *gfc.Frame) (bool, error) {
	if !frame.OnlyPopupLayerToggled(t.frame) {
		return false, nil
	}
	forms, ok, err := t.preparePopupToggle(frame)
	if !ok || err != nil {
		return false, err
	}
	return true, t.applyPopupToggle(frame, forms)
}

func (t *DialogTree) preparePopupToggle(frame *gfc.Frame) ([]gfc.PopupForm, bool, error) {
	if !t.popupMounted(t.frame) {
		return nil, false, nil
	}
	if idle, err := t.canUpdateControls(0); err != nil || !idle {
		return nil, false, err
	}
	forms := frame.Forms()
	if (len(forms) == 0) != (t.popup != nil) {
		return nil, false, nil
	}
	return forms, true, nil
}

func (t *DialogTree) applyPopupToggle(frame *gfc.Frame, forms []gfc.PopupForm) error {
	w := t.window
	if t.popup != nil {
		w.noteGUIEffect()
		if err := t.popup.Close(); err != nil {
			return err
		}
		t.popup = nil
	} else {
		s := scene{w: w, previous: t, nativeGuard: func() error { return w.guiFailure }}
		popup := s.createPopupLayer(frame, forms, nil)
		s.tree = popup
		if !s.checkNativeGuard() {
			return errors.Join(s.err, popup.Close())
		}
		w.noteGUIEffect()
		s.set(w.guiRootParent, "add_child", popup.root)
		popup.presentForms(&s, nil, nil)
		if !s.checkNativeGuard() {
			return errors.Join(s.err, popup.Close())
		}
		t.popup = popup
	}
	if err := t.nativeError(); err != nil {
		return err
	}
	w.buttonPointer, w.alternatePointer = buttonPointer{}, buttonPointer{}
	t.presentPaint(frame)
	return w.refreshCursor()
}

func (t *DialogTree) presentForms(s *scene, focus *formFocus, old *DialogTree) {
	if s.checkNativeGuard() {
		s.err = s.refreshSurfaces(t.formSurfaces)
	}
	if s.checkNativeGuard() {
		t.focusPresentedForm(s, focus, old)
	}
	if s.checkNativeGuard() {
		s.err = t.refreshButtonVisuals(s)
	}
	if s.checkNativeGuard() {
		s.err = errors.Join(t.observeResolutionChild(), t.nativeError())
	}
}

func samePopupForms(current, previous []gfc.PopupForm) bool {
	return reflect.DeepEqual(current, previous)
}

func (t *DialogTree) popupMounted(frame *gfc.Frame) bool {
	forms := frame.Forms()
	if t.popup == nil {
		return len(forms) == 0
	}
	return t.popup.alive() && frame.SameOwner(t.popup.frame) && samePopupForms(forms, t.popup.report.Forms)
}

func (s *scene) createPopupLayer(frame *gfc.Frame, forms []gfc.PopupForm, old *DialogTree) *DialogTree {
	if old != nil && !frame.SameOwner(old.frame) {
		old = nil
	}
	root := s.make("Control")
	if s.err != nil {
		return nil
	}
	t := &DialogTree{window: s.w, root: root, frame: frame, drafts: make(map[uint64]map[int32]string), spins: make(map[uint64]map[int32]*formSpinState), pulls: make(map[uint64]formPullDownGroups), formPullDowns: make(map[formPullDownKey]*pullDownButton)}
	t.formPositions = make(map[uint64]*formOrigin, len(forms))
	for _, form := range forms {
		pos := new(formOrigin)
		if old != nil && old.formPositions[form.Handle()] != nil {
			*pos = *old.formPositions[form.Handle()]
			pos.scroll = nil
		}
		t.formPositions[form.Handle()] = pos
		var prior formPullDownGroups
		if old != nil {
			t.spins[form.Handle()] = cloneFormSpins(old.spins[form.Handle()], form.Content)
			prior = old.pulls[form.Handle()]
		}
		t.pulls[form.Handle()] = cloneFormPullDowns(prior, form.Content)
		if old != nil && old.drafts[form.Handle()] != nil {
			t.drafts[form.Handle()] = maps.Clone(old.drafts[form.Handle()])
		}
	}
	if s.w.input != nil {
		t.signal = cgo.NewHandle(&signalTarget{popup: t, frame: frame, inbox: s.w.input, drafts: t.drafts, spins: t.spins, pulls: t.pulls})
	}
	builder := scene{w: s.w, tree: t}
	builder.set(root, "set_mouse_filter", 2)
	builder.set(root, "set_z_index", 2)
	builder.set(root, "set_anchors_and_offsets_preset", 15)

	rail := builder.add(root, "VBoxContainer")
	builder.set(rail, "set_mouse_filter", 2)
	builder.set(rail, "set_anchors_and_offsets_preset", 1)
	for side, offset := range []float64{-38, 102, -6, 102} {
		builder.set(rail, "set_offset", side, offset)
	}
	builder.set(rail, "add_theme_constant_override", "separation", 6)
	for _, form := range forms {
		if builder.err == nil {

			if panel := builder.drawForm(root, form, 1, rail, t, old); panel != nil {

				c := panel.client
				c.screen = t
				if old != nil {
					if pos := old.formPositions[form.Handle()]; pos != nil && pos.scroll != nil {
						c.offset = pos.scroll.offset
					}
				}
				t.formPositions[form.Handle()].scroll = c
				t.screenScrolls = append(t.screenScrolls, panel)
			}
		}
	}
	if t.resolutionChild != nil && old != nil && old.resolutionChild != nil && t.resolutionChild.serial == old.resolutionChild.serial {
		t.resolutionChild.first = old.resolutionChild.first
		t.resolutionChild.verifying = old.resolutionChild.verifying

		t.resolutionChild.expired = old.resolutionChild.expired
	}
	s.err = builder.err
	return t
}
