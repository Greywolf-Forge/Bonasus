//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"
	"runtime/cgo"
	"strings"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type ChoiceSetting struct {
	Title         string
	Values        []string
	Selected      int
	Enabled       bool
	DisabledItems []bool
	Refresh       func() (selected int, disabled []bool)

	Switch func(int) bool
}

func (p *ChoiceSetting) refresh(s *scene, node nodeRef, combo *tabComboFace) error {
	selected, disabled := p.Refresh()
	if selected < 0 || selected >= len(p.Values) || len(disabled) != len(p.Values) || disabled[selected] {
		return fmt.Errorf("invalid refreshed selection for %s", p.Title)
	}
	for i, off := range disabled {
		if off != (len(p.DisabledItems) != 0 && p.DisabledItems[i]) {
			s.set(node, "set_item_disabled", i, off)
		}
	}
	p.DisabledItems = disabled
	if selected != p.Selected {
		p.Selected = selected
		s.set(node, "select", selected)
		combo.presentCaption(s, int32(selected))
	}
	return s.err
}

type ChoiceChecks struct {
	ReadOnly bool
	Title    string
	Labels   []string
	Initial  []bool
	Edit     *ChoiceEdit
	Change   func(int, bool) bool
}

type ChoiceCheckBounds struct {
	ScrollReady             [2]bool
	Divider, Up, Down       [4]float32
	PaneVisible             [2]bool
	VerticalOffset          [2]int
	VerticalBars            [2][4]float32
	Selection               []int
	Groups                  [][][4]float32
	Settings, Panels        [][4]float32
	Edit, Players, Sections [4]float32
	EditCaption             [4]float32
	EditText                string
	EditEnabled             bool
}

type menuRadioGroup struct {
	formChoiceGroup
	lastNotified nodeRef
}

func (s *scene) menuRadio(menu *MainStart, n nodeRef, group *menuRadioGroup, selected bool, txt string, style theme.Style, listen func(nodeRef, string, func())) (*tabToggleSkin, error) {
	s.joinChoiceGroup(n, &group.formChoiceGroup)
	group.nodes = append(group.nodes, n)
	s.set(n, "set_pressed_no_signal", selected)
	if selected {
		group.lastNotified = n
	}
	skin, err := s.menuToggle(n, txt, style, true, listen)
	if err != nil {
		return nil, err
	}
	listen(n, "pressed", func() {
		if group.lastNotified == n || s.integer(n, "is_pressed") == 0 || s.err != nil {
			return
		}
		group.lastNotified = n
		s.err = menu.sound("AS2D_IF_RADIOBUTTON")
	})
	return skin, s.err
}

func (s *scene) menuToggle(n nodeRef, txt string, style theme.Style, radio bool, listen func(nodeRef, string, func())) (*tabToggleSkin, error) {
	if err := s.tabToggleMetrics(n, style); err != nil {
		return nil, err
	}
	skin := &tabToggleSkin{control: n, style: style, radioAliases: radio, dirty: true}
	if err := skin.bind(s, n, false, false, false); err != nil {
		return nil, err
	}
	if err := skin.createCaption(s, style, txt, true); err != nil {
		return nil, err
	}
	for _, signal := range []string{"resized", "pressed", "mouse_entered", "mouse_exited", "focus_entered", "focus_exited", "button_down", "button_up"} {
		listen(n, signal, func() {
			skin.dirty = true
			switch signal {
			case "button_down":
				skin.down = true
			case "button_up":
				skin.down = false
			}
		})
	}

	return skin, s.err
}

func paintMenuToggles(s *scene, win nodeRef, skins []*tabToggleSkin) error {
	active := s.integer(win, "has_focus") != 0
	for _, skin := range skins {
		if skin.dirty || skin.windowActive != active {
			if err := skin.update(s, skin.control, active); err != nil {
				return err
			}
		}
	}
	return s.err
}

type menuCheckView struct {
	arrangeColumns func() error
	canvas         nodeRef
	panels         []nodeRef
	titles         []string
	picks          []nodeRef
	combos         []*tabComboFace
	editSkin       *editVisual
	editCaption    settingCaption
	editValue      *ChoiceEdit
	groups         [][]nodeRef
	skins          []*tabToggleSkin
	edit           nodeRef
	finish         func()
}

