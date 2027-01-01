//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tabScrollClient struct {
	owner         *tabSourceScroll
	screen        *DialogTree
	list          *textListScroll
	popup         *comboPopupSkin
	treeRange     *treeScrollRange
	mount         *tabMount
	window        *Window
	presentation  [2]*tabScrollBar
	children      map[uint64]uint64
	edges         [][2]uint64
	anchors       [4]uint64
	anchorParents [4]uint64
	offset        [2]int32
	pendingOffset bool
	style         theme.Style
	metrics       theme.ScrollPanelMetrics
	bars          [2]nodeRef
	corner        nodeRef
	cornerSkin    sliderSkin
	full, client  [2]int32
	presence      gfc.StaticEditPresence
	ready, dirty  bool
	validated     bool
	configured    bool
	projectedAt   uint64
}

type tabScrollClientPlan struct {
	extent, offset [2]int32
	full, client   [2]int32
	presence       gfc.StaticEditPresence
	ready          bool
}

func (s *scene) mountSourceScroll(key gfc.PaintTarget, root int, viewport, content nodeRef, n gfc.Node) *tabSourceScroll {
	v := &tabSourceScroll{key: key, root: root, viewport: viewport, content: content, style: n.NamedStyle}
	metrics, err := n.NamedStyle.ScrollPanelMetrics()
	if len(n.Flags) != 0 && err == nil {
		err = fmt.Errorf("explicit ScrollPanel flags are outside the ordinary factory profile")
	}
	if len(metrics.Inner) != 0 && err == nil {
		err = fmt.Errorf("%s gives a tab ScrollPanel a Panel background", n.NamedStyle.Name)
	}
	if err != nil {
		s.tree.report.PendingGraphics = append(s.tree.report.PendingGraphics, n.Name+": source ScrollPanel client: "+err.Error())
		return v
	}
	v.client = &tabScrollClient{owner: v, mount: s.tree.tabMount, window: s.w, style: n.NamedStyle, metrics: metrics, dirty: true}
	v.clientExpected = true
	return v
}

func (v *tabSourceScroll) configureClient(s *scene) {
	c := v.client
	if c == nil || c.configured || s.err != nil {
		return
	}
	metrics, viewport := c.metrics, v.viewport
	if c.treeRange != nil {
		c.bars = [2]nodeRef{s.singleInternalChild(viewport, "HScrollBar"), s.singleInternalChild(viewport, "VScrollBar")}
	} else {
		c.bars = [2]nodeRef{s.borrowedNode(viewport, "get_h_scroll_bar"), s.borrowedNode(viewport, "get_v_scroll_bar")}
	}
	c.bindAnchors(s)
	if s.err != nil {
		return
	}
	if s.integer(viewport, "is_layout_rtl") != 0 {
		s.err = fmt.Errorf("source ScrollPanel client requires the qualified left-to-right native allocation")
		return
	}
	for axis, bar := range c.bars {
		if metrics.Hidden[axis] {
			continue
		}
		s.projectScrollBarCross(bar, axis, metrics.Bars.Scroll[1-axis])
		if s.err != nil {
			return
		}
	}
	if c.treeRange == nil {

		s.emptyTabStyle(viewport, "panel", [4]int{})
		s.set(viewport, "set_draw_focus_border", false)
		s.set(viewport, "add_theme_constant_override", "scrollbar_h_separation", 0)
		s.set(viewport, "add_theme_constant_override", "scrollbar_v_separation", 0)
		if c.list == nil {
			s.set(viewport, "set_horizontal_scroll_mode", 3)
			s.set(viewport, "set_vertical_scroll_mode", 3)
		}
	}
	if s.err != nil {
		return
	}
	if s.err = c.mountBars(s); s.err != nil {
		return
	}
	if s.err = s.w.ensureControlPointer(); s.err != nil {
		return
	}
	c.configured = true
	if c.treeRange != nil {
		return
	}

	s.notice(viewport, "resized", func() {
		if c.current() != nil {
			c.dirty, c.validated = true, false
		}
	})

}

