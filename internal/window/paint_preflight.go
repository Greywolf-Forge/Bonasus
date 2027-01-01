//go:build libgodot && linux && amd64 && cgo

package window

import "bonasusx5/internal/gfc"

type paintDecision uint8

const (
	paintNotApplicable paintDecision = iota
	paintRetained
	paintRebuild
)

func (t *DialogTree) preflightPaint(frame *gfc.Frame) (paintDecision, error) {
	s := scene{w: t.window, tree: t}
	valid := true
	class := func(node nodeRef, kind string) bool {
		return node != nil && s.err == nil && s.integer(node, "is_class", kind) != 0
	}
	applicable := frame.PaintSince(t.frame, func(owner uint64, area gfc.HelpArea) {
		if !valid || s.err != nil {
			return
		}
		for _, h := range t.help {
			if h != nil && h.owner == owner {
				valid = class(h.parent, "Control")
				if valid && h.panel != nil {
					valid = class(h.panel.box, "Control") && class(h.panel.label, "RichTextLabel")
				}
				return
			}
		}
		valid = false
	}, func(key gfc.PaintTarget, v gfc.ScreenWidget) {
		if !valid || s.err != nil {
			return
		}
		if key.Index < 0 {
			valid = false
			return
		}
		if slots, ok := t.slotOrders[key.Owner]; ok {
			if key.Index >= len(slots.physical) {
				valid = false
				return
			}
			physical := slots.physical[key.Index]
			if physical < 0 || physical >= len(slots.logical) || slots.logical[physical] != key.Index {
				valid = false
				return
			}
			key.Index = physical
		}
		switch {
		case v.Edit != nil:
			e := t.screenEdits[key]
			valid = e != nil && class(e.node, "LineEdit")
		case v.Graph != nil:
			valid = t.graphs[key].valid(&s, v.Graph, class)
		case v.Drawing != nil:
			canvas := t.drawings[key]
			valid = v.Kind == "DrawControl" && canvas != nil && canvas.native != nil && class(canvas.background, "TextureRect")
		case v.Kind == "Label":
			valid = class(t.labels[key], "RichTextLabel")
		case v.Kind == "ActionText":
			leaf, ok := t.actionText[key]
			valid = ok && class(leaf.stack, "MarginContainer") &&
				class(leaf.button, "Button") && class(leaf.label, "RichTextLabel")
		case v.Kind == "StackedBar":
			if v.Hidden {
				return
			}
			bar := t.bars[key]
			if bar == nil {
				valid = false
				return
			}
			if bar.width <= 0 || bar.height <= 0 {
				return
			}
			valid = v.Bar != nil && class(bar.root, "Control")
			for _, part := range bar.parts {
				if !valid || s.err != nil {
					return
				}
				switch part.material {
				case barFill:
					valid = class(part.node, "ColorRect")
				case barInner, barBorder:
					valid = class(part.node, "Control") && class(part.image, "Control")
				default:
					valid = false
				}
			}
		case v.Kind == "Panel":

		case v.EndTurnButton:

			for _, eye := range t.eyes {
				if eye.key == (controlKey{key.Owner, v.Allocation()}) {
					valid = class(eye.node, "Control")
					return
				}
			}
		default:
			valid = false
		}
	}, func(key gfc.PaintTarget, paint gfc.TabPaint) {
		if !valid || s.err != nil {
			return
		}
		if layout := paint.BoxLayout; layout != nil {
			valid = t.tabMount.validLayoutBox(&s, key, *layout, class)
			if valid {
				_, _, s.err = layout.Gap()
				if s.err == nil {
					_, s.err = layout.OuterMargin()
				}
				if s.err == nil && len(t.tabMount.layoutBoxes[key].plainSpacers) != 0 {
					_, s.err = layout.Style.BoxSpacing(layout.Horizontal)
				}
			}
			return
		}
		if paint.Kind == "BrushChoice" {
			valid = t.tabMount != nil
			if valid {
				c := t.tabMount.brushChoices[key]
				valid = class(c.button(&s, paint.Brush), "Button") && class(c.glow.paint.root, "Control")
			}
			return
		}
		if paint.Kind == "SliderWidth" {
			c := t.tabValues[key]
			valid = c != nil && !c.checkbox && class(c.node, "Slider") && class(c.allocation, "Control") && s.borrowedNode(c.node, "get_parent") == c.allocation && c.slider != nil && c.slider.control == c && c.slider.valid(&s, class)
			return
		}
		if paint.Kind == "Spinner" {
			valid = t.tabMount != nil && t.tabMount.validSpinner(key, class)
			return
		}
		if paint.Kind == "Button" {
			valid = t.validButtonCaption(&s, key, class)
			if valid && !paint.Availability {
				if c := t.tabMount.buttonCaptions[key]; c.text {
					s.err = t.window.validateOrdinaryButtonCaption(c.style, paint.Text)
				}
			}
			return
		}
		if paint.Kind == "Label" {
			valid = t.tabMount != nil && (t.tabMount.validLabel(key, class) || class(t.tabMount.nodes[key], "Label"))
			return
		}
		if paint.Kind == "HSeparator" || paint.Kind == "VSeparator" {
			if t.tabMount != nil {
				bar := t.tabMount.separators[key]
				valid = bar != nil && bar.frame == t.tabMount.nodes[key] && bar.separator != nil && class(bar.frame, "Control")
			}
			return
		}
		if paint.Kind == "TitledPanel" || paint.Kind == "Panel" {
			valid = t.tabMount != nil && t.tabMount.validPanel(key, class)
			return
		}
		if paint.Availability {
			valid = t.tabMount != nil && class(t.tabMount.nodes[key], widgetClass[paint.Kind])
			if valid && (paint.Kind == "CheckBox" || paint.Kind == "RadioButton") {
				valid = t.validTabToggle(&s, key, t.tabValues[key], class)
			}
			if valid && (paint.Kind == "HSlider" || paint.Kind == "VSlider") {
				c := t.tabValues[key]
				valid = c != nil && c.slider != nil && c.slider.valid(&s, class)
			}
			if valid && paint.Kind == "DropDown" {
				valid = t.validTabCombo(&s, key, t.tabValues[key], class)
			}
			return
		}
		if paint.Kind == "ActiveTab" {
			p := t.pages[key.Owner]
			valid = p != nil && class(p.node, "TabContainer")
			if valid && paint.HideBeforePresent {
				index := s.integer(p.node, "get_current_tab")
				valid = index >= -1 && index < len(p.slots)
				if valid && index >= 0 {
					page := s.borrowedNode(p.node, "get_current_tab_control")
					valid = class(page, "Control")
					if valid {
						s.integer(page, "is_blocking_signals")
					}
				}
			}
			return
		}
		if paint.Kind == "DialogVisibility" {
			valid = class(t.tabRoots[key.Owner], "Control")
			return
		}
		if paint.Kind == "Edit" || paint.Kind == "EditInputPolicy" {
			edit := t.tabEdits[key]
			valid = edit != nil && class(edit.node, "LineEdit")
			return
		}
		control := t.tabValues[key]
		if control == nil || control.reportIndex < -1 || control.reportIndex >= len(t.tabControls) {
			valid = false
			return
		}
		switch paint.Kind {
		case "DropDown":
			valid = control.dropdown && t.validTabCombo(&s, key, control, class)
		case "CheckBox":
			valid = control.checkbox && control.radio == nil
		case "RadioButton":
			valid = control.checkbox && control.radio != nil
		case "HSlider", "VSlider":
			valid = !control.checkbox && control.radio == nil && control.vertical == (paint.Kind == "VSlider") && control.slider != nil && control.slider.control == control && control.slider.valid(&s, class)
		default:
			valid = false
		}
		if !valid {
			return
		}
		valid = class(control.node, widgetClass[paint.Kind])
		if valid && control.checkbox {
			valid = t.validTabToggle(&s, key, control, class)
		}
		if valid && control.radio != nil {
			memberFound := false
			for _, member := range control.radio.members {
				if member == nil || member.radio != control.radio || !member.checkbox || !class(member.node, "CheckBox") || !t.validTabToggle(&s, member.key, member, class) {
					valid = false
					return
				}
				memberFound = memberFound || member == control
			}
			valid = memberFound
		}
	})
	if key, requested := frame.TabFocusSince(t.frame); applicable && valid && requested {
		kind := frame.TabControlKind(key)
		valid = t.tabMount != nil && class(t.tabMount.nodes[key], widgetClass[kind])
		if valid && kind == "Edit" {
			edit := t.tabEdits[key]
			valid = edit != nil && edit.node == t.tabMount.nodes[key]
		}
	}
	if applicable && valid {
		valid = t.tabMount.validSourceScrolls(&s, frame, class)
	}
	if s.err != nil {
		return paintNotApplicable, s.err
	}
	if !applicable {
		return paintNotApplicable, nil
	}
	if !valid {
		return paintRebuild, nil
	}
	return paintRetained, nil
}
