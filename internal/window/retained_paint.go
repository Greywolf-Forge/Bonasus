//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"errors"
	"fmt"
)

func (t *DialogTree) applyPaint(frame *gfc.Frame) (paintDecision, error) {
	decision, err := t.preflightPaint(frame)
	if err != nil || decision != paintRetained {
		return decision, err
	}

	s := scene{w: t.window, tree: t, paintFrame: frame}
	helpChanged, refreshHit := false, false
	ok := frame.PaintSince(t.frame, func(owner uint64, area gfc.HelpArea) {
		if s.err != nil {
			return
		}
		for _, h := range t.help {
			if h != nil && h.owner == owner {
				s.err = h.update(&s, area)
				helpChanged = true
				return
			}
		}
		s.err = fmt.Errorf("missing configured help for retained screen %d", owner)
	}, func(key gfc.PaintTarget, v gfc.ScreenWidget) {
		if s.err != nil {
			return
		}
		key.Index = t.physicalSlot(key.Owner, key.Index)
		switch {
		case v.Edit != nil:
			field := t.screenEdits[key]
			field.inputLimit = v.Edit.InputLimit()
			field.presentDocument(&s, v.Text, v.Edit.Source, v.Edit.Replacement)
		case v.Graph != nil:
			s.err = t.graphs[key].paint(&s, v.Graph)
		case v.Drawing != nil:
			canvas := t.drawings[key]
			if canvas == nil {
				s.err = fmt.Errorf("missing retained DrawControl %d:%d", key.Owner, key.Index)
				return
			}
			s.err = canvas.paint(&s, v)
		case v.Kind == "Label":
			node := t.labels[key]
			if node == nil {
				s.err = fmt.Errorf("missing retained label %d:%d", key.Owner, key.Index)
				return
			}
			s.refreshScreenLabel(node, v)
			refreshHit = refreshHit || v.HasLabelHelp()
		case v.Kind == "ActionText":
			s.err = t.replaceActionText(&s, key, v, frame)
			refreshHit = true
		case v.Kind == "StackedBar":
			if !v.Hidden {
				bar := t.bars[key]
				if bar == nil {
					s.err = fmt.Errorf("missing retained stacked bar %d:%d", key.Owner, key.Index)
					return
				}
				s.err = bar.paint(&s, v.Bar)
			}
		case v.Kind == "Panel":

		case v.EndTurnButton:
			t.acceptEndTurnState(key.Owner, v)
		default:
			s.err = fmt.Errorf("unexpected retained paint for widget %q", v.Kind)
		}
	}, func(key gfc.PaintTarget, paint gfc.TabPaint) {
		t.applyTabPaint(&s, t.tabMount, t, key, paint)
	})
	if s.err == nil {
		s.err = t.tabMount.refreshSourceScrolls(&s, frame)
	}
	s.checkNativeGuard()
	s.err = errors.Join(s.err, t.inputError)
	if !ok || s.err != nil {
		if !ok && s.err == nil {
			s.err = fmt.Errorf("retained paint changed after preflight")
		}
		return paintRetained, s.err
	}
	if helpChanged {
		t.reportHelp()
	}
	t.presentPaint(frame)
	if refreshHit {
		return paintRetained, t.window.refreshCursor()
	}
	return paintRetained, nil
}

func (t *DialogTree) presentPaint(frame *gfc.Frame) {
	t.frame = frame
	t.report.Revision = frame.Revision()
	t.report.PaintUpdates++
	if t.signal != 0 {
		t.signal.Value().(*signalTarget).frame = frame
	}
	if m := t.tabMount; m != nil && m.signal != 0 {
		m.signal.Value().(*signalTarget).frame = frame
	}
}

func (s *scene) setTabSpacer(out nodeRef, horizontal bool, extent int32, margin bool) {
	size := vec2{0, float32(extent)}
	side := "margin_top"
	if horizontal {
		size, side = vec2{float32(extent), 0}, "margin_left"
	}
	if margin {
		for _, edge := range []string{"margin_top", "margin_left", "margin_bottom", "margin_right"} {
			offset := int32(0)
			if edge == side && extent < 0 {
				offset = extent
			}
			s.set(out, "add_theme_constant_override", edge, int(offset))
		}
	}
	s.set(out, "set_custom_minimum_size", size)
}

func (s *scene) applyPlainSpacers(layout gfc.TabBoxLayout, nodes []nodeRef) {
	if len(nodes) == 0 || s.err != nil {
		return
	}
	extent, err := layout.Style.BoxSpacing(layout.Horizontal)
	if err != nil {
		s.err = err
		return
	}
	for _, node := range nodes {
		s.setTabSpacer(node, layout.Horizontal, int32(extent), true)
	}
}

