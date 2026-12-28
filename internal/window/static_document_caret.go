//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/gfc"
)

type plainDocumentSelection struct{ Caret, Anchor int32 }

func (s plainDocumentSelection) hasSelection() bool { return s.Anchor != -1 && s.Anchor != s.Caret }
func (s plainDocumentSelection) sameRequest(position int32, flags uint32) bool {
	return flags&0x80 == 0 && position == s.Caret && !s.hasSelection()
}
func (s plainDocumentSelection) moved(position, count int32) plainDocumentSelection {
	next := s
	next.Caret = min(max(position, 0), count)
	if s.hasSelection() {
		next.Anchor = -1
	}
	return next
}

func (d *staticDocument) SetText(text string) error {
	return d.operation(func() error { return d.setTextHeld(text) })
}

func (d *staticDocument) setTextHeld(text string) error {
	if err := d.current(); err != nil {
		return err
	}
	oldEdit, oldContents, oldLogical, oldState := d.edit, d.contents, d.logical, d.edit.state
	contents := &staticDocumentContents{text: text, face: d.contents.face}
	c, holder, err := d.prepare(d.edit.widget.Rect, contents, &d.edit.state, true)
	if err != nil {
		return err
	}
	refuse := func(err error) error { return errors.Join(err, d.retirePrepared(c, holder)) }
	count, err := plainTextLength(text)
	if err != nil {
		return refuse(err)
	}
	initial := d.logical
	if initial.Anchor != -1 {
		initial = plainDocumentSelection{Anchor: -1}
	}
	next := initial
	if !initial.sameRequest(math.MaxInt32, 0x11) {
		next = initial.moved(math.MaxInt32, count)
		geometry, err := c.prepareEndpoint(next.Caret)
		if err != nil {
			return refuse(err)
		}
		offset, err := c.caretOffset(geometry)
		if err != nil {
			return refuse(err)
		}
		if err = c.applyCaretGeometry(c.candidateScene(), geometry, offset); err != nil {
			return refuse(err)
		}
	}
	if err = d.current(); err != nil {
		return refuse(err)
	}
	if d.edit != oldEdit || d.contents != oldContents || d.logical != oldLogical || d.edit.state != oldState {
		return refuse(errors.New("plain SetText receiver changed during preparation"))
	}
	if err = d.commitText(c, holder, contents, &next); err != nil {
		return err
	}

	if d.onTextChange != nil {
		if err = d.onTextChange(); err != nil {
			return d.authoredFailure(err)
		}
	}
	if err = d.current(); err != nil {
		return d.authoredFailure(err)
	}
	return nil
}

func (d *staticDocument) SetCaretPosition(position int32, flags uint32) error {
	return d.operation(func() error { return d.setCaretPositionHeld(position, flags) })
}

func (d *staticDocument) setCaretPositionHeld(position int32, flags uint32) error {
	if err := d.current(); err != nil {
		return err
	}
	if d.contents.centeredCaption {
		return errors.New("formatted document has no plain caret")
	}
	if d.logical.sameRequest(position, flags) {
		return nil
	}
	if flags&^uint32(0xd1) != 0 {
		return errors.New("plain caret keyboard/notification mode is not bound")
	}
	oldEdit, oldContents, oldLogical, oldState := d.edit, d.contents, d.logical, d.edit.state
	count, err := plainTextLength(d.contents.text)
	if err != nil {
		return err
	}
	next := d.logical.moved(position, count)
	var geometry *plainCaretGeometry
	offset := d.edit.state.Offset
	if flags&0x40 == 0 {
		g, err := d.edit.plainEndpoint(next.Caret)
		if err != nil {
			return err
		}
		offset, err = d.edit.caretOffset(g)
		if err != nil {
			return err
		}
		geometry = &g
	}
	if err = d.current(); err != nil {
		return err
	}
	if d.edit != oldEdit || d.contents != oldContents || d.logical != oldLogical || d.edit.state != oldState {
		return errors.New("plain caret receiver changed during geometry query")
	}

	old := d.logical.Caret
	d.logical = next
	if geometry != nil {
		if err = d.edit.applyCaretGeometry(d.edit.liveScene(), *geometry, offset); err != nil {
			return d.authoredFailure(err)
		}
	}
	if err = d.current(); err != nil {
		return d.authoredFailure(err)
	}
	if flags&1 == 0 && d.onCaretChange != nil {
		if err = d.onCaretChange(old, next.Caret); err != nil {
			return d.authoredFailure(err)
		}
	}
	if err = d.current(); err != nil {
		return d.authoredFailure(err)
	}
	return nil
}
func (c *staticEdit) caretOffset(g plainCaretGeometry) ([2]int32, error) {
	if _, err := c.caretExtent(g); err != nil {
		return c.state.Offset, err
	}
	return gfc.StaticEditEnsureLine(c.state.Offset, c.state.Client, c.metrics.View,
		gfc.StaticEditCaretLine{X: g.X, Y: g.Y, Height: g.Height, DocumentHeight: g.DocumentHeight})
}
func (c *staticEdit) caretExtent(g plainCaretGeometry) (int32, error) {
	extent := int64(g.DocumentHeight) + int64(c.metrics.View[1]) + int64(c.metrics.View[3])
	if extent <= 0 || extent > math.MaxInt32 {
		return 0, fmt.Errorf("actual plain document extent exceeds source coordinates")
	}
	return int32(extent), nil
}
func (c *staticEdit) applyCaretGeometry(s scene, g plainCaretGeometry, offset [2]int32) error {
	if !s.checkNativeGuard() {
		return s.err
	}

	extent, _ := c.caretExtent(g)

	c.textHeight = g.DocumentHeight
	c.state.Content[1] = extent
	c.state.Offset = offset
	c.placeText(&s)
	c.syncBars(&s)
	return s.err
}
func (d *staticDocument) authoredFailure(err error) error {
	d.fail(err)
	return errors.Join(d.err, d.Close())
}
