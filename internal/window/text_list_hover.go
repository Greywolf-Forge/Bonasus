//go:build libgodot && linux && amd64 && cgo

package window

func (v *tableRowBackground) bindHover(s *scene, button, scroll nodeRef) {
	update := func() {
		tree := v.tree
		view := scene{w: tree.window, tree: tree}

		if tree.inputError != nil || !v.live(&view) {
			return
		}
		key := v.state
		key.hovered = view.integer(button, "is_hovered") != 0
		if view.err != nil {
			tree.inputError = view.err
			return
		}
		if err := v.setState(&view, key); err != nil {
			tree.inputError = err
		}
	}
	s.notice(button, "mouse_entered", update)
	s.notice(button, "mouse_exited", update)

	s.trackTextListCursor(v.row, scroll, &v.tree)
}

func (s *scene) trackTextListCursor(layout, scroll nodeRef, current **DialogTree) {
	s.notice(layout, "sort_children", func() {
		tree := *current
		if !tree.current() || tree.inputError != nil {
			return
		}

		if err := tree.window.revealTextLists(false, scroll); err != nil {
			tree.inputError = err
			return
		}
		if !tree.current() {
			return
		}
		if err := tree.window.refreshCursor(); err != nil {
			tree.inputError = err
		}
	})
}
