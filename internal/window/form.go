//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
	"runtime/cgo"
)

func (s *scene) drawForm(root nodeRef, q gfc.PopupForm, headerJustify int32, rail nodeRef, tree, previous *DialogTree) (bodyScroll *tabSourceScroll) {
	id := q.Handle()
	signal, report := tree.signal, &tree.report
	report.Forms = append(report.Forms, q)
	if q.Minimized {
		button := s.add(rail, "Button")

		s.set(button, "set_accessibility_name", q.Header)
		s.set(button, "set_custom_minimum_size", vec2{popupIconSize, popupIconSize})
		if err := s.buttonContentBox(button, [4]int32{}); err != nil {
			s.err = err
			return
		}
		tree.trackForm(button, q, "Expand", q.Header, 0)
		if q.Icon != "" {
			image := s.add(button, "TextureRect")
			s.set(image, "set_mouse_filter", 2)
			s.set(image, "set_expand_mode", 1)
			s.set(image, "set_anchors_and_offsets_preset", 15)
			info, err := s.attachButtonArt(image, q.Icon)
			if err != nil {
				s.err = err
				return
			}
			report.Textures = append(report.Textures, info)
			c := &tree.formControls[len(tree.formControls)-1]
			c.icon = image
			c.descriptor.Icon = &info
		} else {
			report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("minimized popup %d has no authored icon", q.Serial))
		}
		s.listen(button, id, 0, "Button", signal)
		if q.SDKBuilt {
			if tree.hoverTargets == nil {
				tree.hoverTargets = make(map[nodeRef]*gfc.Input)
			}
			tree.hoverTargets[button] = &gfc.Input{Frame: tree.frame, Dialog: id, Control: 0}
		}
		report.Widgets++
		return
	}
	shield := s.add(root, "Control")
	s.set(shield, "set_anchors_and_offsets_preset", 15)
	panel, contents, surface := s.formPanel(shield, q)
	if s.err != nil {
		return
	}
	footer, e := s.prepareFormFooter(q)
	if e != nil {
		s.err = e
		return
	}
	flow, e := s.fitForm(q, surface, footer)
	if e != nil {
		s.err = e
		return
	}
	if q.ResolutionDecision {
		tree.resolutionChild = &resolutionChild{serial: q.Serial, expected: q.DecisionClient, panel: panel, shield: shield, surface: surface}
		s.set(shield, "set_mouse_filter", 0)
		s.set(shield, "set_focus_mode", 2)
	}
	s.set(panel, "set_size", vec2{float32(flow.width), float32(flow.height)})
	if q.HasSize {
		s.set(contents, "set_size", vec2{float32(max(0, q.Size[0])), float32(max(0, q.Size[1]))})
	}
	surface.flow = flow
	surface.position = tree.formPositions[id]
	scroll, footerColumn := s.formColumns(contents, footer)
	firstControl := len(tree.formControls)
	surface.content = scroll
	column := s.add(scroll, "VBoxContainer")
	s.set(scroll, "set_horizontal_scroll_mode", 0)
	s.set(column, "set_h_size_flags", 3)
	s.set(column, "add_theme_constant_override", "separation", 0)

	mountLabel := func(font *titleFont, height int, text string, align int32, literal bool) nodeRef {

		slot := s.add(column, "Control")
		s.set(slot, "set_mouse_filter", 2)
		s.set(slot, "set_h_size_flags", 3)
		s.set(slot, "set_custom_minimum_size", vec2{0, float32(height)})
		label := s.titleLabel(slot, &font.face)
		s.set(label, "set_autowrap_mode", 3)
		s.set(label, "set_fit_content", false)
		s.set(label, "set_anchors_and_offsets_preset", 15)
		for side := range 4 {
			s.set(label, "set_offset", side, float64(flow.bodyCaption.Offset[side%2]))
		}
		if literal {
			s.formCaption(label, text, align, flow.metrics.Body, true)
		} else {
			s.setLabelCaption(label, text, align, flow.metrics.Body, "Default")
		}
		s.titleColors(label, flow.bodyCaption)
		return slot
	}
	if q.HasHeader() {
		mountLabel(flow.headerFont, flow.headerHeight, flow.header, headerJustify, false)
		spacer := s.add(column, "Control")
		s.set(spacer, "set_custom_minimum_size", vec2{0, float32(flow.metrics.Gap)})
		report.Widgets++
	}
	comboOrdinals := make(map[int32]int)
	for index, part := range q.Content {
		if s.err != nil {
			return
		}
		switch part.Kind {
		case "Body":
			height := flow.bodyHeight
			if flow.partHeights != nil {
				height = flow.partHeights[index]
			}

			slot := mountLabel(flow.bodyFont, height, part.Text, 1, part.Literal)
			if part.Help != "" {
				s.tree.staticTips.bindControlHelp(s, slot, q.NamedStyle, part.Help)
			}
		case "Image":
			node := s.add(column, "TextureRect")
			info, e := s.attachButtonArt(node, part.Art)
			if e != nil {
				s.err = e
				return
			}
			natural := info.naturalImageSize()
			width, height := part.Width, part.Height
			if width == 0 {
				width = int32(natural[0])
			}
			if height == 0 {
				height = int32(natural[1])
			}
			s.set(node, "set_expand_mode", 1)
			s.set(node, "set_stretch_mode", 5)
			s.set(node, "set_custom_minimum_size", vec2{float32(width), float32(height)})
			s.set(node, "set_h_size_flags", 4)
			if part.Help != "" {
				s.tree.staticTips.bindControlHelp(s, node, q.NamedStyle, part.Help)
			}
			report.Textures = append(report.Textures, info)
		case "Edit":
			edit := s.add(column, "LineEdit")
			if part.Help != "" {
				s.tree.staticTips.bindControlHelp(s, edit, q.NamedStyle, part.Help)
			}
			if q.NamedStyle.Name != "" {
				style, face, err := q.NamedStyle.StandardEdit()
				if err == nil {
					err = s.standardEdit(edit, style, face)
				}
				if err != nil {
					s.err = err
					return
				}
			}
			if flow.partHeights != nil {
				s.set(edit, "set_custom_minimum_size", vec2{0, float32(flow.editHeight)})
			}
			tree.trackForm(edit, q, "Edit", "", part.Group)
			s.listenFormFocus(tree, q, edit, "Edit")
			fields := tree.drafts[id]
			if fields == nil {
				fields = make(map[int32]string)
				tree.drafts[id] = fields
			}
			text, known := fields[part.Group]
			if !known {
				text = part.Text
				fields[part.Group] = text
			}
			s.set(edit, "set_text", text)
			s.set(edit, "set_h_size_flags", 3)
			if signal != 0 {
				group := part.Group
				if _, ok := q.CloseEdit(group); ok {
					s.listenFormEditClose(tree, edit, id, group)
				}
				handle := cgo.NewHandle(func(v string) {
					if !tree.current() {
						return
					}
					if gfc.EditUnits(v) <= int(part.MaxChars) {
						fields[group] = v
						return
					}
					current := scene{w: tree.window, tree: tree}
					column := current.integer(edit, "get_caret_column")
					value, caret := gfc.FitEdit(fields[group], v, column, int(part.MaxChars))
					current.set(edit, "set_text", value)
					current.set(edit, "set_caret_column", caret)
					if current.err != nil {
						tree.inputError = current.err
						return
					}
					if tree.current() {
						fields[group] = value
					}
				})
				tree.textSignals = append(tree.textSignals, handle)
				s.listenText(edit, "text_changed", true, handle)
			}
		case "ListBox", "CheckBoxes", "RadioButtons":
			if part.Kind == "ListBox" {
				s.drawFormList(column, tree, previous, q, index, part, flow.partHeights[index])
			} else {
				s.drawChoiceGroup(column, tree, previous, q, index, part, flow.toggles[index])
			}
		case "PullDown":
			s.drawFormPullDown(column, tree, q, part, flow.pullDowns[index], int32(flow.contentWidth), comboOrdinals[part.Group])
			comboOrdinals[part.Group]++
		case "SpinBox":
			s.drawSpinBox(column, tree, q, part)
		case "Separator":
			height := flow.separatorHeight(part)
			class := "Control"
			if height < 0 {
				class = "MarginContainer"
			}
			spacer := s.add(column, class)
			s.set(spacer, "set_mouse_filter", 2)
			s.setTabSpacer(spacer, false, height, height < 0)
		case "Button":
			i := part.Button
			row := q.Buttons[i]

			parent := column
			if row.Default && footerColumn != nil {
				parent = footerColumn
			}
			stack := s.add(parent, "MarginContainer")
			button := s.add(stack, "Button")
			if row.Help != "" {
				s.tree.staticTips.bindControlHelp(s, button, q.NamedStyle, row.Help)
			}
			if !row.Selectable() {
				s.set(button, "set_disabled", true)
				s.set(button, "set_focus_mode", 0)
			}
			if q.SDKBuilt && row.UsesSDKHelp() {
				if tree.hoverTargets == nil {
					tree.hoverTargets = make(map[nodeRef]*gfc.Input)
				}
				tree.hoverTargets[button] = &gfc.Input{Frame: tree.frame, Dialog: id, Control: i}
			}
			lineParent := s.add(stack, "MarginContainer")
			s.set(lineParent, "set_mouse_filter", 2)
			for side, name := range []string{"margin_left", "margin_top", "margin_right", "margin_bottom"} {
				s.set(lineParent, "add_theme_constant_override", name, flow.rows[i].margin[side])
			}
			s.set(stack, "set_custom_minimum_size", vec2{float32(flow.rows[i].minWidth), float32(flow.rows[i].height)})
			line := s.add(lineParent, "HBoxContainer")
			s.set(line, "set_mouse_filter", 2)
			s.set(line, "add_theme_constant_override", "separation", flow.rows[i].iconGap)
			if row.Icon != "" {
				image := s.add(line, "TextureRect")
				info, e := s.attachButtonArt(image, row.Icon)
				if e != nil {
					s.err = e
					return
				}
				s.set(image, "set_expand_mode", 1)
				s.set(image, "set_stretch_mode", 5)
				s.set(image, "set_mouse_filter", 2)
				s.set(image, "set_custom_minimum_size", vec2{popupIconSize, popupIconSize})
				s.set(image, "set_v_size_flags", 4)
				report.Textures = append(report.Textures, info)
			}
			label := s.titleLabel(line, &flow.rows[i].font.face)
			if flow.partHeights != nil {
				s.set(label, "set_autowrap_mode", 3)
				s.set(label, "set_fit_content", false)
				s.set(label, "set_custom_minimum_size", vec2{0, float32(flow.rows[i].textHeight)})
			}
			align := row.Justify
			if row.Default {
				align = 4
			}
			name := s.setFaceCaption(label, row.Text, align, row.NamedStyle)
			s.set(button, "set_accessibility_name", name)
			width := flow.contentWidth
			if row.Default && footerColumn != nil && flow.overflow {
				width += flow.metrics.ScrollWidth
			}
			s.set(button, "set_size", vec2{float32(width), float32(flow.rows[i].height)})
			if err := s.flowButton(button, label, row.NamedStyle, row.Text, nil); err != nil {
				s.err = err
				return
			}
			s.set(label, "set_h_size_flags", 3)
			s.set(label, "set_v_size_flags", 4)
			if q.ResolutionDecision {
				tree.resolutionChild.rows[i] = button
			}
			tree.trackForm(button, q, "Button", row.Text, int32(i))
			s.listenFormFocus(tree, q, button, "Button")
			s.listen(button, id, i, "Button", signal)
		default:
			s.err = fmt.Errorf("unknown source popup element %q", part.Kind)
			return
		}
		if gap := flow.gapAfter(q.Content, index); gap > 0 {
			spacer := s.add(column, "Control")
			s.set(spacer, "set_custom_minimum_size", vec2{0, float32(gap)})
		}
		report.Widgets++
	}

	for i := firstControl; i < len(tree.formControls); i++ {
		tree.formControls[i].scrollContent = scroll
	}
	if flow.overflow && s.err == nil {

		s.set(column, "set_custom_minimum_size", vec2{float32(flow.contentWidth), 0})
		bodyScroll, s.err = s.newPixelScroll(scroll, column, flow.metrics.ScrollPanel)
	}
	return
}
