//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tabSourceScroll struct {
	key               gfc.PaintTarget
	root              int
	viewport, content nodeRef
	panel             int
	panelClient       nodeRef
	style             theme.Style
	client            *tabScrollClient
	clientExpected    bool
	extent            [2]int32
	clientSize        [2]int32
	leaves            []tabScrollLeaf
	menuFocus         nodeRef
	initialized       bool
	rects             map[int]gfc.Rect
	minima            map[int][2]int32
}

func (m *tabMount) validSourceScrolls(s *scene, frame *gfc.Frame, class func(nodeRef, string) bool) bool {
	if m == nil {
		return true
	}
	count := 0
	for _, owner := range frame.MountedDialogIDs() {
		d, _ := frame.Dialog(owner)
		domains, err := tabSourceDomains(d.Nodes)
		if err != nil {
			s.err = err
			return false
		}
		for _, domain := range domains {
			count++
			key := gfc.PaintTarget{Owner: owner, Index: domain.owner}
			view := m.sourceScrolls[key]
			if view != nil && view.client != nil && view.client.configured && !view.client.checkChildren(s) {
				return false
			}
			if view == nil || view.key != key || view.root != domain.root || view.panel != domain.panel || view.viewport != m.nodes[key] || !class(view.viewport, "ScrollContainer") ||
				!class(view.content, "Control") || s.borrowedNode(view.content, "get_parent") != view.viewport {
				return false
			}
			if view.clientExpected != (view.client != nil) || view.style != d.Nodes[domain.owner].NamedStyle || (view.client != nil &&
				(view.client.style != view.style || len(d.Nodes[domain.owner].Flags) != 0 || !view.client.valid(s, view.viewport, class))) {
				return false
			}
			rootParent := view.content
			if domain.panel != 0 {
				panelKey := gfc.PaintTarget{Owner: owner, Index: domain.panel}
				panel := m.nodes[panelKey]
				if !m.validPanel(panelKey, class) || s.borrowedNode(panel, "get_parent") != view.content ||
					!class(view.panelClient, "Control") || s.borrowedNode(view.panelClient, "get_parent") != panel {
					return false
				}
				rootParent = view.panelClient
			}
			for _, i := range domain.members {
				member := gfc.PaintTarget{Owner: owner, Index: i}
				node := m.nodes[member]
				parent := rootParent
				if i != domain.root {
					parent = m.nodes[gfc.PaintTarget{Owner: owner, Index: d.Nodes[i].Parent}]
				}
				switch d.Nodes[i].Kind {
				case "Label":
					if !m.validLabel(member, class) || s.borrowedNode(m.labels[member].caption, "get_parent") != node {
						return false
					}
				case "CheckBox":
					c := s.tree.tabValues[member]
					if c == nil || !c.checkbox || !s.tree.validTabToggle(s, member, c, class) {
						return false
					}
				case "HSlider", "VSlider":
					c := s.tree.tabValues[member]
					if c == nil || c.key != member || c.node != node || c.checkbox || c.dropdown ||
						!class(node, "Slider") || !class(c.allocation, "Control") ||
						s.borrowedNode(node, "get_parent") != c.allocation ||
						c.slider == nil || c.slider.control != c || !c.slider.valid(s, class) {
						return false
					}
					node = c.allocation
				}
				if !class(node, "Control") || s.borrowedNode(node, "get_parent") != parent {
					return false
				}
				if d.Nodes[i].Kind == "HBox" || d.Nodes[i].Kind == "VBox" {
					box := m.layoutBoxes[gfc.PaintTarget{Owner: owner, Index: i}]
					if box.sourceScroll != key || box.content != node || box.parent != parent || box.margin != nil {
						return false
					}
				}
			}
		}
	}
	return count == len(m.sourceScrolls) && s.err == nil
}

type tabScrollProjection struct {
	key    gfc.PaintTarget
	domain tabSourceDomain
	style  theme.Style
}
type tabScrollLeaf struct {
	index int
	kind  string
	style theme.Style
	sizes [3][2]int32
}

