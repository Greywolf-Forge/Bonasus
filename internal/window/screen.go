//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
	"math"
	"runtime/cgo"
)

func (s *scene) place(n nodeRef, r gfc.Rect) {
	s.set(n, "set_position", vec2{float32(r.X), float32(r.Y)})
	s.set(n, "set_size", vec2{float32(r.Width), float32(r.Height)})
}

func deferHiddenLeaf(w gfc.ScreenWidget, focus string, hasChildren, attached, scroll bool) bool {

	if w.Kind == "MultilineText" && w.Hidden && !hasChildren && !attached {
		return true
	}
	if !w.Hidden || w.Name == "" || w.Name == focus || hasChildren || attached || scroll || w.AutoPlaced || w.EndTurnButton || w.EndTurnText {
		return false
	}
	switch w.Kind {
	case "Image", "ArtButton", "ArtCheck", "StackedBar":
		return true
	case "ActionText":

		if w.NamedStyle.Name != "" && !w.HelpLabel {
			label, err := w.NamedStyle.LabelButtonPaint()
			return err == nil && label
		}
	}
	return false
}

func (s *scene) prepareHiddenLeaf(v gfc.ScreenWidget, report *SceneReport) error {
	if v.Kind == "MultilineText" {
		_, _, err := s.staticEditQueries(0, v)
		return err
	}
	if v.Kind == "ActionText" {
		return s.prepareHiddenPoint(v)
	}
	attach := s.attachButtonArt
	if v.Kind == "Image" {
		attach = s.attachBitmap
	}
	resolve := func(art string) error {
		info, err := attach(nil, art)
		if err == nil {
			report.Textures = append(report.Textures, info)
		}
		return err
	}
	if v.Kind == "Image" {
		return resolve(v.Art)
	}
	if v.Kind == "StackedBar" {
		return nil
	}
	if v.Art != "" {
		if err := resolve(v.Art); err != nil {
			return err
		}
	}
	if v.NamedStyle.Name != "" {
		if _, _, err := s.prepareFixedButton(v, report); err != nil {
			return err
		}
	}
	if v.Kind == "ArtCheck" && v.HighlightArt != "" {
		return resolve(v.HighlightArt)
	}
	return nil
}

func (s *scene) drawArtButton(host nodeRef, owner, activation uint64, screenName string, index int, v gfc.ScreenWidget, entry *screenAttachment, report *SceneReport, signal cgo.Handle) (node nodeRef) {
	node = s.add(host, "Button")
	s.set(node, "set_flat", true)
	var texture nodeRef
	if v.Art != "" {
		texture = s.add(node, "TextureRect")
		s.set(texture, "set_mouse_filter", 2)
		s.set(texture, "set_expand_mode", 1)
		s.set(texture, "set_stretch_mode", 0)
		info, err := s.attachButtonArt(texture, v.Art)
		if err != nil {
			s.err = err
			return
		}
		if v.Kind == "ArtButton" && !v.AutoPlaced && !v.EndTurnButton && v.NamedStyle.Name != "" {
			m, err := v.NamedStyle.ButtonArtModulation(v.Disabled)
			if err != nil {
				s.err = fmt.Errorf("%s/%s image: %w", screenName, v.Name, err)
				return
			}
			if m != [4]byte{255, 255, 255, 255} {
				s.set(texture, "set_self_modulate", rgba{float32(m[0]) / 255, float32(m[1]) / 255, float32(m[2]) / 255, float32(m[3]) / 255})
			}
		}
		if s.paintFrame == nil {
			report.Textures = append(report.Textures, info)
		}
		if entry != nil {
			entry.content = texture
		} else {
			s.set(texture, "set_anchors_and_offsets_preset", 15)
		}
	}
	if entry != nil {
		entry.node = node
	} else if v.NamedStyle.Name != "" {
		if err := s.drawButtonSkin(node, owner, activation, v, report); err != nil {
			s.err = err
			return
		}
		if texture != nil {
			s.set(node, "move_child", texture, -1)
		}
	}
	if v.Kind == "ArtCheck" {
		s.set(node, "set_toggle_mode", true)
		s.set(node, "set_pressed_no_signal", v.Checked)
		if v.HighlightArt != "" {
			highlight := s.add(node, "TextureRect")
			s.set(highlight, "set_mouse_filter", 2)
			s.set(highlight, "set_expand_mode", 1)
			s.set(highlight, "set_stretch_mode", 0)
			s.set(highlight, "set_anchors_and_offsets_preset", 15)
			info, err := s.attachButtonArt(highlight, v.HighlightArt)
			if err != nil {
				s.err = err
				return
			}
			if s.paintFrame == nil {
				report.Textures = append(report.Textures, info)
			}
			s.set(highlight, "set_visible", v.Checked)
			s.connectControl(node, "toggled", highlight, "set_visible")
			if s.tree.highlights == nil {
				s.tree.highlights = make(map[nodeRef]nodeRef)
			}
			s.tree.highlights[node] = highlight
		}
	}
	s.listen(node, owner, index, "Button", signal)
	return
}