func scrollClientPixels(size vec2) (out [2]int32, err error) {
	for i, value := range [2]float32{size.X, size.Y} {
		n := float64(value)
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > math.MaxInt32 || math.Trunc(n) != n {
			return out, fmt.Errorf("ScrollPanel allocation is outside integral GFC coordinates")
		}
		out[i] = int32(value)
	}
	return out, nil
}

func (c *tabScrollClient) plan(s *scene, viewport nodeRef, extent [2]int32) (p tabScrollClientPlan, err error) {
	p.presence = c.presence
	p.extent, p.offset = extent, c.offset
	if c.configured && (!c.checkChildren(s) || !c.validEnvironment(s, viewport)) {
		return p, fmt.Errorf("source ScrollPanel native client profile changed: %v", s.err)
	}
	p.full, err = scrollClientPixels(s.vector2(viewport, "get_size"))
	if err != nil {
		return p, err
	}
	if s.err != nil {
		return p, s.err
	}
	for _, n := range extent {
		if n <= 0 || int64(float32(n)) != int64(n) {
			return p, fmt.Errorf("ScrollPanel content cannot be projected exactly into native pixels")
		}
	}

	if p.full[0] == 0 || p.full[1] == 0 {
		return p, nil
	}
	bar := c.metrics.Bars.Scroll
	if p.full[0] <= bar[0] || p.full[1] <= bar[1] {
		return p, fmt.Errorf("ScrollPanel allocation is outside the source presence domain")
	}

	entry := p.full
	if c.presence.Vertical {
		entry[0] -= bar[0]
	}
	if c.presence.Horizontal {
		entry[1] -= bar[1]
	}
	if hidden := c.metrics.Hidden; hidden[0] || hidden[1] {
		p.client = p.full
		p.presence = gfc.StaticEditPresence{
			Horizontal: !hidden[0] && extent[0] > p.full[0],
			Vertical:   !hidden[1] && extent[1] > p.full[1],
		}
		if p.presence.Horizontal {
			p.client[1] -= bar[1]
		}
		if p.presence.Vertical {
			p.client[0] -= bar[0]
		}
	} else {
		p.client, p.presence, err = gfc.StaticEditBars(entry, extent, bar, c.presence)
	}
	p.ready = err == nil
	if p.ready {

		p.offset, err = gfc.ScrollPixelResizeOffset(c.offset, c.owner.extent, extent, entry, p.client)
		p.ready = err == nil
	}
	return p, err
}

func (c *tabScrollClient) project(s *scene, viewport nodeRef, p tabScrollClientPlan) {
	if p.ready {
		for axis, visible := range [2]bool{p.presence.Horizontal, p.presence.Vertical} {
			mode := 3
			if visible {
				mode = 2
			}
			old := [2]bool{c.presence.Horizontal, c.presence.Vertical}[axis]
			if !c.ready || old != visible {
				setter := "set_horizontal_scroll_mode"
				if axis == 1 {
					setter = "set_vertical_scroll_mode"
				}
				s.set(viewport, setter, mode)
			}
		}
	}
	if !c.ready || !p.ready || c.dirty || c.full != p.full || c.client != p.client || c.presence != p.presence || c.owner.extent != p.extent {
		c.validated = false
		c.pendingOffset = true
		c.projectedAt = s.w.uiSteps
	}
	c.full, c.client, c.presence = p.full, p.client, p.presence
	c.ready, c.dirty = p.ready, false
	c.offset = p.offset
}

func (c *tabScrollClient) checkBarExtent(s *scene, axis int) error {
	if c.metrics.Hidden[axis] {
		if s.integer(c.bars[axis], "is_visible") != 0 {
			return fmt.Errorf("unpainted ScrollPanel axis %d is visible", axis)
		}
		return s.err
	}
	intrinsic := s.vector2(c.bars[axis], "get_minimum_size")
	bound := s.vector2(c.bars[axis], "get_bound_minimum_size")
	if s.err != nil {
		return s.err
	}
	cross := 1 - axis
	want := float32(c.metrics.Bars.Scroll[cross])
	if [2]float32{intrinsic.X, intrinsic.Y}[cross] != want || [2]float32{bound.X, bound.Y}[cross] != want {
		return fmt.Errorf("native ScrollPanel bar%d intrinsic=%v bound=%v cross=%d want=%v differs from THM", axis, intrinsic, bound, cross, want)
	}
	return nil
}

