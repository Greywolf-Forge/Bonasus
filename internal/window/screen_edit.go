//go:build libgodot && linux && amd64 && cgo

package window

import (
	"runtime/cgo"

	"bonasusx5/internal/gfc"
)

func (s *scene) bindScreenEdit(node nodeRef, key gfc.PaintTarget, v gfc.ScreenWidget, signal cgo.Handle) {
	if s.err != nil {
		return
	}
	field := &tabEdit{node: node, sent: v.Text, inputLimit: v.Edit.InputLimit()}
	if s.tree.screenEdits == nil {
		s.tree.screenEdits = make(map[gfc.PaintTarget]*tabEdit)
	}
	s.tree.screenEdits[key] = field
	field.presentDocument(s, v.Text, v.Edit.Source, v.Edit.Replacement)
	if signal == 0 || s.err != nil {
		return
	}
	target := signal.Value().(*signalTarget)
	w := s.w
	h := cgo.NewHandle(func(value string) {
		if !target.tree.current() || target.tree.screenEdits[key] != field {
			return
		}
		limit := field.inputLimit
		current := scene{w: w, tree: target.tree}
		if gfc.EditUnits(value) > limit {
			caret := current.integer(node, "get_caret_column")
			value, caret = gfc.FitEdit(field.shown, value, caret, limit)
			current.set(node, "set_text", value)
			current.set(node, "set_caret_column", caret)
			if current.err != nil {
				target.tree.inputError = current.err
				return
			}
		}
		if !target.tree.current() || current.err != nil || value == field.shown {
			return
		}
		field.shown, field.sent = value, value
		target.inbox.Post(gfc.Input{Frame: target.frame, Dialog: key.Owner, Control: target.tree.logicalSlot(key.Owner, key.Index), ControlSource: &field.source, Text: value})
	})
	s.tree.textSignals = append(s.tree.textSignals, h)
	s.listenText(node, "text_changed", true, h)
}
