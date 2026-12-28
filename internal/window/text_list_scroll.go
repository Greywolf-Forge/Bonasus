//go:build libgodot && linux && amd64 && cgo

package window

import "fmt"

type textListEnsure struct {
	key              controlKey
	scroll, selected nodeRef
	request          uint64
}

func (w *Window) revealTextLists(final bool, only nodeRef) error {
	tree := w.gui
	if !tree.alive() || len(tree.textListEnsures) == 0 {
		return nil
	}
	s := scene{w: w, tree: tree}
	pending := tree.textListEnsures[:0]
	for _, n := range tree.textListEnsures {

		if only != nil && n.scroll != only {
			pending = append(pending, n)
			continue
		}
		position, ok := tree.scrollPositions[n.key]
		if !ok || !tree.frame.HasAllocation(n.key.screen, position.name, n.key.allocation) {
			return fmt.Errorf("ListBox ensure has no live allocation")
		}
		if position.request == n.request {
			continue
		}
		if s.integer(n.scroll, "is_visible_in_tree") == 0 || s.integer(n.selected, "is_visible_in_tree") == 0 {
			if s.err != nil {
				return s.err
			}
			pending = append(pending, n)
			continue
		}
		viewport, row := s.observedRect(n.scroll), s.observedRect(n.selected)
		if s.err != nil {
			return s.err
		}
		if viewport[2] <= 0 || viewport[3] <= 0 || row[2] <= 0 || row[3] <= 0 {
			pending = append(pending, n)
			continue
		}
		ancestor := s.integer(n.scroll, "is_ancestor_of", n.selected)
		if s.err != nil {
			return s.err
		}
		if ancestor == 0 {
			return fmt.Errorf("ListBox ensure lost its native row")
		}

		s.set(n.scroll, "set_h_scroll", position.x)
		s.set(n.scroll, "set_v_scroll", position.y)
		s.set(n.scroll, "notification", 51)
		s.set(n.scroll, "ensure_control_visible", n.selected)

		s.set(n.scroll, "notification", 51)
		position.x = s.integer(n.scroll, "get_h_scroll")
		position.y = s.integer(n.scroll, "get_v_scroll")
		if s.err != nil {
			return s.err
		}
		if final {
			position.request = n.request
			tree.scrollPositions[n.key] = position
		} else {
			pending = append(pending, n)
		}
	}
	tree.textListEnsures = pending
	return nil
}