func (c *tabScrollClient) validEnvironment(s *scene, viewport nodeRef) bool {
	return s.integer(viewport, "is_layout_rtl") == 0 &&
		s.integer(viewport, "get_draw_focus_border") == 0 &&
		s.integer(viewport, "get_theme_constant", "scrollbar_h_separation") == 0 &&
		s.integer(viewport, "get_theme_constant", "scrollbar_v_separation") == 0 &&
		s.styleMargins(viewport, "panel") == [4]float32{} && s.err == nil
}

func (c *tabScrollClient) valid(s *scene, viewport nodeRef, class func(nodeRef, string) bool) bool {
	if !c.configured || !c.checkChildren(s) || !c.validEnvironment(s, viewport) ||
		s.integer(viewport, "get_mouse_filter") != 2 || s.integer(c.owner.content, "get_mouse_filter") != 0 {
		return false
	}
	if c.ready {
		for axis := range 2 {
			if c.offset[axis] < 0 || c.offset[axis] > max(int32(0), c.owner.extent[axis]-c.client[axis]) {
				return false
			}
		}
	}
	for axis, kind := range []string{"HScrollBar", "VScrollBar"} {
		getter, modeGetter := "get_h_scroll_bar", "get_horizontal_scroll_mode"
		visible := c.presence.Horizontal
		if axis == 1 {
			getter, modeGetter, visible = "get_v_scroll_bar", "get_vertical_scroll_mode", c.presence.Vertical
		}
		mode := 3
		if visible {
			mode = 2
		}
		if !class(c.bars[axis], kind) || s.borrowedNode(viewport, getter) != c.bars[axis] ||
			s.borrowedNode(c.bars[axis], "get_parent") != viewport || s.integer(viewport, modeGetter) != mode {
			return false
		}
		if err := c.checkBarExtent(s, axis); err != nil {
			s.err = err
			return false
		}
		if c.metrics.Hidden[axis] {
			continue
		}
		b := c.presentation[axis]
		if b == nil || b.client != c || b.axis != axis || !class(b.hit, "Control") ||
			s.borrowedNode(b.hit, "get_parent") != c.bars[axis] || s.integer(b.hit, "get_mouse_filter") != 0 ||
			s.integer(c.bars[axis], "get_mouse_filter") != 2 || s.integer(c.bars[axis], "get_focus_mode") != 0 ||
			b.middle == nil || !class(b.middle.node, "Control") ||
			s.borrowedNode(b.middle.node, "get_parent") != c.bars[axis] {
			return false
		}
		if b.ready && b.geometry.GripPresent != (b.middle.grip != nil) {
			return false
		}
		if b.middle.grip != nil && (!class(b.middle.grip, "Control") || s.borrowedNode(b.middle.grip, "get_parent") != b.middle.node) {
			return false
		}
		for _, arrow := range b.arrows {
			if c.metrics.Bars.NoArrows[axis] && arrow == nil {
				continue
			}
			if arrow == nil || !class(arrow.node, "Control") || s.borrowedNode(arrow.node, "get_parent") != c.bars[axis] {
				return false
			}
		}
	}
	return s.err == nil
}

