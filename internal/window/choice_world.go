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

type WorldChoice struct {
	MapScript string
	Titles    [3]string
	Values    [3][]string
	Enabled   [3]bool
	Selected  [3]int32
	Mapped    func(WorldChoiceBounds)
}

type WorldChoiceBounds struct {
	MapScript                          string
	MapScriptBounds                    [4]float32
	Titles                             [3]string
	Slider, Back, Accept               [4]float32
	Climate, Sea                       [][4]float32
	Selected                           [3]int32
	SliderHit, SliderGrip, SliderInput [4]float32
	SliderID, SliderPaintID            uint64
	SliderLength, SliderPixel          int32
	SliderItems                        []WorldSliderItemBounds
}

type WorldSliderItemBounds struct {
	Location int32
	Tick     bool
	Text     string
	Bounds   [4]float32
}

func (s *scene) worldChoice(root nodeRef, page ChoicePage, listen func(nodeRef, string, func()), bindings *[]cgo.Handle, live func() bool, done func(bool)) (func(), error) {
	group, menu := page.World, page.MenuFooter
	if menu == nil {
		return nil, fmt.Errorf("world setup requires the menu theme")
	}
	for i, values := range group.Values {
		id := group.Selected[i]
		if len(values) < 2 || id < -1 || int64(id)+1 >= int64(len(values)) {
			return nil, fmt.Errorf("invalid world setup selection %d in %q", id, group.Titles[i])
		}
	}
	st, err := menu.theme.WorldMenu()
	if err != nil {
		return nil, err
	}
	frameStyle, err := menu.theme.MapSelectorPanel()
	if err != nil {
		return nil, err
	}
	if frameStyle == nil {
		return nil, fmt.Errorf("world setup requires Panel_Main_Style")
	}
	frame := s.w.setupPanel(0, 0)
	s.set(root, "set_anchors_and_offsets_preset", 15)
	panel, err := s.selectorPanel(root, *frameStyle, gfc.Rect{Width: frame.Width, Height: frame.Height})
	if err != nil {
		return nil, err
	}
	heading, err := s.menuHeading(panel, strings.ToUpper(page.Title), st.MenuHeading)
	if err != nil {
		return nil, err
	}
	left, top := st.Margin[0]+st.RowMargin[0], st.Margin[1]+st.RowMargin[1]
	width := int(frame.Width) - left - st.Margin[2] - st.RowMargin[2]
	height := heading.place(s, gfc.Rect{X: int32(left), Y: int32(top), Width: int32(width), Height: frame.Height})
	top += height + st.RowMargin[3] + st.RowMargin[1]
	bottom := int(frame.Height) - st.Margin[3] - st.RowMargin[3]
	gap, err := frameStyle.BoxSpacing(true)
	if err != nil {
		return nil, err
	}
	if width <= gap || bottom <= top {
		return nil, fmt.Errorf("world setup theme has no client space")
	}

	takeHeading := func(parent nodeRef, area *gfc.Rect, text string, style theme.MenuHeading) (nodeRef, error) {
		h, err := s.menuHeading(parent, strings.ToUpper(text), style)
		if err != nil {
			return nil, err
		}
		height := int32(h.place(s, *area)) + menu.theme.VSpacing
		if height > area.Height {
			return nil, fmt.Errorf("world setup heading %q exceeds its client", text)
		}
		area.Y += height
		area.Height -= height
		return h.label, s.err
	}
	var sectionTitles [3]nodeRef

	provisional := gfc.Rect{Width: int32(width), Height: int32(bottom - top)}
	box, err := s.selectorPanel(panel, st.World, provisional)
	if err != nil {
		return nil, err
	}
	tan, err := s.selectorPanel(box, st.Details, provisional)
	if err != nil {
		return nil, err
	}
	report := true
	world := group.Selected[0]
	slider := s.add(tan, "HSlider")
	s.set(slider, "set_accessibility_name", group.Titles[0])
	s.set(slider, "set_min", 0.0)
	s.set(slider, "set_max", float64(len(group.Values[0])-1))
	s.set(slider, "set_step", 1.0)
	s.set(slider, "set_editable", group.Enabled[0])
	s.set(slider, "set_value", float64(world+1))
	owner, err := s.choiceSliderOwner(root, live)
	if err != nil {
		return nil, err
	}
	control := &tabValueControl{node: slider, allocation: slider,
		minimum: 0, maximum: int32(len(group.Values[0]) - 1), shown: world + 1, sent: world + 1}
	sliderSkin := s.mountAttachedSliderSkin(control, gfc.Node{NamedStyle: st.Slider, Value: world + 1}, owner)
	if sliderSkin == nil {
		return nil, s.err
	}
	control.slider = sliderSkin

	content := []attachedSliderItemContent{{
		Definition: gfc.SliderItem{Location: 1, Level: 0, Repeat: true}, Tick: true, Minor: true,
	}}
	for index, text := range group.Values[0] {
		content = append(content, attachedSliderItemContent{
			Definition: gfc.SliderItem{Location: int32(index), Level: 3}, Text: text,
		})
	}
	if err := sliderSkin.mountItems(s, content); err != nil {
		return nil, err
	}
	if !s.checkNativeGuard() {
		return nil, s.err
	}
	pointer := cgo.NewHandle(sliderSkin)
	*bindings = append(*bindings, pointer)
	s.bindAttachedSliderPointer(sliderSkin, pointer)
	if !s.checkNativeGuard() {
		return nil, s.err
	}
	change := cgo.NewHandle(func(pos int32) {
		if !live() {
			return
		}
		if pos < 0 || int64(pos) >= int64(len(group.Values[0])) {
			s.err = fmt.Errorf("world slider position %d outside active catalog", pos)
			return
		}
		if pos-1 != world && s.err == nil {
			if s.err = menu.sound("AS2D_IF_SELECT"); s.err != nil {
				return
			}
		}
		control.shown, control.sent = pos, pos
		sliderSkin.valueChanged(pos)
		world = pos - 1
		report = true
	})
	*bindings = append(*bindings, change)
	s.retainSignalEmitter(slider)
	s.listen(slider, 0, 0, "HSlider", change)
	s.set(slider, "grab_focus")
	preferred, err := sliderSkin.preferredBox()
	if err != nil {
		return nil, err
	}
	outerPad, err := menuBoxInsets(st.World, [4]int{-1, -1, -1, -1})
	if err != nil {
		return nil, err
	}
	innerPad, err := menuBoxInsets(st.Details, [4]int{20, -1, 20, -1})
	if err != nil {
		return nil, err
	}
	sliderHeight := preferred.Height + int32(outerPad[1]+outerPad[3]+innerPad[1]+innerPad[3])
	sliderPanel := gfc.Rect{X: int32(left), Y: int32(bottom) - sliderHeight, Width: int32(width), Height: sliderHeight}
	s.place(box, sliderPanel)
	right, err := selectorBoxClient(st.World, sliderPanel.Width, sliderPanel.Height)
	if err != nil {
		return nil, err
	}
	s.place(tan, right)
	inner, err := menuBoxClient(st.Details, right.Width, right.Height, [4]int{20, -1, 20, -1})
	if err != nil {
		return nil, err
	}

	previewPad, err := menuBoxInsets(st.RightColumn, [4]int{-1, -1, -1, -1})
	if err != nil {
		return nil, err
	}
	upperHeight := sliderPanel.Y - int32(top)
	globeWidth, globeHeight := s.w.worldPreviewSize()
	previewWidth := globeWidth + int32(previewPad[0]+previewPad[2])
	if upperHeight <= 0 || previewWidth >= int32(width-gap) {
		return nil, fmt.Errorf("world preview exceeds menu client")
	}
	climateRect := gfc.Rect{X: int32(left), Y: int32(top), Width: int32(width-gap) - previewWidth, Height: upperHeight}
	climatePanel, err := s.selectorPanel(panel, st.ClimateSea, climateRect)
	if err != nil {
		return nil, err
	}
	leftArea, err := selectorBoxClient(st.ClimateSea, climateRect.Width, climateRect.Height)
	if err != nil {
		return nil, err
	}
	sizeTitle, err := s.menuHeading(climatePanel, strings.ToUpper(group.Titles[0]), st.SectionTitle)
	if err != nil {
		return nil, err
	}
	titleArea := leftArea
	titleArea.Y += titleArea.Height - sizeTitle.height
	sectionTitles[0] = sizeTitle.label
	sizeTitle.place(s, titleArea)
	leftArea.Height -= sizeTitle.height + menu.theme.VSpacing
	fields, err := gfc.AllocateBoxAxis([]gfc.BoxMeasure{{Expand: true, Maximum: math.MaxInt32}, {Expand: true, Maximum: math.MaxInt32}}, leftArea.Width-int32(gap))
	if err != nil {
		return nil, err
	}
	previewRect := gfc.Rect{X: climateRect.X + climateRect.Width + int32(gap), Y: int32(top), Width: previewWidth, Height: upperHeight - menu.theme.VSpacing}
	previewPanel, err := s.selectorPanel(panel, st.RightColumn, previewRect)
	if err != nil {
		return nil, err
	}
	previewArea, err := selectorBoxClient(st.RightColumn, previewRect.Width, previewRect.Height)
	if err != nil {
		return nil, err
	}
	name, err := s.menuHeading(previewPanel, strings.ToUpper(group.MapScript), st.MapName)
	if err != nil {
		return nil, err
	}
	view := gfc.Rect{Width: min(previewArea.Width, globeWidth), Height: min(previewArea.Height-name.height-menu.theme.VSpacing, globeHeight)}
	view.X = previewArea.X + (previewArea.Width-view.Width)/2
	view.Y = previewArea.Y + (previewArea.Height-name.height-menu.theme.VSpacing-view.Height)/2
	preview, err := s.menuPreviewSurface(previewPanel, menu.theme, view, true)
	if err != nil {
		return nil, err
	}
	previewArea.Y += previewArea.Height - name.height
	name.place(s, previewArea)
	mapName := name.label
	var radios [2]menuRadioGroup
	scrollStyle, err := menu.theme.ButtonStyle("GFC_Control_StandardScrollPanel_Style")
	if err != nil {
		return nil, err
	}
	if scrollStyle == nil {
		return nil, fmt.Errorf("world setup requires ScrollPanel")
	}
	var skins []*tabToggleSkin
	for i := range radios {
		field := i + 1
		rect := leftArea
		rect.Width = fields[i]
		leftArea.X += rect.Width + int32(gap)
		sectionTitles[field], err = takeHeading(climatePanel, &rect, group.Titles[field], st.SectionTitle)
		if err != nil {
			return nil, err
		}
		box, err := s.selectorPanel(climatePanel, st.RadioPanel, rect)
		if err != nil {
			return nil, err
		}
		client, err := selectorBoxClient(st.RadioPanel, rect.Width, rect.Height)
		if err != nil {
			return nil, err
		}
		scroll := s.add(box, "ScrollContainer")
		s.place(scroll, client)
		s.set(scroll, "set_horizontal_scroll_mode", 0)
		s.set(scroll, "set_focus_mode", 0)
		rows := s.add(scroll, "VBoxContainer")
		if err := s.addMenuScroll(scroll, rows, *scrollStyle); err != nil {
			return nil, err
		}
		s.set(rows, "add_theme_constant_override", "separation", menu.theme.VSpacing)
		for j, txt := range group.Values[field] {
			n := s.add(rows, "CheckBox")
			s.set(n, "set_disabled", !group.Enabled[field])
			skin, err := s.menuRadio(menu, n, &radios[i], int(group.Selected[field])+1 == j, txt, st.Radio, listen)
			if err != nil {
				return nil, err
			}
			listen(n, "pressed", func() {
				report = true
				for _, skin := range skins {
					skin.dirty = true
				}
			})
			skins = append(skins, skin)
		}
	}
	placeSlider := func() error {
		preferred, err := sliderSkin.preferredBox()
		if err != nil {
			return err
		}
		minimum := sliderSkin.model.MinimumBox()
		query := func(q gfc.BoxSizeQuery) ([2]int32, error) {
			switch q {
			case gfc.BoxMinimum:
				return [2]int32{int32(minimum[0]), int32(minimum[1])}, nil
			case gfc.BoxPreferred:
				return [2]int32{preferred.Width, preferred.Height}, nil
			default:
				return [2]int32{}, fmt.Errorf("unexpected world Slider query %d", q)
			}
		}

		placed, err := gfc.PlaceLayoutSize(0x00880034, query, inner)
		if err != nil {
			return err
		}
		s.place(slider, placed)
		return s.err
	}
	if err := placeSlider(); err != nil {
		return nil, err
	}
	values := func() [3]int32 {
		out := [3]int32{world, 0, 0}
		for i := range radios {
			choice := radios[i].read(s)
			if choice.Selected < 0 {
				s.err = fmt.Errorf("world setup has no selection for %s", group.Titles[i+1])
				break
			}
			out[i+1] = choice.Selected - 1
		}
		return out
	}
	var bounds MainStartBounds
	footer := menu.present(s, root, ChoicePage{Back: page.Back, footerFocus: func(nodes []nodeRef) {

		order := []nodeRef{nodes[0]}
		for i, groupRadios := range radios {
			if group.Enabled[i+1] {
				order = append(order, groupRadios.nodes...)
			}
		}
		if group.Enabled[0] {
			order = append(order, slider)
		}
		s.menuFocusOrder(append(order, nodes[1:]...))
	}, Mapped: func(b MainStartBounds) { bounds = b; report = true }}, &menuConfirmation{page.Accept, true}, listen, func(i int) {
		if i < 0 {
			done(false)
			return
		}
		selected := values()
		if s.err == nil {
			group.Selected = selected
			done(true)
		}
	})
	resize := true
	listen(slider, "item_rect_changed", func() { report = true })
	listen(root, "resized", func() { resize = true; report = true })
	win := s.borrowedNode(root, "get_window")
	return func() {
		if resize {
			size := s.observedRect(root)
			s.place(panel, s.w.setupPanel(int32(size[2]), int32(size[3])))
			resize = false
		}
		footer()
		if page.Picker != nil && s.err == nil {
			v := values()
			if s.err != nil {
				return
			}
			if s.err = preview.world(s, page.Picker, group.MapScript, v); s.err != nil {
				return
			}
		}
		if err := s.refreshMenuScrolls(); err != nil {
			s.err = err
			return
		}
		if err := sliderSkin.refresh(s); err != nil {
			s.err = err
			return
		}
		if err := paintMenuToggles(s, win, skins); err != nil {
			s.err = err
			return
		}
		if (report && group.Mapped != nil || page.Ready != nil) && bounds.Accept[2] > 0 {

			if s.observedRect(slider)[2] < float32(inner.Width) {
				return
			}
			for _, group := range radios {
				if len(group.nodes) > 1 && s.observedRect(group.nodes[len(group.nodes)-1])[1] <= s.observedRect(group.nodes[0])[1] {
					return
				}
			}
			if group.Mapped != nil {
				b := WorldChoiceBounds{Slider: s.observedRect(slider), Back: bounds.Back, Accept: bounds.Accept, Selected: values()}
				b.SliderHit, b.SliderGrip, b.SliderInput = s.observedRect(sliderSkin.hit), s.observedRect(sliderSkin.grip), s.observedRect(sliderSkin.input)
				b.SliderID, b.SliderPaintID = uint64(s.integer(slider, "get_instance_id")), uint64(s.integer(sliderSkin.root, "get_instance_id"))
				b.SliderLength, b.SliderPixel = sliderSkin.model.Length, sliderSkin.raw
				for index, art := range sliderSkin.items.art {
					item := WorldSliderItemBounds{Location: art.location, Tick: art.tick}
					if art.tick {
						item.Bounds = s.observedRect(art.skin.active)
					} else {
						item.Text = sliderSkin.items.content[sliderSkin.items.layout.Items[index].Item].Text
						item.Bounds = s.observedRect(art.caption.text)
					}
					b.SliderItems = append(b.SliderItems, item)
				}
				b.MapScript = s.text(mapName)
				b.MapScriptBounds = s.observedRect(mapName)
				for i, n := range sectionTitles {
					b.Titles[i] = s.text(n)
				}
				for i, nodes := range radios {
					for _, n := range nodes.nodes {
						rc := s.observedRect(n)
						if i == 0 {
							b.Climate = append(b.Climate, rc)
						} else {
							b.Sea = append(b.Sea, rc)
						}
					}
				}
				group.Mapped(b)
			}
			if page.Ready != nil {
				page.Ready()
				page.Ready = nil
			}
			report = false
		}
	}, s.err
}
