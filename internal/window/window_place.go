//go:build libgodot && linux && amd64 && cgo

package window

import "bonasusx5/internal/gfc"

const windowSizeBox = 20

type windowDrag struct {
	id             uint64
	frame          *gfc.Frame
	resize, moved  bool
	x, y           float32
	start, current gfc.Rect
	least          [2]int32
}

func windowRect(v [4]float32) gfc.Rect {
	return gfc.Rect{X: int32(v[0]), Y: int32(v[1]), Width: int32(v[2]), Height: int32(v[3])}
}

func (d *windowDrag) drag(dx, dy, bar int32, area gfc.Rect) gfc.Rect {
	r := d.start
	if d.resize {
		r.Width = min(max(r.Width+dx, d.least[0]), max(area.Width-r.X, d.least[0]))
		r.Height = min(max(r.Height+dy, d.least[1]), max(area.Height-r.Y, d.least[1]))
		return r
	}
	r.X = min(max(r.X+dx, 2*bar-r.Width), area.Width-2*bar)
	r.Y = min(max(r.Y+dy, 0), max(area.Height-bar, 0))
	return r
}

func (w *Window) pressWindow(t *signalTarget, node nodeRef, x, y float32) (bool, error) {
	m := t.tree.tabMount
	if m == nil {
		return false, nil
	}
	for id, v := range m.windows {
		if node != v.bar && node != v.size {
			continue
		}
		s := scene{w: w, tree: t.tree}
		area, bounds, bar := windowRect(s.observedRect(v.parent)), windowRect(s.observedRect(v.root)), windowRect(s.observedRect(v.bar))
		need := s.vector2(v.border, "get_combined_minimum_size")
		if s.err != nil {
			return false, s.err
		}
		bounds.X, bounds.Y = bounds.X-area.X, bounds.Y-area.Y
		least := [2]int32{max(int32(need.X), 4*bar.Height), max(int32(need.Y)+bar.Height, 4*bar.Height)}

		least[0], least[1] = min(least[0], bounds.Width), min(least[1], bounds.Height)
		w.windowDrag = &windowDrag{id: id, frame: t.tree.frame, resize: node == v.size, x: x, y: y, start: bounds, current: bounds, least: least}
		return true, nil
	}
	return false, nil
}

func (w *Window) dragWindow(op int, x, y float32) error {
	d := w.windowDrag
	if d == nil || op != 2 && op != 3 {
		return nil
	}
	tree := w.gui
	if !tree.alive() || !tree.frame.SameOwner(d.frame) || tree.tabMount == nil || tree.tabMount.windows[d.id] == nil {
		w.windowDrag = nil
		return nil
	}
	v := tree.tabMount.windows[d.id]
	s := scene{w: w, tree: tree}
	area, bar := windowRect(s.observedRect(v.parent)), windowRect(s.observedRect(v.bar))
	next := d.drag(int32(x-d.x), int32(y-d.y), bar.Height, area)
	d.moved = d.moved || next != d.start
	if d.moved {
		d.current, v.placed, v.sized = next, true, v.sized || d.resize
		s.placeWindow(v, next)
	}
	if op == 3 {
		w.windowDrag = nil
		if d.moved && s.err == nil && w.input != nil {
			bounds := d.current
			if !d.resize {
				bounds.Width, bounds.Height = 0, 0
			}
			w.input.Post(gfc.Input{Frame: tree.frame, Dialog: d.id, Control: gfc.TabWindowPlace, Bounds: bounds})
		}
	}
	return s.err
}

func (s *scene) placeWindow(v *tabDialogWindow, r gfc.Rect) {
	s.set(v.root, "set_custom_minimum_size", vec2{})
	s.set(v.root, "set_anchors_preset", 0)
	s.place(v.root, r)
}

func (s *scene) sizableWindow(v *tabDialogWindow) {
	token := s.tree.tabMount.signal
	if token == 0 || s.err != nil {
		return
	}
	v.size = s.add(v.root, "Control")
	s.set(v.size, "set_anchors_preset", 3)
	for side, offset := range []float64{-windowSizeBox, -windowSizeBox, 0, 0} {
		s.set(v.size, "set_offset", side, offset)
	}
	s.set(v.bar, "set_mouse_filter", 0)
	for _, node := range []nodeRef{v.bar, v.size} {
		if s.err == nil {
			s.err = s.w.listenControl(node, token)
		}
	}
}
