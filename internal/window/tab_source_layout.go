//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tabSourceDomain struct {
	owner, root int
	panel       int
	members     []int
}

func tabSourceDomains(nodes []gfc.Node) ([]tabSourceDomain, error) {
	boxes := gfc.TabBoxLayouts(nodes)
	children := make([][]int, len(nodes))
	eligible := make([]bool, len(nodes))
	for i, n := range nodes {
		if n.Parent >= i || n.Parent < -1 {
			return nil, fmt.Errorf("invalid source Tab parent at %d", i)
		}
		if n.Parent >= 0 {
			children[n.Parent] = append(children[n.Parent], i)
		}
	}
	for i := len(nodes) - 1; i >= 0; i-- {
		n := nodes[i]
		raw, err := gfc.NamedLayoutFlags(n.Layout)
		if err != nil || n.Section || n.EmptyColumns != 0 || raw&0x110000 != 0 {
			continue
		}
		if n.Kind == "HBox" || n.Kind == "VBox" {
			if len(n.Flags) != 0 || !boxes[i].Active {
				continue
			}
			_, known, e := boxes[i].Gap()
			if e != nil || !known {
				continue
			}
			if _, e = boxes[i].OuterMargin(); e != nil {
				continue
			}
			eligible[i] = true
			for _, child := range children[i] {
				eligible[i] = eligible[i] && eligible[child]
			}
			continue
		}
		if len(children[i]) != 0 || n.SliderWidthSet {
			continue
		}
		flagsOK := true
		for _, flag := range n.Flags {
			switch strings.TrimPrefix(flag, "GFC_") {
			case "CF_BUTTON_LEFT", "CF_BUTTON_HCENTER", "CF_BUTTON_RIGHT":
				flagsOK = flagsOK && n.Kind == "Button"
			case "CF_LABEL_DEFAULTSIZE", "CF_LABEL_LEFT", "CF_LABEL_HCENTER", "CF_LABEL_RIGHT", "CF_LABEL_TOP", "CF_LABEL_VCENTER", "CF_LABEL_BOTTOM":
				flagsOK = flagsOK && n.Kind == "Label"
			case "CF_SLIDER_FILL_UP", "CF_SLIDER_FILL_DOWN", "CF_SLIDER_FILL_ALL", "CF_SLIDER_FILL_COLOR":
				flagsOK = flagsOK && (n.Kind == "HSlider" || n.Kind == "VSlider")
			default:
				flagsOK = false
			}
		}
		if !flagsOK {
			continue
		}
		if n.Kind == "Spacer" {

			if n.Parent >= 0 && boxes[n.Parent].Active {
				size, e := boxes[n.Parent].SpacerSize(n)
				eligible[i] = e == nil && size[0] >= 0 && size[1] >= 0
			}
			continue
		}
		defaults, e := n.NamedStyle.TabLeafLayoutDefaults(n.Kind)
		if e != nil {
			continue
		}
		effective := gfc.EffectiveLayoutFlags(raw, defaults, gfc.DescriptorExpansion(raw, defaults), 0, nil)
		if (n.Kind == "Label" || n.Kind == "CheckBox") && effective&0x440000 != 0x440000 {
			continue
		}
		eligible[i] = true
	}
	var domains []tabSourceDomain
	for i, n := range nodes {
		if n.Kind != "ScrollPanel" || n.Section || n.NamedStyle.Name == "" || len(children[i]) != 1 {
			continue
		}
		root := children[i][0]
		panel := 0

		if nodes[root].Kind == "Panel" {
			n := nodes[root]
			flags, e := gfc.NamedLayoutFlags(n.Layout)
			if e != nil || flags != 0xcc0000 || n.Text != "" || n.Section || len(n.Flags) != 0 || len(children[root]) != 1 || !boxes[i].OwnedRoot || boxes[i].Mode != "LAYOUT_SPACING_NONE" {
				continue
			}
			if _, e = n.NamedStyle.PanelClientInsets(-1); e != nil {
				continue
			}
			panel = root
			root = children[panel][0]
		}
		if !eligible[root] || !boxes[root].Active || !boxes[root].OwnedRoot {
			continue
		}
		d := tabSourceDomain{owner: i, root: root, panel: panel}
		var visit func(int)
		visit = func(index int) {
			d.members = append(d.members, index)
			for _, child := range children[index] {
				visit(child)
			}
		}
		visit(root)
		domains = append(domains, d)
	}
	return domains, nil
}

