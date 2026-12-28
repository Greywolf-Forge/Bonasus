//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tabDialogWindow struct {
	parent, root, body, bar, border, client, titleMargin, title, close, collapse, size nodeRef
	label                                                                              *tabLabel

	placed, sized bool
	collapsed     bool
	barHeight     int32
}

func (m *tabMount) validDialogWindow(s *scene, id uint64, root, tabs nodeRef, d *gfc.Dialog, class func(nodeRef, string) bool) bool {
	v := m.windows[id]
	if v == nil || v.label == nil {
		return false
	}
	parent, window := m.ordinary, v.root
	if d.Modal {
		parent, window = v.parent, v.parent
	} else if d.AboveInterface {
		parent = m.aboveHUD
	}
	valid := class(v.parent, "Control") && class(v.root, "Control") &&
		class(v.body, "Control") && class(v.bar, "Control") &&
		class(v.border, "MarginContainer") && class(v.client, "MarginContainer") &&
		class(v.titleMargin, "MarginContainer") && class(v.title, "Control") &&
		v.label.frame == v.title && class(v.label.caption, "RichTextLabel") &&
		v.parent == parent && root == window
	for _, edge := range [][2]nodeRef{
		{v.root, v.parent}, {v.body, v.root}, {v.bar, v.root},
		{v.border, v.body}, {v.client, v.border}, {tabs, v.client},
		{v.titleMargin, v.bar}, {v.title, v.titleMargin}, {v.label.caption, v.title},
	} {
		valid = valid && s.borrowedNode(edge[0], "get_parent") == edge[1]
	}
	if d.HasWindowClose() {
		valid = valid && class(v.close, "Button") && s.borrowedNode(v.close, "get_parent") == v.bar
	} else {
		valid = valid && v.close == nil
	}
	if v.collapse != nil {
		valid = valid && class(v.collapse, "Button") && s.borrowedNode(v.collapse, "get_parent") == v.bar
	}
	if v.size != nil {
		valid = valid && class(v.size, "Control") && s.borrowedNode(v.size, "get_parent") == v.root
	}
	return valid
}

func (s *scene) tabDialogWindow(parent nodeRef, id uint64, d *gfc.Dialog) (nodeRef, nodeRef) {
	if !s.checkNativeGuard() {
		return nil, nil
	}

	if d.Flags[1] {
		s.tree.report.PendingGraphics = append(s.tree.report.PendingGraphics,
			d.WindowStyle.Name+": dialog system actions remain unqualified")
	}
	var box theme.TitleBox
	collapsed := d.HasWindowCollapse() && d.Tool.Collapsed
	paint, err := d.WindowStyle.DialogWindowPaint()
	if d.HasWindowCollapse() {
		paint, box, err = d.WindowStyle.DialogCollapsePaint(collapsed)
	}
	if err != nil {
		s.err = err
		return nil, nil
	}
	v := &tabDialogWindow{parent: parent, root: s.add(parent, "Control"), collapsed: collapsed, barHeight: int32(paint.BarHeight)}

	v.body = s.add(v.root, "Control")
	s.set(v.body, "set_anchors_and_offsets_preset", 15)
	s.set(v.body, "set_offset", 1, paint.BarHeight)
	v.bar = s.add(v.root, "Control")
	s.set(v.bar, "set_mouse_filter", 2)
	s.set(v.bar, "set_anchor", 2, 1.0)
	s.set(v.bar, "set_offset", 3, paint.BarHeight)
	margins := func(parent nodeRef, in [4]int) nodeRef {
		n := s.add(parent, "MarginContainer")
		s.set(n, "set_anchors_and_offsets_preset", 15)
		for side, name := range []string{"margin_left", "margin_top", "margin_right", "margin_bottom"} {
			s.set(n, "add_theme_constant_override", name, in[side])
		}
		return n
	}
	v.border = margins(v.body, paint.FrameMargin)
	v.client = s.add(v.border, "MarginContainer")
	labelMargin := paint.BarMargin

	right := labelMargin[2]
	dock := func(style theme.Style, width, control int) nodeRef {
		h := paint.BarHeight - labelMargin[1] - labelMargin[3]
		if s.err != nil {
			return nil
		}
		if h <= 0 || right+width > math.MaxInt32 {
			s.err = fmt.Errorf("invalid title button docks in %s", d.WindowStyle.Name)
			return nil
		}
		n, e := s.titleButton(v.bar, style, gfc.Rect{Width: int32(width), Height: int32(h)})
		if e != nil {
			s.err = e
			return nil
		}
		s.set(n, "set_anchor", 2, 1.0)
		s.set(n, "set_anchor", 0, 1.0)
		s.set(n, "set_offset", 0, -right-width)
		s.set(n, "set_offset", 1, labelMargin[1])
		s.set(n, "set_offset", 2, -right)
		s.set(n, "set_offset", 3, paint.BarHeight-labelMargin[3])
		s.listen(n, id, control, "Button", s.tree.tabMount.signal)
		right += width
		return n
	}
	spacing := int32(0)
	if d.HasWindowClose() {
		items, e := paint.DialogCloseMetrics()
		if e != nil {
			s.err = e
			return nil, nil
		}
		v.close = dock(paint.Close, int(items.CloseWidth), gfc.TabWindowClose)
		spacing = items.LabelSpacing
	}
	if d.HasWindowCollapse() {
		if v.close != nil {
			right += int(box.Spacing)
		}
		v.collapse = dock(box.Style, int(box.Width), gfc.TabWindowCollapse)
		spacing = box.LabelSpacing
	}
	if s.err != nil {
		return nil, nil
	}
	labelMargin[2] = right + int(spacing)
	v.titleMargin = margins(v.bar, labelMargin)

	s.set(v.titleMargin, "set_mouse_filter", 2)
	v.title = s.add(v.titleMargin, "Control")
	s.set(v.title, "set_mouse_filter", 2)
	s.set(v.title, "set_clip_contents", true)

	v.label = &tabLabel{frame: v.title, caption: s.add(v.title, "RichTextLabel"),
		text: d.Title, style: paint.Label, titleBar: true}
	v.label.paint(s)
	for _, dock := range []struct {
		node   nodeRef
		layers []theme.PanelLayer
		name   string
	}{
		{v.client, paint.Inner, "Window.Inner"},
		{v.body, paint.Frame, "Window.InFrameBorder"},
		{v.bar, paint.Bar, "Window.TitleBar"},
	} {
		s.trackSurface(&formSurface{frame: dock.node, skin: &theme.WindowSurface{Layers: dock.layers},
			name: d.WindowStyle.Name + "." + dock.name, dirty: true})
	}
	if s.tree.tabMount.windows == nil {
		s.tree.tabMount.windows = make(map[uint64]*tabDialogWindow)
	}
	s.tree.tabMount.windows[id] = v
	s.sizableWindow(v)
	if collapsed {
		s.set(v.body, "set_visible", false)
		if v.size != nil {
			s.set(v.size, "set_visible", false)
		}
	}
	return v.root, v.client
}
