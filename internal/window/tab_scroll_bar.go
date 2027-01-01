//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gfc"
)

type tabScrollBar struct {
	client         *tabScrollClient
	axis           int
	hit            nodeRef
	middle         *scrollMiddleVisual
	arrows         [2]*staticEditArrow
	geometry       gfc.ScrollGeometry
	rangeState     gfc.ScrollRange
	ready, visible bool
	inside         bool
	hoverSide      int
	shaftState     [3]string
	gripState      string
	arrowState     [2]string
}

func (c *tabScrollClient) current() *DialogTree {
	if t := c.screen; t != nil {
		if t.current() && t.inputError == nil {
			return t
		}
		return nil
	}
	if c.popup != nil {
		return c.popup.scrollOwner()
	}
	if c.list != nil {
		if t := c.list.tree; t.current() && t.inputError == nil {
			return t
		}
		return nil
	}
	if c.mount == nil {
		t := c.window.menuScrollOwner
		if t.alive() && t.inputError == nil {
			for _, v := range t.menuScrolls {
				if v == c.owner && v.client == c {
					return t
				}
			}
		}
		return nil
	}
	t := c.window.gui
	if !t.alive() || t.tabMount != c.mount || t.inputError != nil ||
		c.mount.sourceScrolls[c.owner.key] != c.owner || c.owner.client != c {
		return nil
	}
	return t
}

func (c *tabScrollClient) retain(id, parent uint64) {
	c.children[id] = parent
}

func (c *tabScrollClient) checkChildren(s *scene) bool {
	for i, node := range []nodeRef{c.owner.viewport, c.owner.content, c.bars[0], c.bars[1]} {
		if node == nil || c.anchors[i] == 0 || s.objectByID(c.anchors[i]) != node {
			return false
		}
		if c.anchorParents[i] == 0 {
			return false
		}
	}
	edges := c.edges[:0]
	for i, id := range c.anchors {
		edges = append(edges, [2]uint64{id, c.anchorParents[i]})
	}
	for id, parent := range c.children {
		edges = append(edges, [2]uint64{id, parent})
	}
	c.edges = edges
	return s.checkEdges(edges) == nil
}

func (c *tabScrollClient) check() error {
	if c.current() == nil {
		return fmt.Errorf("source ScrollPanel owner is no longer current")
	}
	s := scene{w: c.window}
	if !c.checkChildren(&s) {
		return errors.Join(s.err, fmt.Errorf("source ScrollPanel visual inventory changed"))
	}
	if c.treeRange != nil {

		return s.err
	}
	for axis, node := range c.bars {
		getter := "get_h_scroll_bar"
		if axis == 1 {
			getter = "get_v_scroll_bar"
		}
		if s.borrowedNode(c.owner.viewport, getter) != node {
			return errors.Join(s.err, fmt.Errorf("source ScrollPanel borrowed bar changed"))
		}
	}
	return s.err
}

func (c *tabScrollClient) checkOwner() error {
	if c.current() == nil {
		return fmt.Errorf("source ScrollPanel owner is no longer current")
	}
	s := scene{w: c.window}
	if node := s.objectByID(c.anchors[0]); node == nil || node != c.owner.viewport {
		return errors.Join(s.err, fmt.Errorf("source ScrollPanel viewport changed"))
	}
	return s.err
}

func (c *tabScrollClient) scene() scene {
	return scene{w: c.window, tree: c.current(), nativeGuard: c.check, retainChild: c.retain}
}

