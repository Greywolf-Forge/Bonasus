//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tableRowPaint struct {
	paint   *resizeThemePaint
	pending string
}

type tableRowState struct {
	selected, hovered bool
	activity          theme.TableActivity
}

type tableRowBackground struct {
	tree     *DialogTree
	ref      gfc.ActivityRef
	row      nodeRef
	style    theme.Style
	name     string
	ordinal  int
	disabled bool
	state    tableRowState
	states   map[tableRowState]*tableRowPaint
	active   *tableRowPaint
	dirty    bool
}

func (s *scene) drawTableRowBackground(row nodeRef, style theme.Style, name string, ordinal int, selected, disabled bool, _ *SceneReport) (*tableRowBackground, error) {
	initial := tableRowState{selected: selected}
	v := &tableRowBackground{tree: s.tree, row: row, style: style, name: name, ordinal: ordinal, disabled: disabled, state: initial, states: map[tableRowState]*tableRowPaint{}, dirty: true}
	state, err := v.prepare(s, initial)
	if err != nil {
		return nil, err
	}
	v.active = state
	s.tree.textListRows = append(s.tree.textListRows, v)
	s.notice(row, "resized", func() {
		if v.tree.alive() {
			v.dirty = true
		}
	})
	s.notice(row, "sort_children", func() {
		tree := v.tree
		if !tree.current() || tree.inputError != nil {
			return
		}
		view := scene{w: tree.window, tree: tree}
		if err := v.refresh(&view); err != nil {
			tree.inputError = err
		}
	})
	return v, s.err
}

func (v *tableRowBackground) prepare(s *scene, key tableRowState) (*tableRowPaint, error) {
	if state := v.states[key]; state != nil {
		return state, nil
	}
	layers, pending, err := v.style.ResolveTableRow(theme.TableRowState{
		Activity: key.activity, Alternate: v.ordinal%2 != 0, Selected: key.selected, Disabled: v.disabled, Rollover: key.hovered,
	})
	if err != nil {
		return nil, err
	}
	state := &tableRowPaint{}
	if pending != "" {
		state.pending = fmt.Sprintf("%s row %d: %s", v.name, v.ordinal, pending)
	}
	if len(layers) > 0 {
		state.paint, err = s.newResizeThemePaint(v.row, layers, gfc.Rect{Width: 1, Height: 1}, 0)
		if err != nil {
			return nil, err
		}
	}
	v.states[key] = state
	return state, s.err
}

func (v *tableRowBackground) setSelected(s *scene, selected bool) error {
	if v == nil {
		return fmt.Errorf("retired Table Row background")
	}
	next := v.state
	next.selected = selected
	return v.setState(s, next)
}

func (v *tableRowBackground) live(s *scene) bool {
	return v != nil && v.tree.current() && s.tree == v.tree && s.w == v.tree.window
}

func (v *tableRowBackground) setState(s *scene, key tableRowState) error {
	if !v.live(s) {
		return fmt.Errorf("retired Table Row background")
	}
	if v.state == key {
		return v.refresh(s)
	}
	next, err := v.prepare(s, key)
	if err != nil {
		return err
	}
	previous := v.active
	v.active, v.state, v.dirty = next, key, true
	if err := v.refresh(s); err != nil {
		return err
	}
	if previous != nil && previous.paint != nil && previous.paint != next.paint {
		s.set(previous.paint.root, "set_visible", false)
	}
	return s.err
}

func (v *tableRowBackground) refresh(s *scene) error {
	if !v.dirty {
		return nil
	}
	if s.integer(v.row, "is_visible_in_tree") == 0 {
		return s.err
	}
	if v.active.paint != nil {
		native := s.observedRect(v.row)
		if s.err != nil {
			return s.err
		}
		rect := gfc.Rect{Width: int32(max(float32(0), native[2])), Height: int32(max(float32(0), native[3]))}
		if err := v.active.paint.update(s, rect); err != nil {
			return err
		}

		s.set(v.row, "move_child", v.active.paint.root, 0)
		s.set(v.active.paint.root, "set_visible", rect.Width > 0 && rect.Height > 0)
	}
	v.dirty = false
	return s.err
}
