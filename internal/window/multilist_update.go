//go:build libgodot && linux && amd64 && cgo

package window

import (
	"slices"

	"bonasusx5/internal/gfc"
)

type listReplacement struct {
	node         nodeRef
	slot         gfc.PaintTarget
	scroll, view int
}

func (s *scene) listReplacement(slot gfc.PaintTarget, old controlKey, node nodeRef, scroll int) (listReplacement, bool) {
	t := s.tree
	if node == nil || t.scrolls[scroll].control != node || t.scrolls[scroll].read != nil || s.integer(node, "has_focus") != 0 {
		return listReplacement{}, false
	}
	view := slices.IndexFunc(t.multiLists, func(list multiListView) bool {
		return list.node == node && list.report.Owner == old.screen && list.report.Allocation == old.allocation
	})
	if view == -1 {
		return listReplacement{}, false
	}

	for _, list := range t.textListScrolls {
		if list.client.owner.viewport == node {
			return listReplacement{}, false
		}
	}
	logical := t.logicalSlot(slot.Owner, slot.Index)
	for button, target := range t.buttonTargets {
		if target.multiCell && target.input.Dialog == slot.Owner && target.input.Control == logical {
			if button == s.w.buttonPointer.over || s.integer(button, "has_focus") != 0 || !s.checkNativeGuard() {
				return listReplacement{}, false
			}
		}
	}
	return listReplacement{node: node, slot: slot, scroll: scroll, view: view}, true
}

func (list listReplacement) replace(s *scene, layer screenLayer, index int, edit gfc.RootEdit) error {
	t := s.tree
	owner := list.slot.Owner

	for button, target := range t.buttonTargets {
		if target.multiCell && target.input.Dialog == owner && target.input.Control == edit.Index {
			delete(t.buttonTargets, button)
			delete(t.hoverTargets, button)
		}
	}
	retired := func(k disabledCellID) bool {
		return k.screen == owner && k.allocation == edit.OldAllocation
	}
	t.disabledCells = slices.DeleteFunc(t.disabledCells, func(p *disabledCellPaint) bool { return retired(p.key) })
	t.pulseCells = slices.DeleteFunc(t.pulseCells, func(p *pulseCellPaint) bool { return retired(p.key) })
	delete(t.scrollPositions, t.scrolls[list.scroll].key)

	v := edit.Widget
	next := s.drawMultiList(layer.content, owner, edit.Index, v, t.signal)
	if !s.checkNativeGuard() {
		return s.err
	}
	s.place(next, v.Rect)
	s.set(next, "set_visible", !v.Hidden)
	if v.HitTest == 3 || v.HitTest == 4 {
		s.set(next, "set_mouse_filter", 2)
	}
	s.set(layer.content, "move_child", next, index)
	if !s.checkNativeGuard() {
		return s.err
	}

	t.multiLists[list.view] = t.multiLists[len(t.multiLists)-1]
	t.multiLists = slices.Delete(t.multiLists, len(t.multiLists)-1, len(t.multiLists))
	t.scrolls[list.scroll] = t.scrolls[len(t.scrolls)-1]
	t.scrolls = slices.Delete(t.scrolls, len(t.scrolls)-1, len(t.scrolls))
	layer.mounted[list.slot.Index] = next
	return s.w.destroySceneNode(list.node)
}