type settingCaption struct {
	slot     nodeRef
	text     menuHeading
	vertical float64
}

func (s *scene) newSettingCaption(row nodeRef, text string, style theme.MenuHeading) (settingCaption, error) {
	align, err := style.Label.LabelAlignment()
	if err != nil {
		return settingCaption{}, err
	}
	slot := s.add(row, "Control")
	s.set(slot, "set_mouse_filter", 2)
	h, err := s.menuHeading(slot, text, style)
	return settingCaption{slot: slot, text: h, vertical: align[1]}, err
}

func (l settingCaption) place(s *scene, width int32) {
	s.set(l.slot, "set_custom_minimum_size", vec2{float32(width), float32(l.text.height)})

	frame := l.text.clip
	shown := min(width, l.text.width)
	s.set(frame, "set_anchor", 1, l.vertical)
	s.set(frame, "set_anchor", 3, l.vertical)
	s.set(frame, "set_offset", 0, float64(width-shown))
	s.set(frame, "set_offset", 2, float64(width))
	top := -l.vertical * float64(l.text.height)
	s.set(frame, "set_offset", 1, top)
	s.set(frame, "set_offset", 3, top+float64(l.text.height))
}

func (s *scene) menuChecks(parent nodeRef, table ChoiceTable, panelStyle, scrollStyle theme.Style, listen func(nodeRef, string, func()), observeCombo func(nodeRef, string, func(*scene) error), bindings *[]cgo.Handle, token cgo.Handle, redraw func()) (*menuCheckView, error) {
	style, err := table.Menu.theme.CheckBox()
	if err != nil {
		return nil, err
	}
	v := &menuCheckView{canvas: s.add(parent, "Control")}
	s.set(v.canvas, "set_h_size_flags", 3)
	s.set(v.canvas, "set_v_size_flags", 3)
	s.set(v.canvas, "set_mouse_filter", 2)

	gap, err := scrollStyle.BoxSpacing(true)
	if err != nil {
		return nil, err
	}
	frame := s.add(v.canvas, "MarginContainer")
	s.set(frame, "set_anchors_and_offsets_preset", 15)
	for side, margin := range [4]int{8, 0, 8, 0} {
		s.set(frame, "add_theme_constant_override", [4]string{"margin_left", "margin_top", "margin_right", "margin_bottom"}[side], margin)
	}
	content := s.add(frame, "Control")
	s.set(content, "set_mouse_filter", 2)
	measure := func() { s.copyProperty(frame, "get_combined_minimum_size", v.canvas, "set_custom_minimum_size") }
	listen(frame, "minimum_size_changed", measure)
	geometry, err := panelStyle.PanelTitleGeometry()
	if err != nil {
		return nil, err
	}

	bodyMargin, err := panelStyle.FormMargin()
	if err != nil {
		return nil, err
	}
	column := func(heading string) (nodeRef, error) {

		title := strings.ToUpper(heading)
		_, _, width, height, err := s.measurePanelCaption(gfc.ScreenWidget{Text: title}, geometry.Label, "Default")
		if err != nil {
			return nil, err
		}
		inset, err := geometry.Insets(height)
		if err != nil {
			return nil, err
		}
		panel := s.add(content, "MarginContainer")
		s.set(panel, "set_h_size_flags", 3)
		s.set(panel, "set_custom_minimum_size", vec2{float32(width + geometry.Inset[0] + geometry.Inset[2] + geometry.Frame[0] + geometry.Frame[2]), 0})
		for i, side := range []string{"margin_left", "margin_top", "margin_right", "margin_bottom"} {
			if bodyMargin[i] < 0 || bodyMargin[i] > math.MaxInt32-inset[i] {
				return nil, fmt.Errorf("invalid section margin %d on %s", bodyMargin[i], side)
			}
			s.set(panel, "add_theme_constant_override", side, inset[i]+bodyMargin[i])
		}
		body := s.add(panel, "VBoxContainer")
		s.set(body, "add_theme_constant_override", "separation", 4)
		v.panels = append(v.panels, panel)
		v.titles = append(v.titles, title)
		return body, s.err
	}

	fieldGap, err := panelStyle.BoxSpacing(true)
	if err != nil {
		return nil, err
	}
	labelStyle, err := table.Menu.theme.StandardLabel()
	if err != nil {
		return nil, err
	}
	if len(table.Settings) > 0 {
		if table.ApplySetting == nil {
			return nil, fmt.Errorf("missing settings receiver")
		}
		col, err := column(table.SettingsTitle)
		if err != nil {
			return nil, err
		}
		comboStyle, err := panelStyle.StandardCombo()
		if err != nil {
			return nil, err
		}
		var labels []settingCaption
		var width int32
		for i, pick := range table.Settings {
			if pick.Selected < 0 || pick.Selected >= len(pick.Values) {
				return nil, fmt.Errorf("invalid selection for %s", pick.Title)
			}
			row := s.add(col, "HBoxContainer")
			s.set(row, "add_theme_constant_override", "separation", fieldGap)
			if pick.Title != "" {
				caption, err := s.newSettingCaption(row, pick.Title, labelStyle)
				if err != nil {
					return nil, err
				}
				labels = append(labels, caption)
				width = max(width, caption.text.width)
			}
			n := s.add(row, "OptionButton")
			s.set(n, "set_accessibility_name", pick.Title)
			s.set(n, "set_h_size_flags", 3)
			s.set(n, "set_fit_to_longest_item", false)
			s.set(n, "set_clip_text", true)
			s.set(n, "set_disabled", !pick.Enabled)
			if len(pick.DisabledItems) != 0 && len(pick.DisabledItems) != len(pick.Values) {
				return nil, fmt.Errorf("invalid disabled entries for %s", pick.Title)
			}
			for j, label := range pick.Values {
				s.set(n, "add_item", label)
				if len(pick.DisabledItems) != 0 && pick.DisabledItems[j] {
					s.set(n, "set_item_disabled", j, true)
				}
			}
			s.set(n, "select", pick.Selected)

			combo, err := s.mountComboFace(n, comboStyle, pick.Values, !pick.Enabled)
			if err != nil {
				return nil, err
			}
			combo.presentCaption(s, int32(pick.Selected))
			combo.bindChoice(observeCombo)

			s.listen(n, 0, 2+i, "DropDown", token)
			v.picks = append(v.picks, n)
			v.combos = append(v.combos, combo)
		}
		for _, label := range labels {
			label.place(s, min(width, 150))
		}
	}
	for _, g := range table.Sections {
		if len(g.Labels) != len(g.Initial) || g.Change == nil {
			return nil, fmt.Errorf("invalid checkbox section %q", g.Title)
		}
		col, err := column(g.Title)
		if err != nil {
			return nil, err
		}
		var refresh func()
		if ed := g.Edit; ed != nil {
			if ed.Check < 0 || ed.Check >= len(g.Initial) || ed.Commit == nil || ed.MaxUTF16 < 0 || v.edit != nil {
				return nil, fmt.Errorf("invalid section edit in %q", g.Title)
			}
			row := s.add(col, "HBoxContainer")
			s.set(row, "add_theme_constant_override", "separation", fieldGap)
			if ed.Label != "" {
				label, err := s.newSettingCaption(row, ed.Label, labelStyle)
				if err != nil {
					return nil, err
				}

				font, err := s.w.titleFont(labelStyle.Caption.Face)
				if err != nil {
					return nil, err
				}
				ink, err := s.w.staticEditInkX(font)
				if err != nil {
					return nil, err
				}
				inset, _, _, err := labelStyle.Label.AttachmentBox(false)
				if err != nil {
					return nil, err
				}
				width := int64(ink)*20 + int64(inset[0]) + int64(inset[2])
				if width > math.MaxInt32 {
					return nil, fmt.Errorf("Advanced Start points label exceeds GFC coordinates")
				}
				label.place(s, int32(width))
				v.editCaption = label
			}
			v.edit = s.add(row, "LineEdit")

			size, err := s.menuEditPreferred(table.Menu, 3)
			if err != nil {
				return nil, err
			}
			edStyle, face, err := table.Menu.theme.Panel.StandardEdit()
			if err != nil {
				return nil, err
			}
			v.editSkin, err = s.standardEditVisual(v.edit, edStyle, face)
			if err != nil {
				return nil, err
			}
			listen(v.edit, "resized", func() { v.editSkin.surface.dirty = true })
			s.set(row, "set_alignment", 2)
			s.set(v.edit, "set_custom_minimum_size", vec2{float32(size[0]), float32(size[1])})
			s.set(v.edit, "set_v_size_flags", 4)
			v.editValue = ed
			refresh, v.finish = s.bindChoiceEdit(v.edit, ed, g.Initial, bindings)
		}
		var nodes []nodeRef
		for i, caption := range g.Labels {
			n := s.add(col, "CheckBox")
			s.set(n, "set_disabled", g.ReadOnly)
			s.set(n, "set_pressed_no_signal", g.Initial[i])
			skin, err := s.menuToggle(n, caption, style, false, listen)
			if err != nil {
				return nil, err
			}
			v.skins = append(v.skins, skin)
			nodes = append(nodes, n)
			if g.ReadOnly {
				continue
			}
			listen(n, "pressed", func() {
				enabled := s.integer(n, "is_pressed") != 0
				g.Initial[i] = enabled
				if g.Change(i, enabled) {
					redraw()
				}
				if refresh != nil {
					refresh()
				}
			})
		}
		v.groups = append(v.groups, nodes)
	}

	dirty := true
	mark := func() { dirty = true }
	listen(content, "resized", mark)
	for _, panel := range v.panels {
		listen(panel, "minimum_size_changed", mark)
	}
	v.arrangeColumns = func() error {
		if !dirty {
			return s.err
		}
		dirty = false
		queries := make([]gfc.BoxMeasure, len(v.panels))
		var minW, minH int32
		for i, panel := range v.panels {
			sz, err := scrollClientPixels(s.vector2(panel, "get_combined_minimum_size"))
			if err != nil {
				return err
			}
			minW += sz[0]
			minH = max(minH, sz[1])
			queries[i] = gfc.BoxMeasure{Minimum: sz[0], Preferred: sz[0], Maximum: math.MaxInt32, Expand: true}
		}
		gaps := int32(max(0, len(v.panels)-1) * gap)
		s.set(content, "set_custom_minimum_size", vec2{float32(minW + gaps), float32(minH)})
		available, err := scrollClientPixels(s.vector2(content, "get_size"))
		if err != nil {
			return err
		}
		widths, err := gfc.AllocateBoxAxis(queries, max(minW, available[0]-gaps))
		if err != nil {
			return err
		}
		var x int32
		for i, panel := range v.panels {
			s.place(panel, gfc.Rect{X: x, Width: widths[i], Height: max(minH, available[1])})
			x += widths[i] + int32(gap)
		}
		measure()
		return s.err
	}
	if err := v.arrangeColumns(); err != nil {
		return nil, err
	}
	return v, s.err
}

