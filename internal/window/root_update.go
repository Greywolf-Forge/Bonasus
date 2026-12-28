//go:build libgodot && linux && amd64 && cgo

package window

import (
	"slices"

	"bonasusx5/internal/gfc"
)

func (t *DialogTree) updateRoots(frame *gfc.Frame, cells map[disabledCellID]disabledCellState, pulses map[disabledCellID]pulseCellState) (bool, string, error) {
	update, reason := frame.DisplayRootUpdate(t.frame)
	if update == nil {
		return false, reason, nil
	}
	var forms []gfc.PopupForm
	if update.TogglePopup {
		var ok bool
		var err error
		forms, ok, err = t.preparePopupToggle(frame)
		if !ok || err != nil {
			return false, "mount-popup", err
		}
	} else if !t.popupMounted(frame) {
		return false, "mount-popup", nil
	}
	if update.Added != nil {
		if ok, err := t.canAppendScreen(*update.Added); !ok || err != nil {
			return false, "mount-added", err
		}
	}
	id := update.Screen
	layer := t.screenLayers[id]
	if layer.mounted == nil || len(layer.mounted) != len(update.Previous) {
		return false, "mount-layer", nil
	}
	var help *screenHelp
	if update.Help != nil {
		for _, h := range t.help {
			if h.owner == id {
				help = h
				break
			}
		}
		if help == nil {
			return false, "mount-help", nil
		}
	}
	slots := t.composeSlots(id, update.Previous)

	scrollIndex := make(map[controlKey]int)
	for i, n := range t.scrolls {
		scrollIndex[n.key] = i
	}
	s := scene{w: t.window, tree: t, paintFrame: frame, disabledCells: cells, pulseCells: pulses, nativeGuard: func() error { return t.window.guiFailure }}
	var lists []listReplacement
	var tables []*tableView
	var panels []panelResize
	idle := update.TogglePopup
	for _, edit := range update.Edits {
		key := gfc.PaintTarget{Owner: id, Index: slots.physical[edit.Index]}
		w := edit.Widget
		if !idle && (w.Kind == "ArtCheck" || w.Kind == "Flag" || w.Kind == "ArtButton" && !w.EndTurnButton ||
			w.Kind == "MultiList" || w.Kind == "Table" || w.Kind == "Image" || edit.WasRect != w.Rect ||
			w.Kind == "Panel" && w.Hidden != edit.WasHidden) {
			ok, err := t.canUpdateControls(id)
			if err != nil || !ok {
				return false, "mount-gesture", err
			}
			idle = true
		}
		switch w.Kind {
		case "Flag":
			if layer.mounted[key.Index] == nil {
				return false, "mount-flag", nil
			}
			for node, target := range t.buttonTargets {
				if target.input.Dialog == id && target.input.Control == update.Previous[edit.Index] &&
					(node == t.window.buttonPointer.over || s.integer(node, "has_focus") != 0) {
					return false, "mount-flag-input", s.err
				}
			}
		case "MultiList":
			old := controlKey{id, edit.OldAllocation}
			scroll, ok := scrollIndex[old]
			if !ok {
				return false, "mount-list-scroll", nil
			}
			list, ok := s.listReplacement(key, old, layer.mounted[key.Index], scroll)
			if !ok || !s.checkNativeGuard() {
				return false, "mount-list", s.err
			}
			lists = append(lists, list)
		case "ArtButton", "ArtCheck":

			button := layer.mounted[key.Index]
			if button == nil && edit.WasHidden && !w.EndTurnButton && t.report.DeferredWidgets != 0 {
				continue
			}
			if button == nil || t.window.buttonPointer.pressed != nil ||
				t.window.alternatePointer.pressed != nil || t.window.pendingRelease != nil {
				return false, "mount-button", nil
			}
			busy := s.integer(button, "has_focus") != 0 || w.Kind == "ArtButton" && s.integer(button, "is_pressed") != 0 ||
				!w.EndTurnButton && button == t.window.buttonPointer.over ||
				w.Kind == "ArtCheck" && w.HighlightArt != "" && t.highlights[button] == nil
			if !s.checkNativeGuard() {
				return false, "", s.err
			}
			if busy {
				return false, "mount-button-input", nil
			}
		case "Label":

			if t.labels[key] == nil || layer.mounted[key.Index] == nil || w.HelpLabel || t.staticTips.targets[t.labels[key]] != nil {
				return false, "mount-label", nil
			}
		case "Image":
			node := layer.mounted[key.Index]
			if node == nil || t.staticTips.targets[node] != nil || t.hoverTargets[node] != nil {
				return false, "mount-image", nil
			}
		case "Table":
			old := controlKey{id, edit.OldAllocation}
			index, ok := scrollIndex[old]
			if !ok || t.window.activity != nil {
				return false, "mount-table", nil
			}
			view := t.hiddenTable(layer.mounted[key.Index], t.scrolls[index].control, old)
			if view == nil {
				return false, "mount-table", nil
			}
			tables = append(tables, view)
		case "ActionText":
			leaf := t.actionText[key]
			if leaf.button == nil || edit.WasRect != w.Rect && leaf.paint == nil {
				return false, "mount-action", nil
			}
		case "StackedBar":
			if !w.Hidden && t.bars[key] == nil {
				return false, "mount-bar", nil
			}
		case "Panel", "ScrollPanel":
			node := layer.mounted[key.Index]
			if node == nil {
				return false, "mount-panel", nil
			}
			if edit.WasHidden != w.Hidden {
				if _, err := w.NamedStyle.PassivePanel(); err != nil || t.staticTips.targets[node] != nil || t.hoverTargets[node] != nil {
					return false, "mount-panel-visibility", nil
				}
			}
			if w.Kind == "ScrollPanel" {
				if _, ok := scrollIndex[controlKey{id, edit.OldAllocation}]; !ok {
					return false, "mount-scroll", nil
				}
			} else if w.Rect != edit.WasRect {
				resize, ok, err := s.preparePanelResize(id, layer.mounted[key.Index], w)
				if err != nil || !ok {
					return false, "mount-panel-resize", err
				}
				panels = append(panels, resize)
			}
		}
	}
	oldOrder := make([]nodeRef, 0, layer.lastAuthored+1)
	newOrder := make([]nodeRef, 0, layer.lastAuthored+1)
	for i, physical := range slots.physical {
		if n := layer.mounted[t.physicalSlot(id, i)]; n != nil {
			oldOrder = append(oldOrder, n)
		}
		if n := layer.mounted[physical]; n != nil {
			newOrder = append(newOrder, n)
		}
	}
	t.window.noteGUIEffect()
	for i, n := range newOrder {
		if oldOrder[i] == n {
			continue
		}
		from := i + 1 + slices.Index(oldOrder[i+1:], n)
		copy(oldOrder[i+1:from+1], oldOrder[i:from])
		oldOrder[i] = n
		s.set(layer.content, "move_child", n, i)
	}
	if !s.checkNativeGuard() {
		return false, "", s.err
	}
	t.bindSlots(id, slots, frame)
	for _, edit := range update.Edits {
		if !s.checkNativeGuard() {
			return false, "", s.err
		}
		key := gfc.PaintTarget{Owner: id, Index: slots.physical[edit.Index]}
		w := edit.Widget
		switch w.Kind {
		case "MultiList":
			list := lists[0]
			lists = lists[1:]
			if err := list.replace(&s, layer, slices.Index(newOrder, list.node), edit); err != nil {
				return false, "", err
			}
		case "Flag":
			s.set(layer.mounted[key.Index], "set_visible", !w.Hidden)
		case "Image":
			if edit.WasRect != w.Rect {
				s.place(layer.mounted[key.Index], w.Rect)
			}
		case "Panel":
			if edit.WasRect != w.Rect {
				if err := panels[0].apply(&s, w.Rect); err != nil {
					return false, "", err
				}
				panels = panels[1:]
			}
			if edit.WasHidden != w.Hidden {
				s.set(layer.mounted[key.Index], "set_visible", !w.Hidden)
			}
		case "ArtButton", "ArtCheck":
			button := layer.mounted[key.Index]
			if w.EndTurnButton {
				t.acceptEndTurnState(id, w)
			} else if button != nil {
				s.place(button, w.Rect)
				if w.Kind == "ArtCheck" {
					s.set(button, "set_pressed_no_signal", w.Checked)
					if highlight := t.highlights[button]; highlight != nil {
						s.set(highlight, "set_visible", w.Checked)
					}
				}
			}
			if button != nil {
				s.set(button, "set_visible", !w.Hidden)
			}
		case "Label":
			s.refreshScreenLabel(t.labels[key], w)
			if w.EndTurnText {
				s.place(t.labels[key], w.Rect)
				s.paintEndMessage(t.labels[key])
				s.set(t.labels[key], "set_visible", !w.Hidden)
			} else if w.Hidden != edit.WasHidden {
				s.set(layer.mounted[key.Index], "set_visible", !w.Hidden)
			}
		case "ActionText":
			if err := t.replaceActionText(&s, key, w, frame); err != nil {
				return false, "", err
			}
			if w.Hidden != edit.WasHidden {
				s.set(t.actionText[key].stack, "set_visible", !w.Hidden)
			}
		case "StackedBar":
			if !w.Hidden {
				if err := t.bars[key].paint(&s, w.Bar); err != nil {
					return false, "", err
				}
			}
		case "Table", "ScrollPanel":
			if w.Kind == "Table" {
				t.rebindHiddenTable(tables[0], w)
				tables = tables[1:]
			}
			old := controlKey{id, edit.OldAllocation}
			n := &t.scrolls[scrollIndex[old]]
			delete(t.scrollPositions, old)
			n.key = controlKey{id, w.Allocation()}
			t.scrollPositions[n.key] = scrollPosition{name: w.Name}
			if c := n.panel; c != nil {

				c.offset = [2]int32{}
				c.dirty, c.validated = true, false
				continue
			}
			s.set(n.control, "set_h_scroll", 0)
			s.set(n.control, "set_v_scroll", 0)

			s.set(n.control, "set_deferred", "scroll_horizontal", 0)
			s.set(n.control, "set_deferred", "scroll_vertical", 0)
		}
	}

	for _, edit := range update.Edits {
		w := edit.Widget
		physical := slots.physical[edit.Index]
		if w.Hidden || (w.Kind != "ArtButton" && w.Kind != "ArtCheck") || layer.mounted[physical] != nil {
			continue
		}
		if !s.checkNativeGuard() {
			return false, "", s.err
		}
		at := 0
		for _, prev := range slots.physical[:edit.Index] {
			if layer.mounted[prev] != nil {
				at++
			}
		}
		node := s.drawArtButton(layer.content, id, update.Activation, update.Name, physical, w, nil, &t.report, t.signal)
		s.place(node, w.Rect)
		if w.Disabled {
			s.set(node, "set_disabled", true)
		}
		if w.HitTest == 3 || w.HitTest == 4 {
			s.set(node, "set_mouse_filter", 2)
		}
		s.set(layer.content, "move_child", node, at)
		if !s.checkNativeGuard() {
			return false, "", s.err
		}
		layer.mounted[physical] = node
		layer.lastAuthored++
		t.screenLayers[id] = layer
		t.report.DeferredWidgets--
	}
	if s.err != nil {
		return false, "", s.err
	}
	if help != nil {
		if err := help.update(&s, *update.Help); err != nil {
			return false, "", err
		}
		if !s.checkNativeGuard() {
			return false, "", s.err
		}
		t.reportHelp()
	}
	if !s.checkNativeGuard() {
		return false, "", s.err
	}
	if update.Added != nil {
		return true, "", t.mountAppendedScreen(frame, *update.Added)
	}
	t.report.RootUpdates++
	if update.TogglePopup {
		return true, "", t.applyPopupToggle(frame, forms)
	}
	t.presentPaint(frame)
	return true, "", t.window.refreshCursor()
}

func (t *DialogTree) hiddenTable(node, scroll nodeRef, key controlKey) *tableView {
	for _, v := range t.tableViews {
		if v.root == node && v.scroll == scroll && v.widget.Hidden && v.activityRef() == (gfc.ActivityRef{Screen: key.screen, Allocation: key.allocation}) &&
			len(v.children) == 0 && len(v.slots) == 0 {
			return v
		}
	}
	return nil
}

func (t *DialogTree) rebindHiddenTable(v *tableView, widget gfc.ScreenWidget) {
	before := v.activityRef()
	v.widget = widget
	for _, inner := range t.tableInners {
		if inner.ref == before {
			inner.ref = v.activityRef()
		}
	}
}
