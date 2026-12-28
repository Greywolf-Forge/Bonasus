//go:build libgodot && linux && amd64 && cgo

package window

import "errors"

var errDialogTreeRetired = errors.New("retired GFC native tree")

func (t *DialogTree) alive() bool {
	return t != nil && t.root != nil && !t.retired
}

func (t *DialogTree) current() bool {
	if !t.alive() {
		return false
	}
	main := t.window.gui
	return main.alive() && (main == t || main.popup == t)
}

func (t *DialogTree) nativeError() error {
	if t == nil {
		return nil
	}
	if !t.alive() {
		return errors.Join(errDialogTreeRetired, t.callbackError())
	}
	return t.callbackError()
}

func (t *DialogTree) retireInput() {
	if t == nil || t.retired {
		return
	}
	accepted := t.current()
	if controlInputTraceEnabled {
		observeControlInput("tree-retire", map[string]any{"Tree": controlInputTree(t), "Accepted": accepted, "Press": controlInputPress(t.window.buttonPointer.pressed), "PendingRelease": t.window.pendingRelease != nil})
	}
	if t.popup != nil {
		t.popup.retireInput()
	}
	for _, edit := range t.staticEdits {
		edit.cancelLinkPress()
		edit.cancelArrowPress()
		edit.cancelScrollPress()
	}
	for _, spin := range t.spinControls {

		if spin.tree == t {
			spin.hold.Cancel()
			spin.held = -1
		}
	}
	if accepted {
		t.window.noteGUIEffect()
	}
	if t.window.gui == t {
		t.window.buttonPointer = buttonPointer{}
		if p := t.window.pendingRelease; p != nil && p.tree == t {
			t.window.pendingRelease = nil
		}
		t.window.nativeButtonEdge = nil
		t.window.gui = nil
	}
	t.retired = true
}

func (t *DialogTree) retirePullDown(wasMain bool) error {
	w := t.window
	if p := w.pullDown; p != nil && p.button != nil &&
		(p.button.form == t || t.popup != nil && p.button.form == t.popup ||
			wasMain && p.button.form == nil) {
		return p.close()
	}
	return nil
}

func (t *DialogTree) hideRetired() error {
	s := scene{w: t.window}
	hide := func(node nodeRef) {
		if node != nil && s.integer(node, "is_class", "CanvasItem") != 0 {
			s.set(node, "hide")
		}
	}
	if t.root == t.window.guiRoot {
		for _, child := range s.children(t.root) {
			hide(child)
		}
	} else {
		hide(t.root)
	}
	if m := t.tabMount; m != nil {
		hide(m.ordinary)
		hide(m.modal)
		hide(m.aboveHUD)
	}
	if t.popup != nil {
		s.err = errors.Join(s.err, t.popup.hideRetired())
	}
	return s.err
}

func (t *DialogTree) finishNativeRetirement() error {
	if t.closePending {
		return t.Close()
	}
	return nil
}
