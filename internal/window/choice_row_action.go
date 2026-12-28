//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"image"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type ChoiceRowAction struct {
	Title, Image, Style string
	Enabled             func(int) bool
	Open                func(int) error
	Mapped              func([4]float32)
}

type rowActionPaint struct {
	style         theme.Style
	icon          cachedTexture
	geometry      theme.ButtonAttachment
	natural, size image.Point
}

func (s *scene) rowActionPaint(m *MainStart, action *ChoiceRowAction) (p rowActionPaint, err error) {
	if action.Enabled == nil || action.Open == nil {
		return p, fmt.Errorf("incomplete choice row action")
	}
	st, err := m.theme.ButtonStyle(action.Style)
	if err != nil {
		return p, err
	}
	if st == nil {
		return p, fmt.Errorf("missing row action style %s", action.Style)
	}
	p.style = *st
	p.geometry, err = st.AttachedButton()
	if err != nil {
		return p, err
	}
	p.icon, err = s.w.themeImage(theme.PanelLayer{Namespace: "Resource", Path: action.Image})
	if err != nil {
		return p, err
	}
	p.natural = image.Pt(int(p.icon.info.Width), int(p.icon.info.Height))
	p.size, err = p.geometry.Preferred(p.natural)
	return p, err
}

func (p *rowActionPaint) mount(s *scene, parent nodeRef, action *ChoiceRowAction, row int) (nodeRef, *buttonVisual, error) {
	button := s.add(parent, "Button")
	disabled := !action.Enabled(row)
	s.set(button, "set_disabled", disabled)
	s.set(button, "set_accessibility_name", action.Title)
	rect := gfc.Rect{Width: int32(p.size.X), Height: int32(p.size.Y)}
	s.place(button, rect)
	clip := s.add(button, "Control")
	s.set(clip, "set_clip_contents", true)
	s.set(clip, "set_mouse_filter", 2)
	body := s.add(clip, "NinePatchRect")
	s.set(body, "set_mouse_filter", 2)
	if s.err != nil {
		return nil, nil, s.err
	}
	err := s.w.panelPatch(body, p.icon, [4]int{0, 0, p.natural.X, p.natural.Y}, "")
	if err != nil {
		return nil, nil, err
	}
	if disabled {
		color, err := p.style.Color("GFC_Control_Button_Color_Image_Disable")
		if err != nil {
			return nil, nil, err
		}

		s.set(body, "set_self_modulate", rgba{1, 1, 1, float32(color[3]) / 255})
	}
	content := &attachedButtonContent{geometry: p.geometry, style: p.style, control: button, clip: clip, body: body, natural: p.natural}
	v := gfc.ScreenWidget{NamedStyle: p.style, Name: action.Title, Art: action.Image, Rect: rect, Disabled: disabled}
	var visual *buttonVisual
	err = s.mountFixedButtonSkin(button, 0, 0, v, &SceneReport{}, content, func(b *buttonVisual) { visual = b })
	return button, visual, err
}
