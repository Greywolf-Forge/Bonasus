//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

type TabDropDownState struct {
	Name                string
	ControlID           uint64 `json:",string"`
	Selected            int
	ItemCount           int
	PopupVisible        bool
	PopupWindowFocused  bool
	FocusedItem         int
	ControlFocusPresent bool
}

func (t *DialogTree) TabDropDownStates() ([]TabDropDownState, error) {
	if t == nil {
		return nil, nil
	}
	if !t.alive() {
		return nil, errDialogTreeRetired
	}
	if err := t.window.check(); err != nil {
		return nil, err
	}
	s := scene{w: t.window, tree: t}
	var rows []TabDropDownState
	for _, bound := range t.tabControls {
		if bound.kind != "DropDown" {
			continue
		}
		visible := s.integer(bound.node, "is_visible_in_tree")
		if s.err != nil {
			return nil, s.err
		}
		if visible == 0 {
			continue
		}
		popup := s.borrowedNode(bound.node, "get_popup")

		panel := s.singleInternalChild(popup, "PanelContainer")
		popupWindow := s.borrowedNode(panel, "get_window")
		viewport := s.borrowedNode(panel, "get_viewport")
		if s.err != nil {
			return nil, s.err
		}
		if popupWindow != popup || viewport != popup {
			return nil, errors.New("tab dropdown popup lost its own Window or viewport")
		}
		state := TabDropDownState{
			Name:                bound.name,
			ControlID:           uint64(s.integer(bound.node, "get_instance_id")),
			Selected:            s.integer(bound.node, "get_selected"),
			ItemCount:           s.integer(bound.node, "get_item_count"),
			PopupVisible:        s.integer(popup, "is_visible") != 0,
			PopupWindowFocused:  s.integer(popupWindow, "has_focus") != 0,
			FocusedItem:         s.integer(popup, "get_focused_item"),
			ControlFocusPresent: s.focusOwner(panel) != nil,
		}
		if s.err != nil {
			return nil, s.err
		}
		rows = append(rows, state)
	}
	return rows, nil
}