func (s *scene) applyTabBoxLayout(view tabLayoutBox, layout gfc.TabBoxLayout, refresh bool) {
	if view.sourceScroll.Owner != 0 {
		return
	}

	gap, known, err := layout.Gap()
	if err != nil {
		s.err = err
		return
	}
	if known {
		s.set(view.content, "add_theme_constant_override", "separation", gap)
	} else if refresh {
		s.set(view.content, "remove_theme_constant_override", "separation")
	}
	if refresh {
		s.applyPlainSpacers(layout, view.plainSpacers)
	}
	if view.margin != nil {
		margins, err := layout.OuterMargin()
		if err != nil {
			s.err = err
			return
		}
		for side, name := range [...]string{"margin_left", "margin_top", "margin_right", "margin_bottom"} {
			s.set(view.margin, "add_theme_constant_override", name, margins[side])
		}
	}
}

func (t *DialogTree) applyTabPaint(s *scene, mount *tabMount, previous *DialogTree, key gfc.PaintTarget, paint gfc.TabPaint) {
	s.err = errors.Join(s.err, previous.inputError)
	if s.err != nil {
		return
	}

	defer func() { s.err = errors.Join(s.err, previous.inputError) }()
	if paint.BoxLayout != nil {
		s.applyTabBoxLayout(mount.layoutBoxes[key], *paint.BoxLayout, true)
		return
	}
	if paint.Kind == "BrushChoice" {
		s.err = mount.brushChoices[key].selectCell(s, paint.Brush)
		return
	}
	if paint.Kind == "SliderWidth" {
		c := t.tabValues[key]
		m, _, err := c.sliderStyle.SliderMetrics(c.vertical)
		if err != nil {
			s.err = err
			return
		}
		s.setTabSliderTrack(c, paint.Value, m.TrackOrigin(c.vertical))
		c.slider.length, c.slider.fixed = paint.Value, true
		c.slider.size = [2]int{-1, -1}
		return
	}
	if paint.Kind == "EditInputPolicy" {
		t.tabEdits[key].setInputPolicy(s, paint.Disabled, paint.NoAcquire)
		return
	}
	if paint.Kind == "Spinner" {
		spin := mount.spinners[key]
		if paint.Availability {
			spin.setDisabled(s, paint.Disabled)
			return
		}
		if paint.Source == &spin.source && paint.SpinValue != spin.sent || paint.SpinValue == spin.state.value.Value {
			return
		}
		spin.state.value.Value = paint.SpinValue
		spin.restore(s)
		return
	}
	if paint.Kind == "Button" && !paint.Availability {
		if c := mount.buttonCaptions[key]; c.text {
			s.err = c.setTabText(s, paint.Text)
			if s.err == nil {
				s.err = c.refreshNow(s)
			}
		} else {
			s.set(mount.nodes[key], "set_text", paint.Text)
		}
		return
	}
	if paint.Kind == "Label" {
		if label := mount.labels[key]; label != nil {
			if paint.Availability {
				label.disabled = paint.Disabled
				s.tabMouseFilter(label.frame, paint.Disabled)
			} else {
				if err := label.setDefaultFloor(paint.LabelDefaultSize); err != nil {
					s.err = err
					return
				}
				label.text = paint.Text
			}
			label.paint(s)
		} else if paint.Availability {
			s.tabMouseFilter(mount.nodes[key], paint.Disabled)
		} else {
			s.set(mount.nodes[key], "set_text", paint.Text)
		}
		return
	}
	if paint.Kind == "HSeparator" || paint.Kind == "VSeparator" {
		bar := mount.separators[key]
		bar.setSkin(s, paint.Disabled)
		return
	}
	if paint.Kind == "TitledPanel" || paint.Kind == "Panel" {
		panel := mount.panels[key]
		if paint.Availability {
			panel.title.Disabled = paint.Disabled
			s.tabMouseFilter(panel.frame, paint.Disabled)
		} else {
			panel.title.Text = paint.Text
		}
		panel.size, panel.dirty = [2]int{}, true
		s.tabPanelMargins(panel)
		return
	}
	if paint.Availability {
		node := mount.nodes[key]
		sourceButton := paint.Kind == "Button" || paint.Kind == "CheckBox" || paint.Kind == "RadioButton"
		if sourceButton && !paint.Disabled {
			before, ok := previous.frame.Dialog(key.Owner)
			if !ok || key.Index < 0 || key.Index >= len(before.Nodes) || before.Nodes[key.Index].Kind != paint.Kind {
				s.err = fmt.Errorf("missing previous %s availability source %d:%d", paint.Kind, key.Owner, key.Index)
				return
			}
			if !before.Nodes[key.Index].Disabled {

				s.set(node, "set_disabled", true)
				if s.err != nil {
					return
				}
				if s.w.buttonPointer.over == node {
					s.w.buttonPointer.over = nil
				}

				s.err = errors.Join(s.err, previous.inputError)
				if s.err != nil {
					return
				}
			}
		}
		s.tabAvailability(node, paint.Kind, paint.Disabled)
		if sourceButton {
			s.err = errors.Join(s.err, previous.inputError)
			if s.err != nil {
				return
			}
		}
		if paint.Kind == "Button" {
			s.err = mount.buttonCaptions[key].refreshNow(s)
		}
		if c := t.tabValues[key]; c != nil && c.toggle != nil {
			s.err = errors.Join(s.err, c.toggle.refreshCaption(s))
		}
		if c := t.tabValues[key]; c != nil && c.combo != nil && s.err == nil {
			s.err = c.combo.setDisabled(s, paint.Disabled)
		}
		return
	}
	if paint.Kind == "ActiveTab" {
		t.pages[key.Owner].presentPaint(s, key.Owner, paint, previous)
		return
	}
	if paint.Kind == "DialogVisibility" {
		root := t.tabRoots[key.Owner]
		if paint.HideBeforePresent {
			s.w.cancelTabButtons(previous, key.Owner, -1)
			s.set(root, "set_visible", false)
		}
		s.set(root, "set_visible", paint.Value != 0)
		s.err = errors.Join(s.err, previous.inputError)
		return
	}
	if paint.Kind == "Edit" {
		edit := t.tabEdits[key]
		if edit == nil {
			s.err = fmt.Errorf("missing retained edit %d:%d", key.Owner, key.Index)
			return
		}
		edit.presentDocument(s, paint.Text, paint.Source, paint.EditReplacement)
		return
	}
	value, source := paint.Value, paint.Source
	control := t.tabValues[key]
	if control == nil {
		s.err = fmt.Errorf("missing retained tab control %d:%d", key.Owner, key.Index)
		return
	}
	if control.reportIndex >= 0 {
		t.tabControls[control.reportIndex].value = value
	}
	if control.radio != nil {
		mappingChanged := control.choice != paint.RadioChoice
		control.choice = paint.RadioChoice
		if mappingChanged || control.radio.needsPaint(paint.RadioSelection, source) {
			s.paintRadio(control.radio, paint.RadioSelection)
			if s.err == nil {
				control.radio.shown = paint.RadioSelection
			}
		}
		return
	}
	if control.present(value, source) {
		if control.dropdown {
			s.set(control.node, "select", control.shown)
			if control.combo != nil {
				control.combo.present(s, control.shown)
			}
		} else if control.checkbox {
			s.set(control.node, "set_pressed_no_signal", value != 0)
			if control.toggle != nil {
				s.err = errors.Join(s.err, control.toggle.refreshCaption(s))
			}
		} else {
			s.set(control.node, "set_value_no_signal", float64(control.position(value)))
		}
	}
}