func (s *scene) screenHoverTarget(node nodeRef, owner uint64, index int) {
	s.set(node, "set_mouse_filter", 1)
	if s.tree.hoverTargets == nil {
		s.tree.hoverTargets = make(map[nodeRef]*gfc.Input)
	}
	s.tree.hoverTargets[node] = &gfc.Input{Frame: s.tree.frame, Dialog: owner, Control: index}
}

func (s *scene) drawScreen(root nodeRef, scr gfc.Screen, report *SceneReport, signal cgo.Handle, help *[]*screenHelp) {

	top := s.add(root, "Control")
	s.set(top, "set_mouse_filter", 2)
	s.set(top, "set_focus_mode", 0)
	s.set(top, "set_clip_contents", false)
	s.place(top, gfc.Rect{Width: scr.Rect.Width, Height: scr.Rect.Height})
	report.Screens = append(report.Screens, scr.Name)
	if scr.Ship != nil && scr.Ship.Pose != nil {
		if err := s.launchPad(top, scr, report); err != nil {
			s.err = err
			return
		}
	}
	type box struct {
		node        nodeRef
		rect        gfc.Rect
		vertical    bool
		widget      gfc.ScreenWidget
		flow        *screenAttachmentBox
		scroll      bool
		extent      vec2
		titleHeight int
	}
	background := &box{node: top, rect: scr.Rect}
	parents := map[string]*box{"": background, "Background": background}
	planned, err := s.attachedPanelPlacements(scr)
	if err != nil {
		s.err = err
		return
	}
	slots := make(map[uint64]tableSlot)
	hasChildren := make(map[string]bool)
	for _, child := range scr.Widgets {
		hasChildren[child.Parent] = true
	}
	mounted := make([]nodeRef, len(scr.Widgets))
	rootCount := 0
	for index, v := range scr.Widgets {
		parent := parents[v.Parent]
		if parent == nil {
			s.err = fmt.Errorf("missing scene parent %q for %q", v.Parent, v.Name)
			return
		}
		slot, attached := slots[v.Allocation()]
		st := v.NamedStyle
		pendingTheme := st.Name != "" && !v.AutoPlaced && v.Kind != "Panel" && v.Kind != "ScrollPanel" && v.Kind != "ArtButton" && v.Kind != "ArtCheck" && v.Kind != "PullDown" && v.Kind != "Edit" && v.Kind != "StackedBar" && v.Kind != "MultilineText" && v.Kind != "MultiList" && v.Kind != "Table" && v.Kind != "TextList" && !(v.Kind == "Button" && v.Text == "" && v.Art == "")
		pendingCaption := pendingTheme && (v.Kind == "Button" || v.Kind == "ActionText")
		if pendingTheme && !pendingCaption && !v.EndTurnText && !(pointLabel(v) && !attached && passivePointLabel(v)) {
			report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s/%s (theme %s at %s/%s:%d)", scr.Name, v.Name, st.Name, st.Layer, st.File, st.Line))
		}
		var sourceCaption *attachedButtonContent
		r := v.Rect
		if attached {
			parent = &box{node: slot.node, rect: slot.rect}
			r = slot.rect
			v.Rect = r
		}

		if !attached && parent.flow == nil && (v.AutoPlaced || parent.widget.Kind == "Panel") {
			parent.flow = s.attachmentBox(parent.node, scr.Handle(), parent.widget, parent.titleHeight)
			if s.err != nil {
				return
			}
			if parent.widget.Kind == "Panel" {
				parent.node, parent.rect = parent.flow.node, parent.flow.client
			}
		}
		if deferHiddenLeaf(v, scr.Focus, hasChildren[v.Name], attached, parent.scroll) {
			if s.err = s.prepareHiddenLeaf(v, report); s.err != nil {
				return
			}
			report.DeferredWidgets++
			report.Widgets++
			continue
		}
		var entry screenAttachment
		if v.AutoPlaced && !attached {
			if p, ok := planned[v.Allocation()]; ok {
				entry = p.entry
				if parent.widget.Scroll && parent.widget.NamedStyle.Name != "" {
					parent.flow.bar, s.err = parent.widget.NamedStyle.ScrollPanelBarExtent()
					if s.err != nil {
						return
					}
				}
				if v.Kind == "Panel" || v.Kind == "MultilineText" || v.Kind == "MultiList" || v.Kind == "PullDown" || v.Kind == "Table" || v.Kind == "Slider" {
					r = p.rect
					v.Rect = r
				}
			}
			if _, ready := planned[v.Allocation()]; !ready && (v.Kind == "ActionText" || v.Kind == "Button" || v.Kind == "ArtCheck" || v.Kind == "Label" || v.Kind == "ArtButton") {
				entry, s.err = s.attachedLeaf(scr, v)
				if s.err != nil {
					return
				}
			}
		}
		titleHeight := -1
		var node, children, receiver, outer nodeRef
		passivePrivateScene := (v.Kind == "ModelGraphic" || v.Kind == "UnitPortrait" || v.Kind == "Leaderhead") && v.UsesSDKPrivateScene()
		switch v.Kind {
		case "LiveMinimap", "ReplayMap":
			v.Hidden = v.Hidden || scr.Minimap.Hidden
			if v.Hidden {
				node = s.add(parent.node, "Control")
			} else {
				node = s.addMinimap(parent.node, scr.Handle(), scr.Minimap)
				if s.err != nil {
					return
				}
			}
		case "Spacer":
			node = s.add(parent.flow.node, "Control")
			s.set(node, "set_mouse_filter", 2)
			entry.natural = [2]int{int(r.Width), int(r.Height)}
		case "Panel":
			host := parent.node
			if v.AutoPlaced && !attached {
				host = parent.flow.node
			}
			node, s.err = s.panel(host, v, report, &titleHeight, scr.Handle())
			if s.err != nil {
				return
			}
		case "StackedBar":
			node = s.add(parent.node, "Control")
			s.set(node, "set_mouse_filter", 2)
			if !v.Hidden {
				if err := s.mountStackedBar(node, gfc.PaintTarget{Owner: scr.Handle(), Index: index}, v); err != nil {
					s.err = err
					return
				}
			}
		case "PullDown":
			node = s.drawPullDown(parent.node, scr, index, v)
			receiver = node
			if s.err != nil {
				return
			}
		case "Slider":
			node = s.drawSlider(parent.node, scr, index, v, report)
			if s.err != nil {
				return
			}
		case "DrawControl":
			node = s.drawControl(parent.node, scr.Handle(), index, v)
			if s.err != nil {
				return
			}
		case "Graph":
			node, s.err = s.drawGraph(parent.node, gfc.PaintTarget{Owner: scr.Handle(), Index: index}, v, report)
			if s.err != nil {
				return
			}
		case "TextList":
			host := parent.node
			if v.AutoPlaced && !attached {
				host = parent.flow.node
				entry.expand = true
				entry.natural, s.err = s.textListPreferred(v, parent.flow.client.Width)
				if s.err != nil {
					return
				}
			}
			node = s.drawTextList(host, scr, index, v, report, signal)
		case "Table":
			node = s.drawTable(parent.node, scr, index, v, report, slots, signal)
		case "MultiList":
			host := parent.node
			if v.AutoPlaced && !attached {
				host = parent.flow.node
			}
			node = s.drawMultiList(host, scr.Handle(), index, v, signal)
		case "ScrollPanel":

			inset := v.ScrollFormMargin
			form := s.add(parent.node, "Control")
			outer = form
			s.set(form, "set_mouse_filter", 2)
			s.set(form, "set_position", vec2{float32(r.X), float32(r.Y)})
			s.set(form, "set_size", vec2{float32(r.Width), float32(int64(r.Height) + 30)})
			node = s.add(form, "ScrollContainer")
			s.set(node, "set_force_pass_scroll_events", false)
			width := max(0, int64(r.Width)-int64(inset[0])-int64(inset[2]))
			height := max(0, int64(r.Height)+30-int64(inset[1])-int64(inset[3]))
			if width > math.MaxInt32 || height > math.MaxInt32 || inset[0] > math.MaxInt32 || inset[1] > math.MaxInt32 {
				s.err = fmt.Errorf("unrepresentable scroll form geometry for %s", v.Name)
				return
			}
			r = gfc.Rect{X: int32(inset[0]), Y: int32(inset[1]), Width: int32(width), Height: int32(height)}
			children = s.add(node, "Control")
			if s.err = s.mountScreenScroll(node, children, scr.Handle(), v); s.err != nil {
				return
			}
		case "ArtButton", "ArtCheck":
			if v.AutoPlaced && !attached && v.Kind == "ArtCheck" {
				node, entry.button, s.err = s.drawAttachedButton(parent.flow.node, scr, index, v, entry.buttonNatural, report, signal)
				if s.err != nil {
					return
				}
				receiver = node
				break
			}
			host := parent.node
			if v.AutoPlaced && !attached {
				host = parent.flow.node
			}
			var automatic *screenAttachment
			if v.AutoPlaced && !attached {
				automatic = &entry
			}
			node = s.drawArtButton(host, scr.Handle(), scr.Activation(), scr.Name, index, v, automatic, report, signal)
			if s.err != nil {
				return
			}
			receiver = node
		case "Button":
			if v.ExitButton {
				query, err := s.attachedLeaf(scr, v)
				if err != nil {
					s.err = err
					return
				}
				r.Width, r.Height = int32(query.natural[0]), int32(query.natural[1])
			}
			host := parent.node
			if v.AutoPlaced && !attached {
				host = parent.flow.node
			}
			node = s.add(host, "Button")
			receiver = node
			if attached {
				s.set(node, "set_clip_text", true)
				s.set(node, "set_clip_contents", true)
			}
			s.set(node, "set_text", v.Text)
			if v.Art == "" && v.NamedStyle.Name != "" {
				if v.Text != "" || v.AutoPlaced {

					sourceCaption, s.err = s.screenButtonCaption(node, v)
					if s.err != nil {
						return
					}
					if sourceCaption == nil {
						if err := s.flowButton(node, node, v.NamedStyle, v.Name, nil); err != nil {
							s.err = err
							return
						}
					}
				} else if !v.Hidden {
					if err := s.drawButtonSkin(node, scr.Handle(), scr.Activation(), v, report); err != nil {
						s.err = err
						return
					}
				}
			}
			s.listen(node, scr.Handle(), index, v.Kind, signal)
		case "Edit":
			node = s.add(parent.node, "LineEdit")
			face, err := v.NamedStyle.EditFont()
			if err == nil {
				err = s.standardEdit(node, v.NamedStyle, face)
			}
			if err != nil {
				s.err = err
				return
			}
			s.bindScreenEdit(node, gfc.PaintTarget{Owner: scr.Handle(), Index: index}, v, signal)
			s.set(node, "set_editable", !v.Disabled)
			if v.Disabled {
				s.set(node, "set_focus_mode", 0)
			}
		case "MultilineText":
			host := parent.node
			if v.AutoPlaced && !attached {
				host = parent.flow.node
			}
			node, s.err = s.drawStaticEdit(host, scr, index, v)
			if s.err != nil {
				return
			}
		case "Label", "ActionText":
			if v.AutoPlaced && !attached && v.Kind == "ActionText" {
				node, entry.button, s.err = s.drawAttachedButton(parent.flow.node, scr, index, v, entry.buttonNatural, report, signal)
				if s.err != nil {
					return
				}
				receiver = node
				break
			}
			if v.Kind == "ActionText" && !v.AutoPlaced && !attached && st.Name != "" {
				labelButton, e := st.LabelButtonPaint()
				if e != nil {
					s.err = e
					return
				}
				if labelButton {
					key := gfc.PaintTarget{Owner: scr.Handle(), Index: index}
					leaf, rect, e := s.pointActionText(parent.node, key, v, r, signal)
					if e != nil {
						s.err = e
						return
					}
					node, receiver, r = leaf.stack, leaf.button, rect
					if s.tree.actionText == nil {
						s.tree.actionText = make(map[gfc.PaintTarget]actionTextLeaf)
					}
					s.tree.actionText[key] = leaf
					pendingCaption = false
					break
				}
			}
			if pointLabel(v) && !attached {
				node = s.add(parent.node, "Control")
				s.set(node, "set_mouse_filter", 2)
				s.set(node, "set_clip_contents", true)
				label := s.add(node, "RichTextLabel")
				r, s.err = s.pointLabelRect(label, v)
				if s.err != nil {
					return
				}

				if v.HasLabelHelp() {
					s.screenHoverTarget(node, scr.Handle(), index)
				}
				if v.HelpLabel {
					if s.err = s.mountStaticToolTip(top, node, v); s.err != nil {
						return
					}
				}
				s.rememberScreenLabel(scr.Handle(), index, label)
				break
			}
			var label nodeRef
			if v.Kind == "ActionText" {

				node = s.add(parent.node, "HBoxContainer")
				s.set(node, "set_mouse_filter", 2)
				align := 0
				if v.Justify&4 != 0 {
					align = 1
				} else if v.Justify&2 != 0 {
					align = 2
				}
				s.set(node, "set_alignment", align)
				stack := s.add(node, "MarginContainer")
				s.set(stack, "set_mouse_filter", 2)
				button := s.add(stack, "Button")
				receiver = button
				s.set(button, "set_flat", true)
				label = s.add(stack, "RichTextLabel")
				s.caption(button, label, v.Text, v.Justify)
				s.listen(button, scr.Handle(), index, "Button", signal)
				if s.tree.actionText == nil {
					s.tree.actionText = make(map[gfc.PaintTarget]actionTextLeaf)
				}
				s.tree.actionText[gfc.PaintTarget{Owner: scr.Handle(), Index: index}] = actionTextLeaf{stack: stack, button: button, label: label}
			} else {
				if v.AutoPlaced && !attached {
					node = s.add(parent.flow.node, "Control")
					s.set(node, "set_mouse_filter", 2)
					label = s.add(node, "RichTextLabel")
				} else {
					node = s.add(parent.node, "RichTextLabel")
					label = node
				}
				s.set(label, "set_use_bbcode", true)
				s.set(label, "set_scroll_active", false)
				s.set(label, "set_mouse_filter", 2)
				s.setScreenLabelCaption(label, v)
			}
			if v.Kind == "Label" {
				s.rememberScreenLabel(scr.Handle(), index, label)
			}
			if !attachedScreenLabel(v) {
				s.set(label, "add_theme_font_size_override", "normal_font_size", s.w.captionSize())
			}
			if v.EndTurnText {
				if err := s.mountEndMessage(label, v.NamedStyle); err != nil {
					s.err = err
					return
				}
			} else if v.Kind != "MultilineText" {
				s.set(label, "set_autowrap_mode", 0)
				s.set(label, "set_fit_content", true)
				switch {
				case v.AutoPlaced && !attached:
					entry.content = label
				case v.Justify&4 != 0:
					span := max(int32(0), min(r.X, parent.rect.Width-r.X))
					r.X -= span
					r.Width = 2 * span
				case v.Justify&2 != 0:
					r.Width = r.X
					r.X = 0
				default:
					r.Width = max(0, parent.rect.Width-r.X)
				}
			}
		case "Image":
			node = s.add(parent.node, "TextureRect")
			info, err := s.attachBitmap(node, v.Art)
			if err != nil {
				s.err = err
				return
			}
			report.Textures = append(report.Textures, info)
			s.set(node, "set_expand_mode", 1)
			s.set(node, "set_stretch_mode", 0)
		case "Flag":
			node, s.err = s.playerFlag(parent.node, scr, v, report)
			if s.err != nil {
				return
			}
			receiver = s.rectButton(node, scr.Handle(), index, signal)
		case "BinkMovie":
			node, s.err = s.videoControl(parent.node, top, scr, index, v)
			if s.err != nil {
				return
			}
			r = gfc.Rect{}
		case "ModelMovie":
			node, s.err = s.movie(parent.node, scr, v, report)
			if s.err != nil {
				return
			}
		case "PlotGraphic":
			node, s.err = s.plotGraphic(parent.node, scr, v, report)
			if s.err != nil {
				return
			}
			receiver = s.rectButton(node, scr.Handle(), index, signal)
		case "ModelGraphic":
			if passivePrivateScene {
				node, s.err = s.privateSceneDisplay(parent.node, scr, v)
			} else {
				node, s.err = s.privateModel(parent.node, scr, v, report)
			}
			if s.err != nil {
				return
			}
			if !passivePrivateScene {
				receiver = s.rectButton(node, scr.Handle(), index, signal)
			}
		case "UnitPortrait":
			if !passivePrivateScene && v.HasUnitPortraitInvocation() && v.MissingUnitArt() == "" {
				s.err = fmt.Errorf("ordinary UnitPortrait %s has no accepted SDK scene", v.Name)
				return
			}
			if passivePrivateScene {
				node, s.err = s.privateSceneDisplay(parent.node, scr, v)
			} else {
				node, s.err = s.unitPortrait(parent.node, scr, v, report)
			}
			if s.err != nil {
				return
			}
			if passivePrivateScene {
				receiver = s.modelControl(node, scr.Handle(), index, signal)
			} else {
				receiver = s.rectButton(node, scr.Handle(), index, signal)
			}
		case "Leaderhead":
			if !passivePrivateScene && v.Art != "" {
				var motion gfc.PortraitMotion
				if v.LeaderMotion != nil {
					motion = *v.LeaderMotion
					motion.Screen, motion.Allocation = scr.Handle(), v.Allocation()
				}
				node, s.err = s.renderPortrait(parent.node, r, v.Art, v.MovieBackground, motion)
				if s.err != nil {
					return
				}
				if node != nil {
					break
				}
			}
			if !passivePrivateScene {
				report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s/%s (leader %d, attitude %d)", scr.Name, v.Name, v.Subject, v.Attitude))
				continue
			}
			node, s.err = s.privateSceneDisplay(parent.node, scr, v)
			if s.err != nil {
				return
			}
		default:
			s.err = fmt.Errorf("unsupported authored scene widget %s", v.Kind)
			return
		}
		if pendingCaption && sourceCaption == nil {
			report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s/%s (theme %s at %s/%s:%d)", scr.Name, v.Name, st.Name, st.Layer, st.File, st.Line))
		}

		if v.HasAttachedAction() {
			receiver = s.rectButton(node, scr.Handle(), index, signal)
		}
		if parent == background && !attached {
			if outer == nil {
				outer = node
			}
			mounted[index] = outer
			rootCount++
		}
		if receiver != nil && v.Disabled {
			s.set(receiver, "set_disabled", true)
		}

		if v.Kind == "Panel" && v.HitTest == 2 {
			s.set(node, "set_mouse_filter", 0)
		}
		if v.HitTest == 3 || v.HitTest == 4 {
			s.set(node, "set_mouse_filter", 2)
			if receiver != nil && receiver != node {
				s.set(receiver, "set_mouse_filter", 2)
			}
		}
		if s.w.activity != nil && (v.Kind == "Table" || v.Kind == "TextList") {
			if s.tree.activityTargets == nil {
				s.tree.activityTargets = make(map[activityRef]nodeRef)
			}
			s.tree.activityTargets[activityRef{Screen: scr.Handle(), Allocation: v.Allocation()}] = node
		} else if !passivePrivateScene && v.Name != "" && v.Name == scr.Focus && (v.Edit == nil || !v.Disabled) {
			if receiver == nil {
				receiver = node
			}
			s.recordScreenFocus(root, top, receiver, scr, v)
		}
		if v.AutoPlaced && !attached {
			if !v.Hidden {
				entry.widget = v
				entry.node = node
				parent.flow.entries = append(parent.flow.entries, entry)
			}
		} else if attached {
			s.place(node, slot.rect)
			if s.err == nil {
				s.err = slot.view.bind(s, slot.position, node)
			}
		} else if v.Graph != nil {
			b := v.Graph.Bounds
			s.set(node, "set_position", vec2{b[0], b[1]})
			s.set(node, "set_size", vec2{b[2], b[3]})
		} else if v.Kind != "LiveMinimap" && v.Kind != "ReplayMap" {

			s.place(node, r)
		}
		if parent.scroll {
			parent.extent.X = max(parent.extent.X, float32(int64(r.X)+int64(r.Width)))
			parent.extent.Y = max(parent.extent.Y, float32(int64(r.Y)+int64(r.Height)))
		}
		if v.Hidden || v.Unplaced {
			s.set(node, "set_visible", false)
		}
		if s.err != nil {
			return
		}
		if v.Name != "" {
			if children == nil {
				children = node
			}
			b := &box{node: children, rect: r, widget: v, titleHeight: titleHeight, vertical: v.Vertical, scroll: v.Kind == "ScrollPanel", extent: vec2{float32(max(0, v.ViewMin[0])), float32(max(0, v.ViewMin[1]))}}
			if v.Kind == "Panel" && v.AutoPlaced {
				b.flow = s.attachmentBox(node, scr.Handle(), v, titleHeight)
				if s.err != nil {
					return
				}
				b.node, b.rect = b.flow.node, b.flow.client
			}
			parents[v.Name] = b
		}
		report.Widgets++
	}
	for _, p := range parents {
		if p.flow != nil {
			p.flow.layout(s, scr.Handle(), report, true)
			if s.err != nil {
				return
			}
		}
	}
	for _, v := range scr.Widgets {
		if !v.AutoPlaced || v.Kind != "MultilineText" || v.Hidden {
			continue
		}
		layout := &screenAttachmentReflow{screen: scr.Handle(), rects: make(map[uint64]gfc.Rect)}
		for _, p := range parents {
			if p.flow == nil {
				continue
			}
			layout.boxes = append(layout.boxes, p.flow)
			rects, _, e := p.flow.arrange()
			if e != nil {
				s.err = e
				return
			}
			for i, a := range p.flow.entries {
				layout.rects[a.widget.Allocation()] = rects[i]
			}
		}
		if s.tree.attachmentReflows == nil {
			s.tree.attachmentReflows = make(map[uint64]*screenAttachmentReflow)
		}
		s.tree.attachmentReflows[scr.Handle()] = layout
		break
	}
	if s.tree.screenLayers == nil {
		s.tree.screenLayers = make(map[uint64]screenLayer)
	}
	total := s.integer(top, "get_child_count")
	if rootCount != total {
		mounted = nil
	}
	s.tree.screenLayers[scr.Handle()] = screenLayer{content: top, id: uint64(s.integer(top, "get_instance_id")), lastAuthored: total - 1, mounted: mounted}
	if scr.Help.Configured {
		*help = append(*help, &screenHelp{owner: scr.Handle(), parent: top, area: scr.Help})
	}
	for _, parent := range parents {
		if parent.scroll {
			s.set(parent.node, "set_custom_minimum_size", parent.extent)
		}
	}
	s.verifyScreenFocus(scr.Handle())
}

func (s *scene) caption(button, label nodeRef, text string, align int32) {
	s.set(label, "set_mouse_filter", 2)
	s.set(label, "set_scroll_active", false)
	s.set(label, "set_use_bbcode", true)
	s.set(label, "set_fit_content", true)
	accessible := s.setCaption(label, text, align)
	s.set(button, "set_accessibility_name", accessible)
}

func (s *scene) rememberScreenLabel(owner uint64, index int, label nodeRef) {
	if s.tree.labels == nil {
		s.tree.labels = make(map[gfc.PaintTarget]nodeRef)
	}
	s.tree.labels[gfc.PaintTarget{Owner: owner, Index: index}] = label
}