func (c *tabScrollClient) verify(s *scene, v *tabSourceScroll) error {
	if !c.validEnvironment(s, v.viewport) {
		return fmt.Errorf("native ScrollPanel client profile differs from source: %v", s.err)
	}
	plane, err := scrollClientPixels(s.vector2(v.content, "get_size"))
	if err != nil {
		return err
	}
	wantPlane := [2]int32{max(v.extent[0], c.client[0]), max(v.extent[1], c.client[1])}
	if plane != wantPlane {
		return fmt.Errorf("ScrollPanel content plane %v differs from source client/extent %v", plane, wantPlane)
	}
	for axis, visible := range [2]bool{c.presence.Horizontal, c.presence.Vertical} {
		if err := c.checkBarExtent(s, axis); err != nil {
			return err
		}
		bar := c.bars[axis]
		if (s.integer(bar, "is_visible") != 0) != visible {
			return fmt.Errorf("native ScrollPanel presence differs from source")
		}
		maximum, page := s.real(bar, "get_max"), s.real(bar, "get_page")
		if maximum != float64(v.extent[axis]) || math.IsNaN(page) || math.IsInf(page, 0) ||
			math.Max(0, maximum-page) != float64(max(0, v.extent[axis]-c.client[axis])) {
			return fmt.Errorf("native ScrollPanel range differs from source client/extent")
		}
		if visible {
			size, err := scrollClientPixels(s.vector2(bar, "get_size"))
			if err != nil {
				return err
			}
			want := [2]int32{c.client[0], c.metrics.Bars.Scroll[1]}
			if axis == 1 {
				want = [2]int32{c.metrics.Bars.Scroll[0], c.client[1]}
			}
			if size != want {
				return fmt.Errorf("native ScrollPanel bar allocation %v differs from source %v", size, want)
			}
		}
	}

	position := s.vector2(v.content, "get_position")
	want := vec2{-float32(s.integer(v.viewport, "get_h_scroll")), -float32(s.integer(v.viewport, "get_v_scroll"))}
	if position != want {
		return fmt.Errorf("ScrollPanel extent plane no longer follows its projected native offset")
	}
	if !c.pendingOffset && want != (vec2{-float32(c.offset[0]), -float32(c.offset[1])}) {
		return fmt.Errorf("ScrollPanel native sink changed the source offset")
	}
	return s.err
}

func (m *tabMount) observeSourceScrolls(s *scene) error {
	if m == nil {
		return nil
	}
	for _, v := range m.sourceScrolls {
		if err := v.observeScrollClient(s); err != nil {
			return err
		}
	}
	return s.err
}
func (v *tabSourceScroll) observeScrollClient(s *scene) error {
	c := v.client
	if c == nil || !c.configured || !c.ready || s.w.uiSteps <= c.projectedAt {
		return nil
	}

	owned := c.scene()
	owned.nativeGuard = c.checkOwner
	visible := owned.integer(v.viewport, "is_visible_in_tree")
	if owned.err != nil {
		return owned.err
	}
	if visible == 0 {
		c.validated = false
		return nil
	}
	if c.dirty {
		return nil
	}
	if err := c.check(); err != nil {
		return err
	}
	full, err := scrollClientPixels(owned.vector2(v.viewport, "get_size"))
	if err != nil {
		return err
	}
	if owned.err != nil {
		return owned.err
	}
	if full != c.full {
		c.dirty, c.validated = true, false
		return nil
	}
	if err := c.verify(&owned, v); err != nil {
		return err
	}
	if c.pendingOffset {
		c.pendingOffset = false
		actual := [2]int32{int32(owned.integer(v.viewport, "get_h_scroll")), int32(owned.integer(v.viewport, "get_v_scroll"))}
		if owned.err != nil {
			return owned.err
		}
		if actual != c.offset {
			for axis, setter := range []string{"set_h_scroll", "set_v_scroll"} {
				owned.set(v.viewport, setter, int(c.offset[axis]))
			}
			if owned.err != nil {
				return owned.err
			}
			c.projectedAt = s.w.uiSteps
			return nil
		}
	}
	c.validated = true
	if err := c.refreshBars(&owned); err != nil {
		return err
	}
	if err := c.check(); err != nil {
		return err
	}
	return s.err
}

func (c *tabScrollClient) bindAnchors(s *scene) {
	for i, node := range []nodeRef{c.owner.viewport, c.owner.content, c.bars[0], c.bars[1]} {
		if node == nil {
			s.err = fmt.Errorf("source ScrollPanel anchor absent")
			return
		}
		c.anchors[i] = uint64(s.integer(node, "get_instance_id"))
		parent := s.borrowedNode(node, "get_parent")
		if parent == nil {
			s.err = fmt.Errorf("source ScrollPanel anchor parent absent")
			return
		}
		c.anchorParents[i] = uint64(s.integer(parent, "get_instance_id"))
	}
}
