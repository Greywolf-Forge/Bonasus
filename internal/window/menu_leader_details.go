//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"image"
	"strings"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type leaderMenuDetails struct {
	preview     menuPreviewSurface
	name, help  nodeRef
	description *staticDocument
	table       gfc.Rect
	label       theme.Style
	styles      theme.RadioTableStyle
}

func (s *scene) leaderMenuDetails(parent nodeRef, bounds gfc.Rect, page ChoicePage) (*leaderMenuDetails, error) {
	menu := page.MenuPanel.theme
	white, err := menu.ButtonStyle("Panel_WhitePanel_Style")
	if err != nil {
		return nil, err
	}
	table, err := menu.ButtonStyle("Table_Empty_Style")
	if err != nil {
		return nil, err
	}
	art, err := menu.ButtonStyle("Button_Leader_Style")
	if err != nil {
		return nil, err
	}
	if white == nil || table == nil || art == nil {
		return nil, fmt.Errorf("civilization selector requires WhitePanel, Table_Empty and Button_Leader")
	}
	area, err := menuBoxClient(page.split.styles[1], bounds.Width, bounds.Height, [4]int{20, 20, 20, 20})
	if err != nil {
		return nil, err
	}
	section, err := menu.SectionHeading()
	if err != nil {
		return nil, err
	}
	h, err := s.menuHeading(parent, strings.ToUpper(page.Leaders.Title), section)
	if err != nil {
		return nil, err
	}
	var maxIcon int32
	for _, rows := range page.Leaders.Rows {
		for _, row := range rows {
			maxIcon = max(maxIcon, row.IconSize)
		}
	}
	geometry, err := art.AttachedButton()
	if err != nil {
		return nil, err
	}

	buttonSize, err := geometry.Preferred(image.Pt(int(maxIcon), int(maxIcon)))
	if err != nil {
		return nil, err
	}
	metrics, err := table.TableScrollMetrics()
	if err != nil {
		return nil, err
	}
	picker := area
	picker.Width = max(h.width, int32(buttonSize.X)+metrics.Scroll[0])
	picker.X += area.Width - picker.Width
	area.Width -= picker.Width + menu.HSpacing
	panel, err := s.selectorPanel(parent, *white, area)
	if err != nil {
		return nil, err
	}
	dy := int32(h.place(s, picker)) + menu.VSpacing
	picker.Y += dy
	picker.Height -= dy

	space, err := selectorBoxClient(*white, area.Width, area.Height)
	if err != nil {
		return nil, err
	}

	portrait := gfc.Rect{Width: 212, Height: 254, Y: space.Y, X: space.X + (space.Width-212)/2}
	preview, err := s.menuPreviewSurface(panel, menu, portrait, false)
	if err != nil {
		return nil, err
	}
	space.Y += 254 + menu.VSpacing
	space.Height -= 254 + menu.VSpacing
	out := &leaderMenuDetails{preview: preview, table: picker, styles: *page.radioTable}
	out.styles.Table, out.styles.Art = *table, *art
	heading, err := menu.LeaderHeading()
	if err != nil {
		return nil, err
	}
	font, err := s.w.titleFont(heading.Caption.Face)
	if err != nil {
		return nil, err
	}
	style, face, err := menu.MapDescription()
	if err != nil {
		return nil, err
	}
	preferred, err := s.menuDocumentHeight(style, face, 0)
	if err != nil {
		return nil, err
	}

	titleHeight := int32(font.metrics.Height())
	help := space
	help.Height = min(int32(preferred), space.Height-titleHeight-menu.VSpacing)
	if help.Height <= 0 {
		return nil, fmt.Errorf("leader description has no space in %v", space)
	}
	help.Y += space.Height - help.Height
	out.label = heading.Label
	out.name = s.titleLabel(panel, &font.face)
	s.titleColors(out.name, heading.Caption)
	s.place(out.name, gfc.Rect{X: space.X, Y: help.Y - titleHeight - menu.VSpacing, Width: space.Width, Height: titleHeight})
	out.description, err = s.newStaticDocument(panel, style, face, help, "")
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *scene) recordLabels(panel nodeRef, menu theme.MainStartTheme, space gfc.Rect, out *leaderMenuDetails) error {
	label, err := menu.StandardLabel()
	if err != nil {
		return err
	}
	out.label = label.Label
	for i, dst := range []*nodeRef{&out.name, &out.help} {
		style := label
		if i == 0 {
			style, err = menu.LeaderHeading()
		} else {
			style.Caption.Face, err = style.Label.NumericFont(3, "")
		}
		if err != nil {
			return err
		}
		font, err := s.w.titleFont(style.Caption.Face)
		if err != nil {
			return err
		}
		n := s.titleLabel(panel, &font.face)
		s.titleColors(n, style.Caption)
		r := space
		if i == 0 {
			r.Height = int32(font.metrics.Height()) + menu.VSpacing
		}
		s.place(n, r)
		if i == 1 {
			s.set(n, "set_autowrap_mode", 3)
		}
		space.Y += r.Height
		space.Height -= r.Height
		*dst = n
	}
	return s.err
}
