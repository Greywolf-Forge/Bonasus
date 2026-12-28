//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/gfc"
)

func (s *scene) menuFocusOrder(nodes []nodeRef) {
	for i, n := range nodes {
		s.copyProperty(nodes[(i+1)%len(nodes)], "get_path", n, "set_focus_next")
		s.copyProperty(nodes[(i+len(nodes)-1)%len(nodes)], "get_path", n, "set_focus_previous")
	}
}

func (s *scene) finalSetupFields(root nodeRef, page ChoicePage, listen func(nodeRef, string, func()), done func(int)) (func(), error) {
	menu := page.MenuFooter
	if menu == nil || len(page.Fields) == 0 || len(page.Fields) != len(page.FieldPrompts) {
		return nil, fmt.Errorf("final setup requires named catalogs")
	}
	outer, err := menu.theme.MapSelectorPanel()
	if err != nil {
		return nil, err
	}
	columns, err := menu.theme.PanelColumns("Panel_Black25_Style")
	if err != nil {
		return nil, err
	}
	rows, err := menu.theme.ButtonStyle("Panel_TanL_Style")
	if err != nil {
		return nil, err
	}
	summary, err := menu.theme.ButtonStyle("Panel_Tan15_Style")
	if err != nil {
		return nil, err
	}
	if outer == nil || rows == nil || summary == nil {
		return nil, fmt.Errorf("final setup panel style missing")
	}
	themes, err := menu.theme.PanelHeading()
	if err != nil {
		return nil, err
	}
	r := s.w.setupPanel(0, 0)
	s.set(root, "set_anchors_and_offsets_preset", 15)
	panel, err := s.selectorPanel(root, *outer, gfc.Rect{Width: r.Width, Height: r.Height})
	if err != nil {
		return nil, err
	}
	sectionTitle, err := menu.theme.SectionHeading()
	if err != nil {
		return nil, err
	}
	radio, err := menu.theme.ButtonStyle("Button_ToggleRadio_Style")
	if err != nil {
		return nil, err
	}
	scrollStyle, err := menu.theme.ButtonStyle("GFC_Control_StandardScrollPanel_Style")
	if err != nil {
		return nil, err
	}
	if radio == nil || scrollStyle == nil {
		return nil, fmt.Errorf("final setup radio or ScrollPanel style missing")
	}
	in := themes.Margin
	area := gfc.Rect{X: int32(in[0]), Y: int32(in[1]), Width: r.Width - int32(in[0]+in[2]), Height: r.Height - int32(in[1]+in[3])}
	heading, err := s.menuHeading(panel, strings.ToUpper(page.Title), themes.MenuHeading)
	if err != nil {
		return nil, err
	}

	rm := themes.RowMargin
	titleRow := area
	titleRow.Y += int32(rm[1])
	top := int32(rm[1]+rm[3]) + int32(heading.place(s, titleRow))
	area.Y += top
	area.Height -= top
	area.X += int32(rm[0])
	area.Width -= int32(rm[0] + rm[2])
	gap := menu.theme.HSpacing

	var descriptions [2][]string
	for _, f := range page.Fields {
		descriptions[0] = append(descriptions[0], f.Title)
		descriptions[0] = append(descriptions[0], f.Options...)
	}
	for _, section := range page.SummarySections {
		descriptions[1] = append(descriptions[1], section...)
	}
	var widths []gfc.BoxMeasure
	for _, content := range descriptions {
		m, err := menu.measure(s, panel, content)
		if err != nil {
			return nil, err
		}
		var pref int32
		for _, c := range m {
			pref = max(pref, c.Preferred[0])
		}
		widths = append(widths, gfc.BoxMeasure{Preferred: pref, Maximum: math.MaxInt32, Expand: true})
	}
	w, err := gfc.AllocateBoxAxis(widths, area.Width-gap)
	if err != nil {
		return nil, err
	}
	var body [2]nodeRef
	var clients [2]gfc.Rect
	for i, style := range columns {
		col := area
		col.Width = w[i]
		body[i], err = s.selectorPanel(panel, style, col)
		if err != nil {
			return nil, err
		}
		clients[i], err = selectorBoxClient(style, col.Width, col.Height)
		if err != nil {
			return nil, err
		}
		area.X += w[i] + gap
	}
	right := clients[1]
	if len(page.SummarySections) == 0 {
		return nil, fmt.Errorf("final setup summary missing")
	}
	sizes := make([]gfc.BoxMeasure, len(page.SummarySections))
	for i, content := range page.SummarySections {
		sizes[i] = gfc.BoxMeasure{Preferred: int32(len(content)) * int32(menu.normal.Height()), Maximum: math.MaxInt32, Expand: true}
	}
	blocks, err := gfc.AllocateBoxAxis(sizes, right.Height-int32(len(sizes)-1)*menu.theme.VSpacing)
	if err != nil {
		return nil, err
	}
	for i, section := range page.SummarySections {
		block := right
		block.Height = blocks[i]
		info, err := s.selectorPanel(body[1], *summary, block)
		if err != nil {
			return nil, err
		}
		lines, err := selectorBoxClient(*summary, block.Width, block.Height)
		if err != nil {
			return nil, err
		}

		w, h := int32(140), int32(112)
		if i == 1 {
			w, h = 112, 124
		}
		preview := gfc.Rect{Width: w, Height: h, X: lines.X + menu.theme.HSpacing, Y: lines.Y + (lines.Height-h)/2}
		surface, e := s.menuPreviewSurface(info, menu.theme, preview, i == 0)
		if e != nil {
			return nil, e
		}
		if i == 0 && page.Picker != nil {
			if e = surface.world(s, page.Picker, page.PreviewMap, page.PreviewSettings); e != nil {
				return nil, e
			}
		}
		if i == 1 {
			if e = surface.show(s, page.PlayerPortrait, page.PlayerIcon, page.PlayerBackdrop); e != nil {
				return nil, e
			}
		}
		lines.Width -= w + 3*menu.theme.HSpacing
		lines.X += w + 3*menu.theme.HSpacing
		contentHeight := int32(len(section)) * (int32(menu.normal.Height()) + menu.theme.VSpacing)
		lines.Y += max(0, (lines.Height-contentHeight)/2)
		for _, text := range section {
			h, err := s.menuHeading(info, text, sectionTitle)
			if err != nil {
				return nil, err
			}
			dy := int32(h.place(s, lines)) + menu.theme.VSpacing
			lines.Y += dy
			lines.Height -= dy
		}
		right.Y += block.Height + menu.theme.VSpacing
	}
	groups := make([]menuRadioGroup, len(page.Fields))
	var skins []*tabToggleSkin
	var order []nodeRef
	var initial nodeRef
	left := clients[0]
	spans := make([]gfc.BoxMeasure, len(groups))
	for i, f := range page.Fields {
		if f.Selected < 0 || f.Selected >= len(f.Options) {
			return nil, fmt.Errorf("invalid selection in %q", f.Title)
		}
		var extent int32
		for _, name := range f.Options {
			q, e := s.queryToggle(*radio, name)
			if e != nil {
				return nil, e
			}
			extent += int32(q.preferred.Y)
		}
		spans[i] = gfc.BoxMeasure{Maximum: math.MaxInt32, Expand: true, Preferred: extent}
	}

	heights, err := gfc.AllocateBoxAxis(spans, left.Height)
	if err != nil {
		return nil, err
	}
	for i, f := range page.Fields {
		section := left
		section.Height = heights[i]
		left.Y += section.Height

		h, err := s.menuHeading(body[0], strings.ToUpper(f.Title), sectionTitle)
		if err != nil {
			return nil, err
		}
		row := section

		row.X += int32(rm[0])
		row.Width = min(row.Width-int32(rm[0]), h.width)
		dy := int32(h.place(s, row))
		s.tree.staticTips.bindControlHelp(s, h.clip, *outer, page.FieldPrompts[i])
		section.Y += dy
		section.Height -= dy
		list, err := s.selectorPanel(body[0], *rows, section)
		if err != nil {
			return nil, err
		}
		client, err := selectorBoxClient(*rows, section.Width, section.Height)
		if err != nil {
			return nil, err
		}
		scroll := s.add(list, "ScrollContainer")
		s.place(scroll, client)
		s.set(scroll, "set_horizontal_scroll_mode", 0)

		s.set(scroll, "set_focus_mode", 0)
		box := s.add(scroll, "VBoxContainer")
		if err := s.addMenuScroll(scroll, box, *scrollStyle); err != nil {
			return nil, err
		}
		s.set(box, "add_theme_constant_override", "separation", 0)
		for j, caption := range f.Options {
			n := s.add(box, "CheckBox")
			skin, err := s.menuRadio(menu, n, &groups[i], j == f.Selected, caption, *radio, listen)
			if err != nil {
				return nil, err
			}
			skins = append(skins, skin)
			order = append(order, n)
			listen(n, "pressed", func() {
				for _, v := range skins {
					v.dirty = true
				}
			})
			if initial == nil && j == f.Selected {
				initial = n
			}
		}
	}
	footer := menu.present(s, root, ChoicePage{Back: page.Back, Mapped: page.Mapped, footerFocus: func(nodes []nodeRef) {

		cycle := append([]nodeRef{nodes[0]}, order...)
		s.menuFocusOrder(append(cycle, nodes[1:]...))
	}}, &menuConfirmation{page.Accept, true}, listen, func(id int) {
		if id >= 0 {
			for i := range groups {
				j := int(groups[i].read(s).Selected)
				if j < 0 {
					s.err = fmt.Errorf("missing selection for %q", page.Fields[i].Title)
					return
				}
				page.Fields[i].Selected = j
			}
		}
		done(id)
	})
	s.set(initial, "grab_focus")
	win := s.borrowedNode(root, "get_window")
	lastFocus := [2]int{-1, -1}
	dirty := true
	listen(root, "resized", func() { dirty = true })
	return func() {
		if dirty {
			size := s.observedRect(root)
			s.place(panel, s.w.setupPanel(int32(size[2]), int32(size[3])))
			dirty = false
		}
		footer()
		if s.err == nil {
			s.err = s.refreshMenuScrolls()
		}
		if s.err == nil {
			s.err = paintMenuToggles(s, win, skins)
		}
		if page.FieldFocused != nil && s.err == nil {
			focus := s.focusOwner(root)
			for i, group := range groups {
				for j, n := range group.nodes {
					if n != focus || s.integer(n, "is_pressed") == 0 || lastFocus == [2]int{i, j} {
						continue
					}
					c := s.tree.menuScrolls[i].client
					row, viewport := s.observedRect(n), s.observedRect(c.owner.viewport)
					if c.validated && s.w.uiSteps > c.projectedAt && row[1] >= viewport[1] && row[1]+row[3] <= viewport[1]+float32(c.client[1]) {
						lastFocus = [2]int{i, j}
						page.FieldFocused(i, j)
					}
				}
			}
		}
	}, s.err
}
