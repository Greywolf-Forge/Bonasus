//go:build libgodot && linux && amd64 && cgo

package window

import "errors"

type fileFocus uint8

const (
	fileFocusNone fileFocus = iota
	fileFocusName
	fileFocusPath
	fileFocusFolders
	fileFocusFiles
)

type fileEditState struct {
	text               string
	caret, first, last int
	selected           bool
}

type fileInputState struct {
	present    bool
	focus      fileFocus
	name, path fileEditState
}

func (m *fileModal) inputState() (fileInputState, error) {
	var state fileInputState
	if m.controls == nil {
		return state, nil
	}
	if m.controls.root == nil || m.name == nil || m.path == nil || m.tables == nil || m.tables.body == nil {
		return state, errors.New("cannot snapshot incomplete file chooser input")
	}
	state.present = true
	s := scene{w: m.w}
	if focus := s.focusOwner(m.shield); focus != nil {
		switch focus {
		case m.name:
			state.focus = fileFocusName
		case m.path:
			state.focus = fileFocusPath
		case m.tables.folders:
			state.focus = fileFocusFolders
		case m.tables.files:
			state.focus = fileFocusFiles
		}
	}
	read := func(node nodeRef) fileEditState {
		v := fileEditState{text: s.text(node), caret: s.integer(node, "get_caret_column"), selected: s.integer(node, "has_selection") != 0}
		if v.selected {
			v.first = s.integer(node, "get_selection_from_column")
			v.last = s.integer(node, "get_selection_to_column")
		}
		return v
	}
	state.name, state.path = read(m.name), read(m.path)
	return state, s.err
}

func (m *fileModal) restoreInput(s *scene, state fileInputState) {
	if !state.present {
		s.set(m.name, "grab_focus")
		return
	}
	m.setName(state.name.text)
	if m.failure != nil {
		s.err = m.failure
		return
	}
	s.set(m.path, "set_text", state.path.text)
	var receiver nodeRef
	switch state.focus {
	case fileFocusName:
		receiver = m.name
	case fileFocusPath:
		receiver = m.path
	case fileFocusFolders:
		receiver = m.tables.folders
	case fileFocusFiles:
		receiver = m.tables.files
	}
	if receiver != nil {
		s.set(receiver, "grab_focus")
	}

	for _, edit := range []struct {
		node  nodeRef
		state fileEditState
	}{{m.name, state.name}, {m.path, state.path}} {
		s.set(edit.node, "set_caret_column", edit.state.caret)
		if edit.state.selected {
			s.set(edit.node, "select", edit.state.first, edit.state.last)
		} else {
			s.set(edit.node, "deselect")
		}
	}
}