func (s *scene) tabAvailability(node nodeRef, kind string, disabled bool) {
	switch kind {
	case "Button", "CheckBox", "RadioButton", "DropDown":
		s.set(node, "set_disabled", disabled)
	case "Edit", "HSlider", "VSlider":
		s.set(node, "set_editable", !disabled)
	case "TabItem", "Panel", "TitledPanel", "ScrollPanel", "Label", "Image", "HSeparator", "VSeparator":

		s.tabMouseFilter(node, disabled)
		return
	default:
		s.err = fmt.Errorf("unsupported native Tab availability receiver %s", kind)
		return
	}

	mode := 0
	if disabled {
		mode = 1
	}
	s.set(node, "set_mouse_behavior_recursive", mode)
	s.set(node, "set_focus_behavior_recursive", mode)
}

func (s *scene) tabMouseFilter(node nodeRef, disabled bool) {
	const saved = "x5_enabled_mouse_filter"
	has := s.integer(node, "has_meta", saved) != 0
	if disabled && !has {
		s.set(node, "set_meta", saved, s.integer(node, "get_mouse_filter"))
		s.set(node, "set_mouse_filter", 2)
	} else if !disabled && has {
		s.set(node, "set_mouse_filter", s.integer(node, "get_meta", saved))
		s.set(node, "remove_meta", saved)
	}
}
