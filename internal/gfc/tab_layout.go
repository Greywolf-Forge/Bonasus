// SPDX-License-Identifier: MIT
package gfc

import "bonasusx5/internal/gfc/theme"

type Expansion struct {
	Horizontal, Vertical bool
}

func TabExpansion(nodes []Node) []Expansion {
	total := make([]Expansion, len(nodes))
	inherited := make([]Expansion, len(nodes))
	for i, n := range nodes {
		for _, v := range n.Layout {
			switch v {
			case "LAYOUT_SIZE_HEXPANDING", "LAYOUT_SIZE_HFIXEDEXPANDING", "LAYOUT_SIZE_HPREFERREDEXPANDING":
				total[i].Horizontal = true
			case "LAYOUT_SIZE_VEXPANDING", "LAYOUT_SIZE_VPREFERREDEXPANDING":
				total[i].Vertical = true
			case "LAYOUT_SIZE_VPREFERRED":
				total[i].Vertical = false
			}
		}
	}
	for i := len(nodes) - 1; i >= 0; i-- {
		parent := nodes[i].Parent
		if parent < 0 || (nodes[parent].Kind != "VBox" && nodes[parent].Kind != "HBox") {
			continue
		}
		h := total[i].Horizontal
		v := total[i].Vertical
		inherited[parent].Horizontal = inherited[parent].Horizontal || h
		inherited[parent].Vertical = inherited[parent].Vertical || v
		total[parent].Horizontal = total[parent].Horizontal || h
		total[parent].Vertical = total[parent].Vertical || v
	}
	return inherited
}

func tabBox(kind string) bool { return kind == "HBox" || kind == "VBox" }

func boxSpacingFlag(flags []string) string {
	for i := len(flags) - 1; i >= 0; i-- {
		switch flags[i] {
		case "LAYOUT_SPACING_NONE", "LAYOUT_SPACING_FORM", "LAYOUT_SPACING_INNERFORM", "LAYOUT_SPACING_AUTO":
			return flags[i]
		}
	}
	return ""
}

type TabBoxLayout struct {
	Active, Horizontal, OwnedRoot bool
	Mode, Local                   string
	OwnerKind                     string
	Style                         theme.Style
}

func (b TabBoxLayout) Gap() (int, bool, error) {
	if !b.Active {
		return 0, false, nil
	}
	if b.Mode == "LAYOUT_SPACING_NONE" {
		return 0, true, nil
	}
	if b.Style.Name == "" || (b.Mode != "LAYOUT_SPACING_FORM" && b.Mode != "LAYOUT_SPACING_INNERFORM") {
		return 0, false, nil
	}
	gap, err := b.Style.BoxSpacing(b.Horizontal)
	return gap, true, err
}

func (b TabBoxLayout) SpacerSize(n Node) ([2]int32, error) {
	extent := n.SpacerExtent
	if n.SpacerFromTheme {
		spacing, err := b.Style.BoxSpacing(b.Horizontal)
		if err != nil {
			return [2]int32{}, err
		}
		extent = int32(spacing)
	}
	if b.Horizontal {
		return [2]int32{extent, 0}, nil
	}
	return [2]int32{0, extent}, nil
}

func (b TabBoxLayout) StyledOwner() bool {
	return b.Active && b.Style.Name != "" && (b.OwnerKind == "TabItem" || b.OwnerKind == "ScrollPanel" || b.OwnerKind == "Panel")
}

func (b TabBoxLayout) OuterMargin() ([4]int, error) {
	localAuto := b.Local == "" || b.Local == "LAYOUT_SPACING_AUTO"
	useMargin := b.Local == "LAYOUT_SPACING_FORM" || (localAuto && b.OwnedRoot && (b.OwnerKind == "TabItem" || b.OwnerKind == "Panel"))
	if b.StyledOwner() && useMargin {
		return b.Style.FormMargin()
	}
	return [4]int{}, nil
}

func ownedTabBox(owner Node) TabBoxLayout {
	b := TabBoxLayout{Active: true, OwnedRoot: true, OwnerKind: owner.Kind, Style: owner.NamedStyle}
	switch owner.Kind {
	case "ScrollPanel":
		b.Mode = "LAYOUT_SPACING_NONE"
	case "TabItem", "Panel":
		if !owner.Section {
			b.Mode = "LAYOUT_SPACING_FORM"
		}
	}
	return b
}

func TabBoxLayouts(nodes []Node) []TabBoxLayout {
	out := make([]TabBoxLayout, len(nodes))
	first := make([]int, len(nodes))
	for i, n := range nodes {
		p := n.Parent
		if p < 0 || p >= i {
			continue
		}
		if first[p] == 0 {
			first[p] = i + 1
			if !tabBox(nodes[p].Kind) && !tabBox(n.Kind) && !nodes[p].Section {
				switch nodes[p].Kind {
				case "TabItem", "Panel", "ScrollPanel":
					out[p] = ownedTabBox(nodes[p])
				}
			}
		}
		if !tabBox(n.Kind) {
			continue
		}
		b := out[p]
		if !tabBox(nodes[p].Kind) {
			root := first[p] - 1
			if root == i {
				b = ownedTabBox(nodes[p])
			} else if tabBox(nodes[root].Kind) {
				b = out[root]
			}
		}
		b.Active = true
		b.OwnedRoot = !tabBox(nodes[p].Kind) && first[p] == i+1
		b.Horizontal = n.Kind == "HBox"
		b.Local = boxSpacingFlag(n.Layout)
		if b.Local != "" && b.Local != "LAYOUT_SPACING_AUTO" {
			b.Mode = b.Local
		}
		out[i] = b
	}
	return out
}

func (o *Owner) changeTabBoxLayout(id uint64, d *Dialog, index int, update func(*Node)) error {
	var before []TabBoxLayout
	if !o.tabsDirty {
		before = TabBoxLayouts(d.Nodes)
	}
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	update(&d.Nodes[index])
	o.modelDirty = true
	if before != nil {
		for i, b := range TabBoxLayouts(d.Nodes) {
			if b.Active && b != before[i] {
				o.recordPaint(PaintTarget{Owner: id, Index: i, tabBoxLayout: true}, nil)
			}
		}
	}
	return nil
}