func (m *tabMount) advanceSourceScrolls(s *scene, frame *gfc.Frame) error {
	if m == nil {
		return nil
	}
	if len(m.scrollOrder) != len(m.sourceScrolls) {
		return fmt.Errorf("source ScrollPanel inventory changed without mount replacement")
	}
	if len(m.scrollOrder) > 0 && frame.Revision() != m.scrollRevision {
		return m.refreshSourceScrolls(s, frame)
	}
	for _, p := range m.scrollOrder {
		v := m.sourceScrolls[p.key]
		if v == nil || v.key != p.key || !v.initialized || v.root != p.domain.root || v.panel != p.domain.panel ||
			v.style != p.style || v.clientExpected != (v.client != nil) {
			return fmt.Errorf("source ScrollPanel changed without a layout update")
		}
		same, err := v.advance(s, m)
		if err != nil {
			return err
		}
		if same {
			continue
		}
		d, ok := frame.Dialog(p.key.Owner)
		if !ok {
			return fmt.Errorf("source ScrollPanel lost its dialog")
		}
		if err := v.refresh(s, m, d.Nodes, p.domain); err != nil {
			return err
		}
	}
	return s.err
}

func (v *tabSourceScroll) advance(s *scene, mount *tabMount) (bool, error) {
	if v.client != nil && !v.client.checkChildren(s) {
		return false, fmt.Errorf("source ScrollPanel inventory changed before layout: %v", s.err)
	}
	for _, leaf := range v.leaves {
		key := gfc.PaintTarget{Owner: v.key.Owner, Index: leaf.index}
		q, err := mount.tabLeafQueries(s, key, leaf.kind, leaf.style)
		if err != nil || q != leaf.sizes {
			return false, err
		}
	}
	size, plan, err := v.planLayout(s, v.extent)
	if err != nil || size != v.clientSize {
		return false, err
	}

	if v.client != nil {
		v.client.project(s, v.viewport, plan)
	}
	return true, s.err
}

func (m *tabMount) refreshSourceScrolls(s *scene, frame *gfc.Frame) error {
	if m == nil || len(m.sourceScrolls) == 0 {
		return nil
	}
	m.scrollOrder = m.scrollOrder[:0]
	for _, owner := range frame.MountedDialogIDs() {
		d, _ := frame.Dialog(owner)
		domains, err := tabSourceDomains(d.Nodes)
		if err != nil {
			return err
		}
		for _, domain := range domains {
			key := gfc.PaintTarget{Owner: owner, Index: domain.owner}
			view := m.sourceScrolls[key]
			if view == nil || view.root != domain.root || view.panel != domain.panel {
				return fmt.Errorf("source ScrollPanel domain changed without mount replacement")
			}
			if err := view.refresh(s, m, d.Nodes, domain); err != nil {
				return err
			}
			m.scrollOrder = append(m.scrollOrder, tabScrollProjection{key: key, domain: domain, style: d.Nodes[domain.owner].NamedStyle})
		}
	}
	if len(m.scrollOrder) != len(m.sourceScrolls) {
		return fmt.Errorf("source ScrollPanel domain count changed without mount replacement")
	}
	m.scrollRevision = frame.Revision()
	return s.err
}

