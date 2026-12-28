//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"slices"
)

var errStaticDocumentRetired = errors.New("retired plain StaticEdit receiver")

func (d *staticDocument) nativeError() error {
	if d == nil {
		return errStaticDocumentRetired
	}
	if err := d.window.check(); err != nil {
		return err
	}
	if err := errors.Join(d.err, d.window.guiFailure, d.window.drawFailure); err != nil {
		return err
	}
	if d.retired || d.released {
		return errStaticDocumentRetired
	}
	return nil
}

func (d *staticDocument) operation(use func() error) (err error) {
	if d == nil {
		return errStaticDocumentRetired
	}
	if err = d.window.check(); err != nil {
		return err
	}
	drain := d.window.withNativeCall(func() { err = use() })
	err = errors.Join(err, drain)
	if err == nil {

		if err = d.current(); err != nil {
			return d.authoredFailure(err)
		}
	}
	return err
}

type staticDocumentSwap struct {
	document                 *staticDocument
	holderID, candidateID    uint64
	oldChildren, newChildren []uint64
	old, next                *staticEdit
	failed, finished         bool
}

func (r *staticDocumentSwap) finishNativeRetirement() error {
	if r.finished {
		return nil
	}
	d := r.document
	var cleanupErr, retirementErr error
	destroy := func(id uint64) {
		if id == 0 {
			return
		}
		s := scene{w: d.window}
		if node := s.objectByID(id); node != nil {
			retirementErr = errors.Join(retirementErr, d.window.destroySceneNode(node))
		}
		cleanupErr = errors.Join(cleanupErr, s.err)
	}
	destroy(r.holderID)
	destroy(r.candidateID)
	for i := len(r.oldChildren) - 1; i >= 0; i-- {
		destroy(r.oldChildren[i])
	}
	if r.failed {
		for i := len(r.newChildren) - 1; i >= 0; i-- {
			destroy(r.newChildren[i])
		}
	}
	if cleanupErr == nil {

		if r.old != nil {
			r.old.releaseSignals()
			r.old.root = nil
		}
		if r.failed && r.next != nil {
			r.next.releaseSignals()
			r.next.root = nil
		}
		r.finished = true
	}
	err := errors.Join(cleanupErr, retirementErr, d.err, d.window.guiFailure, d.window.drawFailure)
	if err != nil {
		d.fail(err)

		var closeErr error
		drain := d.window.withNativeCall(func() { closeErr = d.Close() })
		err = errors.Join(err, closeErr, drain)
	}
	return errors.Join(d.err, err)
}

func (d *staticDocument) retirePrepared(c *staticEdit, holder nodeRef) error {
	s := scene{w: d.window}
	r := &staticDocumentSwap{document: d, next: c, failed: true}
	if holder != nil {
		r.holderID = uint64(s.integer(holder, "get_instance_id"))
	}
	if c != nil && c.root != nil {
		r.candidateID = uint64(s.integer(c.root, "get_instance_id"))
	}
	if s.err != nil {
		d.fail(s.err)
		return s.err
	}
	return d.window.withNativeCall(func() {
		d.window.nativeRetirements = append(d.window.nativeRetirements, r)
	})
}

func (d *staticDocument) Close() error {
	if d == nil || d.released || d.closing {
		return nil
	}
	if err := d.window.check(); err != nil {
		return err
	}
	wasAttached := !d.retired && d.attached
	d.retired, d.attached = true, false
	d.dropCapture()
	w := d.window
	if w.nativeCallDepth != 0 {
		if !d.closePending {
			d.closePending = true
			w.nativeRetirements = append(w.nativeRetirements, d)
			if wasAttached {
				s := scene{w: w}
				if root := s.objectByID(d.rootID); root != nil {
					s.set(root, "hide")
				}
				d.fail(s.err)
			}
		}
		return d.err
	}
	d.closePending = false
	d.closing = true
	defer func() { d.closing = false }()

	s := scene{w: w}
	root := s.objectByID(d.rootID)
	if s.err != nil {
		return errors.Join(d.err, s.err)
	}
	retirementErr := w.destroySceneNode(root)
	if d.edit != nil {
		d.edit.releaseSignals()
		d.edit.root = nil
	}
	for _, h := range d.bindings {
		h.Delete()
	}
	d.bindings = nil
	d.onTextChange, d.onCaretChange = nil, nil
	d.edit, d.root = nil, nil
	d.released = true
	w.staticDocuments = slices.DeleteFunc(w.staticDocuments, func(v *staticDocument) bool { return v == d })
	return errors.Join(d.err, retirementErr)
}

func (d *staticDocument) finishNativeRetirement() error {
	if d.closePending {
		return d.Close()
	}
	return nil
}

func (w *Window) hasLiveStaticDocument() bool {
	for _, d := range w.staticDocuments {
		if !d.retired && !d.released {
			return true
		}
	}
	return false
}
