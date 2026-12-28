//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"errors"
	"fmt"
	"runtime/cgo"
)

type tabKey struct {
	name       string
	occurrence int
}

func tabKeys(d *gfc.Dialog) []tabKey {
	seen := make(map[string]int)
	var keys []tabKey
	for _, node := range d.Nodes {
		if node.Kind != "TabItem" {
			continue
		}
		keys = append(keys, tabKey{node.Name, seen[node.Name]})
		seen[node.Name]++
	}
	return keys
}

func (t *DialogTree) selectedPages() (map[uint64]tabKey, error) {
	if t == nil {
		return nil, nil
	}
	shown, err := t.Observe()
	if err != nil {
		return nil, err
	}
	pages := make(map[uint64]tabKey)
	i := 0
	for _, id := range t.frame.MountedDialogIDs() {
		d, _ := t.frame.Dialog(id)
		if d.Native != nil {
			continue
		}
		if i >= len(shown.Selected) {
			return nil, errors.New("missing mounted Tab selection")
		}
		keys := tabKeys(d)
		if selected := shown.Selected[i]; selected >= 0 && selected < len(keys) {
			pages[id] = keys[selected]
		}
		i++
	}
	return pages, nil
}

type tabPageControl struct {
	node     nodeRef
	slots    []int
	source   gfc.ControlSource
	painting bool
	sent     int32
	shown    int32
}

func (p *tabPageControl) present(s *scene, value int32) {

	invalid := value < 0 || int(value) >= len(p.slots)
	if invalid {
		value = -1
	}
	wasPainting := p.painting
	p.painting = true
	defer func() { p.painting = wasPainting }()
	s.set(p.node, "set_deselect_enabled", invalid)
	s.set(p.node, "set_current_tab", int(value))
	p.shown = int32(s.integer(p.node, "get_current_tab"))
}

func (p *tabPageControl) presentPaint(s *scene, owner uint64, paint gfc.TabPaint, previous *DialogTree) {
	wasPainting := p.painting
	p.painting = true
	defer func() { p.painting = wasPainting }()
	var hidden nodeRef
	if paint.HideBeforePresent {
		index := s.integer(p.node, "get_current_tab")
		if s.err != nil {
			return
		}
		if index >= 0 {
			if index >= len(p.slots) {
				s.err = fmt.Errorf("invalid native Tab page %d", index)
				return
			}
			page := s.borrowedNode(p.node, "get_current_tab_control")
			if s.integer(page, "is_visible_in_tree") != 0 && s.err == nil {
				blocked := s.integer(page, "is_blocking_signals") != 0
				if s.err != nil {
					return
				}

				defer func() {
					restore := scene{w: s.w}
					restore.set(page, "set_block_signals", blocked)
					s.err = errors.Join(s.err, restore.err)
				}()
				s.set(page, "set_block_signals", true)
				if s.err != nil {
					return
				}
				s.w.cancelTabButtons(previous, owner, p.slots[index])
				s.set(page, "set_visible", false)
				hidden = page
			}
		}
	}
	if paint.Source != &p.source || paint.Value == p.sent {
		current := s.integer(p.node, "get_current_tab")
		target := int(paint.Value)
		if target < 0 || target >= len(p.slots) {
			target = -1
		}

		if s.err == nil && current >= 0 && current < len(p.slots) && current != target {
			s.w.cancelTabButtons(previous, owner, p.slots[current])
		}
		p.present(s, paint.Value)
	}
	if hidden != nil && s.err == nil && s.integer(p.node, "get_current_tab") >= 0 {

		page := s.borrowedNode(p.node, "get_current_tab_control")
		s.set(page, "set_visible", true)
	}
	p.shown = int32(s.integer(p.node, "get_current_tab"))
	s.err = errors.Join(s.err, previous.inputError)
}

func (s *scene) bindTabPages(id uint64, node nodeRef, d *gfc.Dialog, page int32, token cgo.Handle) {
	if !s.checkNativeGuard() {
		return
	}
	p := &tabPageControl{node: node}
	for i, n := range d.Nodes {
		if n.Kind == "TabItem" {
			p.slots = append(p.slots, i)
		}
	}
	if s.tree.pages == nil {
		s.tree.pages = make(map[uint64]*tabPageControl)
	}
	s.tree.pages[id] = p
	p.present(s, page)
	s.mountTabSkin(id, p, d, token)
	if !s.checkNativeGuard() || token == 0 {
		return
	}
	target := token.Value().(*signalTarget)
	tool := d.Tool != nil
	h := cgo.NewHandle(func(i int32) {
		if target.tree.window.gui != target.tree || p.painting || i < 0 || int(i) >= len(p.slots) {
			return
		}
		if p.shown >= 0 && int(p.shown) < len(p.slots) && p.shown != i {
			target.tree.window.cancelTabButtons(target.tree, id, p.slots[p.shown])
		}
		p.shown, p.sent = i, i

		local := scene{w: target.tree.window}
		local.set(p.node, "set_deselect_enabled", false)
		if local.err != nil {
			target.tree.inputError = local.err
			return
		}
		if tool {

			target.inbox.Post(gfc.Input{Frame: target.frame, Dialog: id, Control: -1, Value: i, Cell: &gfc.CellAddress{Row: -1, Ordinal: -1}})
			return
		}
		target.inbox.Post(gfc.Input{Frame: target.frame, Dialog: id, Control: p.slots[i], Value: i, ControlSource: &p.source})
	})
	s.tree.textSignals = append(s.tree.textSignals, h)
	s.listen(node, id, 0, "GenericTabs", h)
}