func (b *tabScrollBar) retireGrip(s *scene, node nodeRef) error {
	c := b.client
	if !s.checkNativeGuard() {
		return s.err
	}
	id := uint64(s.integer(node, "get_instance_id"))
	if _, ok := c.children[id]; !ok || id == 0 {
		return fmt.Errorf("source ScrollPanel Grip was not owned")
	}
	removed := map[uint64]bool{id: true}
	for {
		changed := false
		for child, parent := range c.children {
			if removed[parent] && !removed[child] {
				removed[child] = true
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	if p := c.window.staticScrollPress; p != nil && p.panel == b && p.drag != nil {
		c.window.staticScrollPress = nil
	}
	s.err = errors.Join(s.err, s.w.destroySceneNode(node), s.w.guiFailure, s.w.drawFailure)
	read := scene{w: s.w}
	for child := range removed {
		if read.objectByID(child) != nil {
			s.err = errors.Join(s.err, fmt.Errorf("source ScrollPanel Grip child%d survived removal", child))
		} else if read.err == nil {

			delete(c.children, child)
		}
	}
	s.err = errors.Join(s.err, read.err)
	s.checkNativeGuard()
	return s.err
}

func (c *tabScrollClient) mountBars(s *scene) error {
	if c.metrics.Barless {
		return c.bindScrollPlane(s)
	}
	metrics := c.metrics.Bars
	for axis := range 2 {
		if c.metrics.Hidden[axis] || (c.list != nil || c.popup != nil) && axis == 0 {
			continue
		}
		if err := metrics.ValidatePaintLayers(axis); err != nil {
			return err
		}
		for _, a := range metrics.BarArrows[axis] {
			if !metrics.NoArrows[axis] && a.Repeat == 0 {
				return fmt.Errorf("ScrollPanel arrow Repeat0 requires global timer-owner ordering")
			}
		}
		m := metrics.BarMiddle[axis]
		var hold gfc.ScrollPageHold
		if err := hold.Begin(0, m.First, m.Repeat, m.RepeatAfterFirst); err != nil {
			return err
		}
	}
	c.children = make(map[uint64]uint64)
	prior := s.retainChild
	s.retainChild = c.retain
	defer func() { s.retainChild = prior }()
	for axis, bar := range c.bars {
		if c.metrics.Hidden[axis] || (c.list != nil || c.popup != nil) && axis == 0 {
			continue
		}
		b := &tabScrollBar{client: c, axis: axis, hoverSide: -1}
		c.presentation[axis] = b
		cross := metrics.Scroll[1-axis]
		s.set(bar, "set_self_modulate", rgba{1, 1, 1, 0})
		s.set(bar, "set_mouse_filter", 2)
		s.set(bar, "set_focus_mode", 0)
		if c.treeRange != nil {

			bar = s.add(s.tree.root, "Control")
			c.treeRange.surfaces[axis] = bar
			s.set(bar, "set_mouse_filter", 2)
			s.set(bar, "set_visible", false)
		}
		var err error
		b.middle, err = s.newScrollMiddle(bar, axis, cross, metrics.BarMiddle[axis], gfc.ScrollGeometry{}, 2)
		if err != nil {
			return err
		}
		b.middle.retireGrip = b.retireGrip
		for _, end := range []int{1, 0} {
			if metrics.NoArrows[axis] {
				continue
			}
			length := metrics.BarArrows[axis][end].Preferred[axis]
			arrow := &staticEditArrow{node: s.add(bar, "Control")}
			b.arrows[end] = arrow
			s.set(arrow.node, "set_mouse_filter", 2)
			s.set(arrow.node, "set_focus_mode", 0)
			arrow.skin = s.staticArrowSkin(arrow.node, scrollAxisRect(axis, 0, length, cross), metrics.BarArrows[axis][end].Style, &s.tree.report)
		}
		b.hit = s.add(bar, "Control")
		s.set(b.hit, "set_mouse_filter", 0)
		s.set(b.hit, "set_focus_mode", 0)
		if s.err != nil {
			return s.err
		}
		if err = c.bindPointer(s, b.hit, b); err != nil {
			return err
		}
	}
	if style := c.metrics.BottomRight; style.Name != "" {
		c.corner = s.add(c.bars[0], "Control")
		s.set(c.corner, "set_mouse_filter", 2)
		s.set(c.corner, "set_visible", false)
		size := gfc.Rect{Width: metrics.Scroll[0], Height: metrics.Scroll[1]}
		states := []string{"Default", "Disable", "Winoff", "WinoffDisable"}
		if border := c.metrics.CornerBorder; border.Border.Name != "" {
			c.cornerSkin.state = make(map[string]nodeRef)
			for _, state := range states {
				root := s.add(c.corner, "Control")
				s.place(root, size)
				s.set(root, "set_mouse_filter", 2)
				s.set(root, "set_visible", false)
				if err := s.paintBorder(root, style.Name, int(size.Width), int(size.Height), border, 0, 0, state, &s.tree.report); err != nil {
					return err
				}
				c.cornerSkin.state[state] = root
			}
		} else {
			c.cornerSkin = s.sliderSkinLayers(c.corner, size, style.Name+" ", states, style.PanelInner, &s.tree.report)
		}
		c.cornerSkin.show(s, "Default")
	}
	if c.treeRange != nil || c.popup != nil {
		return s.err
	}
	return c.bindScrollPlane(s)
}

func (c *tabScrollClient) bindScrollPlane(s *scene) error {

	s.set(c.owner.viewport, "set_mouse_filter", 2)
	s.set(c.owner.content, "set_mouse_filter", 0)
	return c.bindPointer(s, c.owner.content, nil)
}

func (b *tabScrollBar) layout() (gfc.ScrollGeometry, error) {
	c, axis := b.client, b.axis
	m := c.metrics.Bars
	length := c.client[axis]
	first, last := m.BarArrows[axis][0].Preferred[axis], m.BarArrows[axis][1].Preferred[axis]
	middle := m.BarMiddle[axis]
	if c.treeRange != nil {
		return gfc.SourceScrollRangeGeometry(c.owner.extent[axis]-c.treeRange.page[axis], c.owner.extent[axis]-1, length, first, last, middle.Minimum, middle.Inset)
	}
	if c.list != nil {
		if c.list.table != nil || c.list.gridPitch != 0 {
			return gfc.ClippedScrollRangeGeometry(c.list.bounds.Maximum, c.list.bounds.Full, length, first, last, middle.Minimum, middle.Inset)
		}
		return gfc.SourceScrollRangeGeometry(c.list.bounds.Maximum, c.list.bounds.Full, length, first, last, middle.Minimum, middle.Inset)
	}
	return gfc.SourceScrollRangeGeometry(max(int32(0), c.owner.extent[axis]-length),
		c.owner.extent[axis]-1, length, first, last, middle.Minimum, middle.Inset)
}

func (b *tabScrollBar) refresh(s *scene) error {
	c := b.client
	b.visible = [2]bool{c.presence.Horizontal, c.presence.Vertical}[b.axis]
	g, err := b.layout()
	if err != nil {
		return err
	}
	r := b.rangeState
	if !b.ready || g != b.geometry {
		r, err = gfc.NewScrollRange(g.Maximum, g.Travel, c.offset[b.axis])
	} else if p := c.window.staticScrollPress; c.list == nil && (p == nil || p.panel != b || p.drag == nil) {
		err = r.SetValue(c.offset[b.axis])
	}
	if err != nil {
		return err
	}
	b.geometry, b.rangeState, b.ready = g, r, true
	cross, length := c.metrics.Bars.Scroll[1-b.axis], c.client[b.axis]
	s.place(b.hit, scrollAxisRect(b.axis, 0, length, cross))
	if err = b.middle.place(s, b.axis, cross, g, r, b.shaftState, b.gripState); err != nil {
		return err
	}
	for end, a := range b.arrows {
		if a == nil {
			continue
		}
		size := c.metrics.Bars.BarArrows[b.axis][end].Preferred[b.axis]
		start := int32(0)
		if end == 1 {
			start = length - size
		}
		s.place(a.node, scrollAxisRect(b.axis, start, size, cross))
		name := b.arrowState[end]
		if name == "" {
			name = "Default"
		}
		a.skin.show(s, name)
	}
	return s.err
}

func (c *tabScrollClient) refreshBars(s *scene) error {
	if c.metrics.Barless {
		return s.err
	}
	prior := s.retainChild
	s.retainChild = c.retain
	defer func() { s.retainChild = prior }()
	for axis, b := range c.presentation {
		if c.metrics.Hidden[axis] {
			continue
		}
		if b == nil {
			return fmt.Errorf("missing source ScrollPanel bar presentation")
		}
		if err := b.refresh(s); err != nil {
			return err
		}
	}
	if c.corner != nil {
		cross := c.metrics.Bars.Scroll
		s.place(c.corner, gfc.Rect{X: c.client[0], Width: cross[0], Height: cross[1]})
		s.set(c.corner, "set_visible", c.presence.Horizontal && c.presence.Vertical)
	}
	return s.err
}

func (c *tabScrollClient) publishOffset(offset [2]int32) error {
	s := c.scene()
	if !s.checkNativeGuard() {
		return s.err
	}
	if c.treeRange != nil || c.popup != nil {
		for axis, bar := range c.bars {
			if c.offset[axis] != offset[axis] {
				s.set(bar, "set_value", float64(offset[axis]))
			}
		}
		if s.err == nil {
			c.offset = offset
		}
		return s.err
	}
	c.offset = offset
	for axis, setter := range []string{"set_h_scroll", "set_v_scroll"} {
		s.set(c.owner.viewport, setter, int(offset[axis]))
	}
	c.projectedAt = c.window.uiSteps
	return s.err
}

func (m *tabMount) closeSourceScrollChildren(w *Window) error {
	for _, field := range m.tree.tabValues {
		if field != nil && field.combo != nil && field.combo.list != nil && field.combo.list.client != nil {
			if err := field.combo.list.client.closeChildren(w); err != nil {
				return err
			}
		}
	}
	for _, v := range m.sourceScrolls {
		if v.client != nil {
			if err := v.client.closeChildren(w); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *tabScrollClient) closeChildren(w *Window) error {
	if c.popup != nil {
		w.hidePopupBar(c)
	}
	read := scene{w: w}
	if p := w.staticArrowPress; p != nil && p.panel != nil && p.panel.client == c {
		w.staticArrowPress = nil
	}
	if p := w.staticScrollPress; p != nil && p.panel != nil && p.panel.client == c {
		w.staticScrollPress = nil
	}
	ids := make(map[uint64]bool, len(c.children)+len(c.anchors))
	for id := range c.children {
		ids[id] = true
	}
	for _, id := range c.anchors {
		if id != 0 {
			ids[id] = true
		}
	}
	for id := range ids {
		if node := read.objectByID(id); node != nil {
			read.err = errors.Join(read.err, w.destroySceneNode(node))
		}
		if read.err != nil {
			return read.err
		}
	}
	for id := range ids {
		if read.objectByID(id) != nil {
			return errors.Join(read.err, fmt.Errorf("source ScrollPanel owned node%d survived close", id))
		}
	}
	if read.err != nil {
		return read.err
	}
	c.children = nil
	return read.err
}
