//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"errors"
	"runtime/cgo"
)

type staticEditTarget struct {
	key      controlKey
	document *staticDocument
}
type staticEditReceipt struct {
	input    gfc.Input
	contents *staticDocumentContents
}
type staticEditVersion struct {
	frame    *gfc.Frame
	contents *staticDocumentContents
}

func (c *staticEdit) target() staticEditTarget {
	return staticEditTarget{key: c.key, document: c.document}
}
func (c *staticEdit) receipt() staticEditReceipt {
	if c.document != nil {
		return staticEditReceipt{contents: c.contents}
	}
	return staticEditReceipt{input: c.input}
}
func (c *staticEdit) version() staticEditVersion {
	if c.document != nil {
		return staticEditVersion{contents: c.contents}
	}
	return staticEditVersion{frame: c.tree.frame}
}
func (c *staticEdit) accepts(r staticEditReceipt) bool {
	if c.document != nil {
		return !c.document.retired && r.contents != nil && r.contents == c.contents
	}
	return c.tree.alive() && r.contents == nil && r.input.StaticEditCurrent(c.tree.frame)
}
func (c *staticEdit) inputCurrent() bool { return c.accepts(c.receipt()) }
func (c *staticEdit) current() bool {
	if c.document != nil {
		d := c.document
		return !d.retired && d.attached && d.edit == c && d.root != nil && d.contents == c.contents
	}
	return c.tree.current()
}
func (c *staticEdit) hostRoot() nodeRef {
	if c.document != nil {
		return c.document.parent
	}
	return c.tree.root
}
func (c *staticEdit) inputError() error {
	if c.document != nil {
		return c.document.err
	}
	return c.tree.inputError
}
func (c *staticEdit) fail(err error) {
	if err == nil {
		return
	}
	if c.document != nil {
		c.document.fail(c.inputResult(err))
		return
	}
	if c.tree.inputError == nil {
		c.tree.inputError = err
	}
}
func (c *staticEdit) keepSignal(h cgo.Handle) {
	if c.document != nil {
		c.bindings = append(c.bindings, h)
		return
	}
	c.tree.textSignals = append(c.tree.textSignals, h)
}
func (c *staticEdit) releaseSignals() {
	for _, h := range c.bindings {
		h.Delete()
	}
	c.bindings = nil
}
func (c *staticEdit) paintReport() *SceneReport {
	if c.document != nil {
		return &c.nativeReport
	}
	return &c.tree.report
}
func (w *Window) staticEditReceiver(target staticEditTarget) *staticEdit {
	if target.document != nil {
		d := target.document
		if d.window == w && !d.retired && d.attached && d.edit != nil && d.edit.current() {
			return d.edit
		}
		return nil
	}
	return w.staticEditControl(target.key)
}
func (w *Window) staticEditTrees() []*DialogTree {
	if !w.gui.alive() {
		return nil
	}
	trees := []*DialogTree{w.gui}
	if w.gui.popup.alive() {
		trees = append(trees, w.gui.popup)
	}
	return trees
}

func (w *Window) currentStaticEdits() []*staticEdit {
	var out []*staticEdit
	for _, tree := range w.staticEditTrees() {
		if tree != nil {
			out = append(out, tree.staticEdits...)
		}
	}
	for _, d := range w.staticDocuments {
		if !d.retired && d.attached && d.edit != nil {
			out = append(out, d.edit)
		}
	}
	return out
}

func (c *staticEdit) candidateScene() scene {
	s := scene{w: c.window, tree: c.tree}
	if c.document != nil {
		s.nativeGuard = c.document.nativeError
	}
	return s
}

func (c *staticEdit) liveScene() scene {
	s := c.candidateScene()
	if c.document != nil {
		s.nativeGuard = func() error {
			if err := c.document.nativeError(); err != nil {
				return err
			}
			if !c.current() {
				return errStaticDocumentRetired
			}
			_, err := c.document.liveRoot()
			return err
		}
	}
	return s
}

func (c *staticEdit) inputResult(err error) error {
	if err == nil || c.document == nil || !errors.Is(err, errStaticDocumentRetired) {
		return err
	}
	d := c.document
	if d.err != nil || d.window.guiFailure != nil || d.window.drawFailure != nil {
		return errors.Join(err, d.err, d.window.guiFailure, d.window.drawFailure)
	}
	var retiredOnly func(error) bool
	retiredOnly = func(e error) bool {
		if e == nil || e == errStaticDocumentRetired {
			return true
		}
		if many, ok := e.(interface{ Unwrap() []error }); ok {
			parts := many.Unwrap()
			if len(parts) == 0 {
				return false
			}
			for _, part := range parts {
				if !retiredOnly(part) {
					return false
				}
			}
			return true
		}
		if one, ok := e.(interface{ Unwrap() error }); ok {
			inner := one.Unwrap()
			return inner != nil && retiredOnly(inner)
		}
		return false
	}
	if retiredOnly(err) {
		return nil
	}
	return err
}