func (v *tabSourceScroll) refresh(s *scene, mount *tabMount, nodes []gfc.Node, domain tabSourceDomain) error {
	if v.client != nil && v.client.configured && !v.client.checkChildren(s) {
		return fmt.Errorf("source ScrollPanel inventory changed before layout: %v", s.err)
	}
	rows, err := mount.measureTabSource(s, v.key.Owner, nodes, domain)
	if err != nil {
		return err
	}
	root := rows[domain.root]
	extent := root.sizes[0]
	var border [2]int32
	if domain.panel != 0 {
		in, e := nodes[domain.panel].NamedStyle.PanelClientInsets(-1)
		if e != nil {
			return e
		}
		border, e = tabQueryPair(in[0]+in[2], in[1]+in[3])
		if e != nil {
			return e
		}
		for axis, padding := range border {
			if extent[axis] > math.MaxInt32-padding {
				return fmt.Errorf("panel extent exceeds GFC coordinates")
			}
			extent[axis] += padding
		}
	}
	if v.client != nil && !v.client.configured && (extent[0] <= 0 || extent[1] <= 0) {
		s.tree.report.PendingGraphics = append(s.tree.report.PendingGraphics, nodes[domain.owner].Name+": source ScrollPanel zero content extent is outside the qualified client domain")
		v.client, v.clientExpected = nil, false
	}
	if v.client != nil && (v.style != nodes[domain.owner].NamedStyle || len(nodes[domain.owner].Flags) != 0) {
		return fmt.Errorf("source ScrollPanel client profile changed without mount replacement")
	}
	clientSize, plan, err := v.planLayout(s, extent)
	if err != nil {
		return err
	}
	client := gfc.Rect{Width: max(clientSize[0], extent[0]), Height: max(clientSize[1], extent[1])}
	panelRect := client
	client.Width -= border[0]
	client.Height -= border[1]
	rootRect, err := gfc.PlaceLayoutSize(root.effective, root.query, client)
	if err != nil {
		return err
	}
	rects := make(map[int]gfc.Rect, len(rows))
	rects[domain.root] = rootRect
	for _, i := range domain.members {
		row := rows[i]
		if !row.box {
			continue
		}
		children := make([]gfc.BoxSizeChild, 0, len(row.children))
		for _, index := range row.children {
			child := rows[index]
			children = append(children, gfc.BoxSizeChild{Visible: true, Flags: child.effective, Query: child.query})
		}
		own := rects[i]
		placement, err := gfc.PlaceBoxChildren(row.policy, row.effective, children, gfc.Rect{Width: own.Width, Height: own.Height})
		if err != nil {
			return fmt.Errorf("source Box %s: %w", nodes[i].Name, err)
		}
		for _, child := range placement.Children {
			rects[row.children[child.Index]] = child.Rectangle
		}
	}

	if v.client != nil {
		v.configureClient(s)
		if s.err != nil {
			return s.err
		}
		if !v.initialized || v.extent != extent {
			v.client.validated = false
			v.client.projectedAt = s.w.uiSteps
		}
		v.client.project(s, v.viewport, plan)
	}
	if !v.initialized || v.extent != extent {
		s.set(v.content, "set_custom_minimum_size", vec2{float32(extent[0]), float32(extent[1])})
	}
	if domain.panel != 0 {
		key := gfc.PaintTarget{Owner: v.key.Owner, Index: domain.panel}
		panel := mount.nodes[key]
		if !v.initialized || v.rects[domain.panel] != panelRect {
			s.place(panel, panelRect)
		}
		rects[domain.panel] = panelRect
	}
	for _, i := range domain.members {
		key := gfc.PaintTarget{Owner: v.key.Owner, Index: i}
		node := mount.nodes[key]
		if nodes[i].Kind == "HSlider" || nodes[i].Kind == "VSlider" {
			node = s.tree.tabValues[key].allocation
		}
		minimum := rows[i].sizes[0]
		if old, ok := v.minima[i]; !ok || old != minimum {
			s.set(node, "set_custom_minimum_size", vec2{float32(minimum[0]), float32(minimum[1])})
		}
		if old, ok := v.rects[i]; !ok || old != rects[i] {
			s.place(node, rects[i])
		}
		if s.err != nil {
			return s.err
		}
	}
	v.extent, v.initialized, v.rects = extent, true, rects
	v.clientSize = clientSize
	v.leaves = v.leaves[:0]
	for _, i := range domain.members {
		if row := rows[i]; !row.box && nodes[i].Kind != "Spacer" {
			v.leaves = append(v.leaves, tabScrollLeaf{index: i, kind: nodes[i].Kind, style: nodes[i].NamedStyle, sizes: row.intrinsic})
		}
	}
	v.minima = make(map[int][2]int32, len(rows))
	for i, row := range rows {
		v.minima[i] = row.sizes[0]
	}
	return s.err
}

func (v *tabSourceScroll) planLayout(s *scene, extent [2]int32) (size [2]int32, plan tabScrollClientPlan, err error) {
	if v.client != nil {
		plan, err = v.client.plan(s, v.viewport, extent)
		return plan.client, plan, err
	}

	native := s.observedRect(v.content)
	if s.err != nil {
		return size, plan, s.err
	}
	for _, x := range native[2:] {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) || x < 0 || float64(x) > math.MaxInt32 {
			return size, plan, fmt.Errorf("invalid source scroll client")
		}
	}
	return [2]int32{int32(native[2]), int32(native[3])}, plan, nil
}
