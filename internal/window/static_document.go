//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
#include "gfc_signal.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"unicode/utf8"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type staticDocument struct {
	window                      *Window
	parent, root                nodeRef
	parentID, rootID            uint64
	style                       theme.Style
	metrics                     theme.StaticEditMetrics
	contents                    *staticDocumentContents
	edit                        *staticEdit
	bindings                    []cgo.Handle
	attached, retired, released bool
	closePending, closing       bool
	err                         error
	logical                     plainDocumentSelection
	onTextChange                func() error
	onCaretChange               func(int32, int32) error
}
type staticDocumentContents struct {
	text            string
	face            theme.FontFace
	centeredCaption bool
}

func (s *scene) newStaticDocument(parent nodeRef, style theme.Style, face theme.FontFace, rect gfc.Rect, text string) (d *staticDocument, err error) {
	if err = s.w.check(); err != nil {
		return nil, err
	}
	drain := s.w.withNativeCall(func() { d, err = s.newStaticDocumentHeld(parent, style, face, rect, text) })
	err = errors.Join(err, drain)
	if err == nil {
		if err = d.current(); err != nil {
			err = d.authoredFailure(err)
		}
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (s *scene) newStaticDocumentHeld(parent nodeRef, style theme.Style, face theme.FontFace, rect gfc.Rect, text string) (*staticDocument, error) {
	if err := s.w.check(); err != nil {
		return nil, err
	}
	if s.err != nil {
		return nil, s.err
	}
	if s.w.guiFailure != nil {
		return nil, s.w.guiFailure
	}
	if s.w.drawFailure != nil {
		return nil, s.w.drawFailure
	}
	metrics, err := style.PlainStaticEditMetrics()
	if err != nil {
		return nil, err
	}
	if parent == nil {
		return nil, errors.New("plain StaticEdit needs a live native parent")
	}
	parentID := uint64(s.integer(parent, "get_instance_id"))
	parent, err = s.staticDocumentParent(parentID)
	if err != nil {
		return nil, err
	}
	d := &staticDocument{window: s.w, parent: parent, parentID: parentID, style: style, metrics: metrics, logical: plainDocumentSelection{Anchor: -1},
		contents: &staticDocumentContents{text: text, face: face}}
	c, holder, err := d.prepare(rect, d.contents, nil, false)
	if err != nil {
		return nil, err
	}
	d.edit, d.root = c, c.root
	d.rootID = uint64(s.integer(c.root, "get_instance_id"))
	cleanup := func() error {

		if d.edit == c {
			d.edit = nil
		}
		return errors.Join(d.retirePrepared(c, holder), d.Close())
	}

	parent, err = s.staticDocumentParent(parentID)
	if err != nil {
		return nil, errors.Join(err, cleanup())
	}
	var failure C.x5_win_error
	h := cgo.NewHandle(func(int32) { d.attached = false; d.retired = true; d.dropCapture() })
	d.bindings = append(d.bindings, h)
	signal := C.CString("tree_exiting")
	ok := C.x5_scene_listen(s.w.native, unsafe.Pointer(c.root), signal, C.uintptr_t(h), 0, 0, &failure)
	C.free(unsafe.Pointer(signal))
	if ok == 0 || s.err != nil {
		if ok == 0 {
			err = errors.New(C.GoString(&failure.text[0]))
		} else {
			err = s.err
		}
		return nil, errors.Join(err, cleanup())
	}
	s.set(holder, "remove_child", c.root)
	if s.err != nil {
		return nil, errors.Join(s.err, cleanup())
	}

	d.attached = true
	s.set(parent, "add_child", c.root)
	if s.err == nil {
		s.err = d.current()
	}
	if s.err != nil || d.err != nil {
		d.fail(errors.Join(s.err, d.err))
		return nil, errors.Join(d.err, cleanup())
	}
	if err := d.retirePrepared(nil, holder); err != nil {
		d.fail(err)
		return nil, errors.Join(err, d.Close())
	}
	s.w.staticDocuments = append(s.w.staticDocuments, d)
	return d, nil
}

func (s *scene) staticDocumentParent(id uint64) (nodeRef, error) {
	return s.nativeControlParent(id, "plain StaticEdit")
}

func (s *scene) nativeControlParent(id uint64, name string) (nodeRef, error) {
	parent := s.objectByID(id)
	if parent == nil || s.integer(parent, "is_inside_tree") == 0 {
		return nil, errors.Join(s.err, fmt.Errorf("%s needs a live native parent", name))
	}
	host := s.sceneParent()
	if s.borrowedNode(parent, "get_viewport") != s.borrowedNode(host, "get_viewport") {
		return nil, errors.Join(s.err, fmt.Errorf("%s parent belongs to a foreign viewport", name))
	}
	return parent, s.err
}

func (d *staticDocument) prepare(rect gfc.Rect, contents *staticDocumentContents, retained *staticEditState, replacement bool) (*staticEdit, nodeRef, error) {
	text, face := contents.text, contents.face
	if !utf8.ValidString(text) {
		return nil, nil, errors.New("plain StaticEdit text is not valid UTF-8")
	}
	if rect.Width <= 0 || rect.Height <= 0 {
		return nil, nil, errors.New("plain StaticEdit needs positive bounds")
	}
	font, err := d.window.titleFont(face)
	if err != nil {
		return nil, nil, err
	}
	ink, err := d.window.staticEditInkX(font)
	if err != nil {
		return nil, nil, err
	}
	_, minimum, err := d.metrics.Queries(ink, font.metrics.Height(), font.metrics.MaxWidth)
	if err != nil {
		return nil, nil, err
	}
	c := &staticEdit{window: d.window, document: d, contents: contents, metrics: d.metrics, font: font, providerWidth: minimum[0], linkHover: -1,
		widget: gfc.ScreenWidget{Text: text, Rect: rect, NamedStyle: d.style, Justify: 1}}
	if contents.centeredCaption {
		c.widget.Justify = 4
	}
	if retained != nil {
		c.state = *retained
		if replacement {
			c.state.Scroll = [2]staticEditRangeState{}
		}
	} else {
		c.state.Content = minimum
	}
	s := scene{w: d.window, nativeGuard: d.nativeError}
	holder := s.make("Control")
	if s.err != nil {
		return nil, nil, errors.Join(s.err, d.retirePrepared(c, holder))
	}
	_, err = s.buildStaticEdit(holder, c)
	if err == nil {
		err = s.err
	}
	if err != nil {
		return nil, nil, errors.Join(err, d.retirePrepared(c, holder))
	}
	s.place(c.root, rect)
	if s.err != nil {
		return nil, nil, errors.Join(s.err, d.retirePrepared(c, holder))
	}
	return c, holder, nil
}
func (d *staticDocument) liveRoot() (nodeRef, error) {
	if err := d.nativeError(); err != nil {
		return nil, err
	}
	if !d.attached {
		return nil, errStaticDocumentRetired
	}
	s := scene{w: d.window}
	root := s.objectByID(d.rootID)
	if root == nil {
		return nil, errors.Join(s.err, errors.New("plain StaticEdit native root no longer exists"))
	}
	parent := s.nodeParent(root)
	if parent == nil || uint64(s.integer(parent, "get_instance_id")) != d.parentID {
		return nil, errors.Join(s.err, errors.New("plain StaticEdit native parent differs from its lifetime"))
	}
	return root, s.err
}
func (d *staticDocument) current() error {
	if d == nil || d.edit == nil {
		return errors.New("plain StaticEdit has no current receiver")
	}
	_, err := d.liveRoot()
	return err
}
func (d *staticDocument) Present(text string, face theme.FontFace) error {
	return d.operation(func() error {
		return d.presentHeld(&staticDocumentContents{text: text, face: face})
	})
}

func (d *staticDocument) PresentCenteredCaption(text string) error {
	return d.operation(func() error {
		if err := d.current(); err != nil {
			return err
		}
		return d.presentHeld(&staticDocumentContents{text: text, face: d.contents.face, centeredCaption: true})
	})
}

func (d *staticDocument) presentHeld(contents *staticDocumentContents) error {
	if err := d.current(); err != nil {
		return err
	}
	old := d.edit
	var retained *staticEditState
	if !contents.centeredCaption {
		retained = &old.state
	}
	c, holder, err := d.prepare(old.widget.Rect, contents, retained, true)
	if err != nil {
		return err
	}
	if d.edit != old {
		return errors.Join(errors.New("plain Present receiver changed during preparation"), d.retirePrepared(c, holder))
	}

	return d.commit(c, holder, contents)
}
func (d *staticDocument) Resize(rect gfc.Rect) error {
	return d.operation(func() error { return d.resizeHeld(rect) })
}

func (d *staticDocument) resizeHeld(rect gfc.Rect) error {
	if err := d.current(); err != nil {
		return err
	}
	if rect == d.edit.widget.Rect {
		return nil
	}
	old := d.edit
	c, holder, err := d.prepare(rect, d.contents, &d.edit.state, false)
	if err != nil {
		return err
	}
	if d.edit != old {
		return errors.Join(errors.New("plain Resize receiver changed during preparation"), d.retirePrepared(c, holder))
	}
	return d.commit(c, holder, d.contents)
}
func (d *staticDocument) commit(next *staticEdit, holder nodeRef, contents *staticDocumentContents) error {
	return d.commitText(next, holder, contents, nil)
}
func (d *staticDocument) commitText(next *staticEdit, holder nodeRef, contents *staticDocumentContents, authored *plainDocumentSelection) error {
	return d.operation(func() error { return d.commitTextHeld(next, holder, contents, authored) })
}

func (d *staticDocument) commitTextHeld(next *staticEdit, holder nodeRef, contents *staticDocumentContents, authored *plainDocumentSelection) (err error) {
	if err := d.current(); err != nil {
		return errors.Join(err, d.retirePrepared(next, holder))
	}
	old := d.edit
	s := scene{w: d.window}
	ids := func(root nodeRef) []uint64 {
		var out []uint64
		for _, n := range s.children(root) {
			out = append(out, uint64(s.integer(n, "get_instance_id")))
		}
		return out
	}
	oldChildren, newChildren := ids(d.root), ids(next.root)
	candidateID := uint64(s.integer(next.root, "get_instance_id"))
	holderID := uint64(s.integer(holder, "get_instance_id"))
	if s.err == nil {
		err = d.current()
	} else {
		err = s.err
	}
	if err != nil {
		return errors.Join(err, d.retirePrepared(next, holder))
	}

	changed := contents != d.contents
	if authored != nil && d.logical.Anchor != -1 {

		d.logical = plainDocumentSelection{Anchor: -1}
	}
	if changed {
		d.dropCapture()
	}
	receipt := &staticDocumentSwap{document: d, holderID: holderID, candidateID: candidateID,
		oldChildren: oldChildren, newChildren: newChildren, old: old, next: next}
	d.window.nativeRetirements = append(d.window.nativeRetirements, receipt)
	d.edit = nil
	defer func() {
		if err != nil {
			receipt.failed = true
			d.fail(err)

			if d.edit == next {
				d.edit = nil
			}
			err = errors.Join(d.err, d.Close())
		}
	}()
	for i := len(oldChildren) - 1; i >= 0; i-- {
		child := s.objectByID(oldChildren[i])
		if child == nil {
			return errors.Join(s.err, errors.New("native document child retired during replacement"))
		}
		if s.nodeParent(child) != d.root {
			return errors.Join(s.err, errors.New("native document child changed parent during replacement"))
		}
		s.set(d.root, "remove_child", child)
		if s.err != nil {
			return s.err
		}
		if _, e := d.liveRoot(); e != nil {
			return e
		}
	}
	d.contents = contents
	d.edit = next
	next.root = d.root
	s.nativeGuard = func() error {
		if err := d.nativeError(); err != nil {
			return err
		}
		if d.edit != next || d.contents != contents {
			return errors.New("plain document receiver replaced during transfer")
		}
		_, err := d.liveRoot()
		return err
	}
	for _, id := range newChildren {
		child := s.objectByID(id)
		candidateRoot := s.objectByID(candidateID)
		if child == nil || candidateRoot == nil {
			return errors.Join(s.err, errors.New("prepared document child retired during replacement"))
		}
		if s.nodeParent(child) != candidateRoot {
			return errors.Join(s.err, errors.New("prepared document child changed parent before transfer"))
		}
		s.set(candidateRoot, "remove_child", child)
		if s.err != nil {
			return s.err
		}
		if _, e := d.liveRoot(); e != nil {
			return e
		}

		child = s.objectByID(id)
		if child == nil {
			return errors.Join(s.err, errors.New("prepared document child disappeared on detach"))
		}
		if s.nodeParent(child) != nil {
			return errors.Join(s.err, errors.New("prepared document child was not detached"))
		}
		s.set(d.root, "add_child", child)
		if s.err != nil {
			return s.err
		}
		if _, e := d.liveRoot(); e != nil {
			return e
		}
		child = s.objectByID(id)
		if child == nil || s.nodeParent(child) != d.root {
			return errors.Join(s.err, errors.New("prepared document child did not reach the live parent"))
		}
	}
	s.place(d.root, next.widget.Rect)
	if s.err != nil {
		return s.err
	}
	if _, e := d.liveRoot(); e != nil {
		return e
	}
	if p := d.window.staticScrollPress; p != nil && p.drag == nil {
		if _, err := d.window.staticScrollControl(); err != nil {
			return err
		}
	}
	if authored != nil {
		d.logical = *authored
	}
	return nil
}
func (d *staticDocument) dropCapture() {
	w := d.window
	if p := w.staticArrowPress; p != nil && p.key.document == d {
		w.staticArrowPress = nil
	}
	if p := w.staticScrollPress; p != nil && p.key.document == d {
		w.staticScrollPress = nil
	}
}
func (d *staticDocument) fail(err error) {
	if err == nil {
		return
	}
	if d.err == nil {
		d.err = fmt.Errorf("plain StaticEdit stopped after native effects: %w", err)
	}
	if d.window.guiFailure == nil {
		d.window.guiFailure = d.err
	}
}
func (w *Window) closeStaticDocuments() error {
	var err error
	for _, d := range append([]*staticDocument(nil), w.staticDocuments...) {
		err = errors.Join(err, d.Close())
	}
	return err
}
func (w *Window) stopNativeControls(err error) error {
	return errors.Join(err, w.closeNativeTables(), w.closeStaticDocuments())
}

var errLiveStaticDocuments = errors.New("retire native StaticEdit documents before invalidating their font/image source")

func (w *Window) requireNoNativeControls() error {
	for _, table := range w.nativeTables {
		if !table.released {
			return errors.New("retire native Tables before invalidating their font/image source")
		}
	}
	for _, d := range w.staticDocuments {
		if !d.released {
			return errLiveStaticDocuments
		}
	}
	return nil
}