type tabSourceMeasure struct {
	raw, defaults, effective, expansion uint32
	policy                              gfc.BoxSizePolicy
	box                                 bool
	children                            []int
	intrinsic                           [3][2]int32
	sizes                               [3][2]int32
}

func (m *tabSourceMeasure) query(q gfc.BoxSizeQuery) ([2]int32, error) {
	switch q {
	case gfc.BoxMinimum:
		return m.sizes[0], nil
	case gfc.BoxPreferred:
		return m.sizes[1], nil
	case gfc.BoxMaximum:
		return m.sizes[2], nil
	}
	return [2]int32{}, fmt.Errorf("invalid source Tab query %d", q)
}
func tabQueryPair(x, y int) ([2]int32, error) {
	if x < 0 || y < 0 || int64(x) > math.MaxInt32 || int64(y) > math.MaxInt32 {
		return [2]int32{}, fmt.Errorf("Tab leaf extent outside GFC coordinates: %d,%d", x, y)
	}
	return [2]int32{int32(x), int32(y)}, nil
}

func (mount *tabMount) tabLeafQueries(s *scene, key gfc.PaintTarget, kind string, style theme.Style) ([3][2]int32, error) {
	var q [3][2]int32
	q[2] = [2]int32{math.MaxInt32, math.MaxInt32}
	switch kind {
	case "DropDown":
		c := s.tree.tabValues[key]
		if c == nil || !c.dropdown || c.combo == nil {
			return q, fmt.Errorf("missing Combo query receiver")
		}
		q[0], q[1] = c.combo.minimum, c.combo.preferred
	case "Edit":
		if s.tree.tabEdits[key] == nil {
			return q, fmt.Errorf("missing Edit query receiver")
		}
		face, err := style.EditFont()
		if err != nil {
			return q, err
		}
		font, err := s.w.titleFont(face)
		if err != nil {
			return q, err
		}
		ink, err := s.w.staticEditInkX(font)
		if err != nil {
			return q, err
		}
		q[1], q[0], err = style.TabEditQueries(ink, font.metrics.Height(), font.metrics.MaxWidth)
		if err != nil {
			return q, err
		}
	case "HSeparator", "VSeparator":
		bar := mount.separators[key]
		if bar == nil || bar.separator == nil {
			return q, fmt.Errorf("missing source Separator query receiver")
		}
		q[0] = bar.separator.Minimum()
		q[1] = q[0]
	case "Label":
		label := mount.labels[key]
		if label == nil {
			return q, fmt.Errorf("missing source Label query receiver")
		}
		q[0], q[1] = label.preferred, label.preferred
	case "CheckBox":
		c := s.tree.tabValues[key]
		if c == nil || c.toggle == nil || c.toggle.caption == nil {
			return q, fmt.Errorf("missing source CheckBox query receiver")
		}
		caption := c.toggle.caption
		_, _, union, err := caption.geometry.Content.ImageText(caption.natural, caption.bitmap)
		if err != nil {
			return q, err
		}
		preferred, err := caption.geometry.Preferred(union.Size())
		if err != nil {
			return q, err
		}
		q[1], err = tabQueryPair(preferred.X, preferred.Y)
		if err != nil {
			return q, err
		}
		q[0] = q[1]
	case "HSlider", "VSlider":
		c := s.tree.tabValues[key]
		if c == nil || c.slider == nil {
			return q, fmt.Errorf("missing source Slider query receiver")
		}
		model := c.slider.model

		model.Length = c.slider.length
		floor := model.MinimumBox()
		var err error
		q[0], err = tabQueryPair(floor[0], floor[1])
		if err != nil {
			return q, err
		}
		preferred, err := model.PreferredBox()
		if err != nil {
			return q, err
		}
		q[1], err = tabQueryPair(int(preferred.Width), int(preferred.Height))
		if err != nil {
			return q, err
		}
	default:
		return q, fmt.Errorf("unresolved source Tab leaf %s", kind)
	}
	return q, nil
}

