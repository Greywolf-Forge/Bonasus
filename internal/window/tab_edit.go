//go:build libgodot && linux && amd64 && cgo

package window

import (
	"runtime/cgo"
	"unicode/utf8"

	"bonasusx5/internal/gfc"
)

type tabEdit struct {
	node        nodeRef
	source      gfc.ControlSource
	shown, sent string
	noAcquire   bool
	inputLimit  int
	replacement uint64
}

func (s *scene) mountTabEdit(node nodeRef, key gfc.PaintTarget, n gfc.Node, signal cgo.Handle, sourceManaged bool) {
	s.set(node, "set_text", n.Text)
	s.set(node, "set_h_size_flags", 3)
	s.set(node, "set_v_size_flags", 4)
	if s.err != nil {
		return
	}
	if n.NamedStyle.Name != "" {
		face, err := n.NamedStyle.EditFont()
		if err == nil {
			err = s.standardEdit(node, n.NamedStyle, face)
		}
		if err != nil {
			s.err = err
			return
		}
	}
	s.bindTabEdit(node, key, n, signal)
	if s.err != nil || n.NamedStyle.Name == "" || n.Bounds != nil || sourceManaged {
		return
	}

	sizes, err := s.tree.tabMount.tabLeafQueries(s, key, n.Kind, n.NamedStyle)
	if err != nil {
		s.err = err
		return
	}
	preferred := sizes[1]
	s.set(node, "set_custom_minimum_size", vec2{float32(preferred[0]), float32(preferred[1])})
}

func (s *scene) bindTabEdit(node nodeRef, key gfc.PaintTarget, n gfc.Node, signal cgo.Handle) {
	if s.err != nil {
		return
	}
	edit := &tabEdit{node: node, shown: n.Text}
	edit.presentDocument(s, n.Text, nil, n.EditReplacement)
	if s.tree.tabEdits == nil {
		s.tree.tabEdits = make(map[gfc.PaintTarget]*tabEdit)
	}
	s.tree.tabEdits[key] = edit
	w := s.w
	blur := cgo.NewHandle(func(string) {
		tree := w.gui
		if !edit.noAcquire || !tree.alive() || tree.tabEdits[key] != edit {
			return
		}
		current := scene{w: w, tree: tree}
		current.set(node, "set_focus_mode", 0)
		if current.err != nil {
			tree.inputError = current.err
		}
	})
	s.tree.textSignals = append(s.tree.textSignals, blur)
	s.listenText(node, "focus_exited", false, blur)
	if signal == 0 {
		return
	}
	target := signal.Value().(*signalTarget)
	handle := cgo.NewHandle(func(value string) {

		tree := w.gui
		if !tree.alive() || tree.tabEdits[key] != edit {
			return
		}
		edit.shown, edit.sent = value, value
		target.inbox.Post(gfc.Input{Frame: target.frame, Dialog: key.Owner, Control: key.Index, Text: value, ControlSource: &edit.source})
	})
	s.tree.textSignals = append(s.tree.textSignals, handle)
	s.listenText(node, "text_changed", true, handle)
}

func (e *tabEdit) setInputPolicy(s *scene, ignoreMouse, noAcquire bool) {
	e.noAcquire = noAcquire
	mode := 2
	if noAcquire && s.integer(e.node, "has_focus") == 0 {
		mode = 0
	}
	s.set(e.node, "set_focus_mode", mode)
	s.tabMouseFilter(e.node, ignoreMouse)
}

func (e *tabEdit) presentDocument(s *scene, text string, source *gfc.ControlSource, replacement uint64) {
	rewrite := e.replacement != replacement
	if e.presentText(text, source) || rewrite {
		s.set(e.node, "set_text", text)
		if rewrite {
			s.set(e.node, "deselect")
			s.set(e.node, "set_caret_column", utf8.RuneCountInString(text))
		}
	}
	e.replacement = replacement
}

func (e *tabEdit) presentText(text string, source *gfc.ControlSource) bool {
	if (source == &e.source && text != e.sent) || text == e.shown {
		return false
	}
	e.shown = text
	return true
}