func (v *menuCheckView) arranged(s *scene) bool {
	for _, nodes := range v.groups {
		if len(nodes) > 1 && s.observedRect(nodes[len(nodes)-1])[1] <= s.observedRect(nodes[0])[1] {
			return false
		}
	}
	return true
}

func (v *menuCheckView) bounds(s *scene, upper, lower nodeRef) ChoiceCheckBounds {
	b := ChoiceCheckBounds{Players: s.observedRect(upper), Sections: s.observedRect(lower)}
	for _, n := range v.panels {
		b.Panels = append(b.Panels, s.observedRect(n))
	}
	for _, n := range v.picks {
		b.Settings = append(b.Settings, s.observedRect(n))
		b.Selection = append(b.Selection, int(s.integer(n, "get_selected")))
	}
	for _, nodes := range v.groups {
		var rects [][4]float32
		for _, n := range nodes {
			rects = append(rects, s.observedRect(n))
		}
		b.Groups = append(b.Groups, rects)
	}
	if v.edit != nil {
		b.Edit = s.observedRect(v.edit)
		if v.editCaption.slot != nil {
			b.EditCaption = s.observedRect(v.editCaption.slot)
		}
		b.EditText = s.text(v.edit)
		b.EditEnabled = s.integer(v.edit, "is_editable") != 0
	}
	return b
}