func (mount *tabMount) measureTabSource(s *scene, owner uint64, nodes []gfc.Node, domain tabSourceDomain) (map[int]*tabSourceMeasure, error) {
	layouts := gfc.TabBoxLayouts(nodes)
	rows := make(map[int]*tabSourceMeasure, len(domain.members))
	for _, i := range domain.members {
		n := nodes[i]
		raw, err := gfc.NamedLayoutFlags(n.Layout)
		if err != nil {
			return nil, err
		}
		m := &tabSourceMeasure{raw: raw, box: n.Kind == "HBox" || n.Kind == "VBox"}
		if m.box {
			layout := layouts[i]
			gap, known, err := layout.Gap()
			if err != nil {
				return nil, err
			}
			if !known {
				return nil, fmt.Errorf("unresolved source Box spacing")
			}
			margin, err := layout.OuterMargin()
			if err != nil {
				return nil, err
			}
			if int64(gap) < math.MinInt32 || int64(gap) > math.MaxInt32 {
				return nil, fmt.Errorf("Box spacing outside int32")
			}
			m.policy = gfc.BoxSizePolicy{Horizontal: n.Kind == "HBox", Flags: raw, Spacing: int32(gap)}
			for axis, value := range margin {
				if int64(value) < math.MinInt32 || int64(value) > math.MaxInt32 {
					return nil, fmt.Errorf("Box margin outside int32")
				}
				m.policy.Margin[axis] = int32(value)
			}
			m.defaults = gfc.BoxLayoutDefaults(m.policy.Horizontal)
		} else if n.Kind == "Spacer" {

			size, err := layouts[n.Parent].SpacerSize(n)
			if err != nil {
				return nil, err
			}
			m.sizes[0], m.sizes[1] = size, size
			m.sizes[2] = [2]int32{math.MaxInt32, math.MaxInt32}
		} else {
			m.defaults, err = n.NamedStyle.TabLeafLayoutDefaults(n.Kind)
			if err != nil {
				return nil, err
			}
			m.sizes, err = mount.tabLeafQueries(s, gfc.PaintTarget{Owner: owner, Index: i}, n.Kind, n.NamedStyle)
			if err != nil {
				return nil, err
			}
		}
		rows[i] = m
		if p := rows[n.Parent]; p != nil {
			p.children = append(p.children, i)
		}
	}
	for at := len(domain.members) - 1; at >= 0; at-- {
		i := domain.members[at]
		m := rows[i]
		var childExpansion uint32
		children := make([]gfc.BoxSizeChild, 0, len(m.children))
		for _, index := range m.children {
			c := rows[index]
			childExpansion |= c.expansion
			children = append(children, gfc.BoxSizeChild{Visible: true, Flags: c.effective, Query: c.query})
		}
		m.expansion = gfc.DescriptorExpansion(m.raw, m.defaults)
		if m.box {
			m.expansion = gfc.BoxExpansion(m.raw, childExpansion)
		}
		var parent *gfc.LayoutBoxParent
		if p := rows[nodes[i].Parent]; p != nil {
			if !p.box {
				return nil, fmt.Errorf("source layout parent is not a Box")
			}
			parent = &gfc.LayoutBoxParent{Raw: p.raw, Defaults: p.defaults}
		}
		m.effective = gfc.EffectiveLayoutFlags(m.raw, m.defaults, m.expansion, childExpansion, parent)
		m.intrinsic = m.sizes
		raw := func(q gfc.BoxSizeQuery) ([2]int32, error) {
			if m.box {
				return gfc.QueryBoxSize(m.policy, children, q)
			}
			switch q {
			case gfc.BoxMinimum:
				return m.intrinsic[0], nil
			case gfc.BoxPreferred:
				return m.intrinsic[1], nil
			case gfc.BoxMaximum:
				return m.intrinsic[2], nil
			}
			return [2]int32{}, fmt.Errorf("invalid source leaf query")
		}
		for index, query := range []gfc.BoxSizeQuery{gfc.BoxMinimum, gfc.BoxPreferred, gfc.BoxMaximum} {
			size, err := gfc.ResolveLayoutSize(m.effective, query, raw)
			if err != nil {
				return nil, fmt.Errorf("source Tab node %s: %w", nodes[i].Name, err)
			}
			m.sizes[index] = size
		}
	}
	return rows, s.err
}
