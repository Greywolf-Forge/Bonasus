// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"math"
	"slices"
)

type TitledWindowPaint struct {
	barStyle                 Style
	maximizeRole             string
	Inner, Frame, Bar        []PanelLayer
	Label, Close, MaxRestore Style
	Font                     FontFace
	BarHeight                int
	BarMargin, FrameMargin   [4]int
}

func (s Style) TitledWindowPaint(maximized bool) (out TitledWindowPaint, err error) {
	if s.registry == nil {
		return out, fmt.Errorf("window %q has no active theme", s.Name)
	}
	mode, action := "Normal", "MaximizeButton"
	if maximized {
		mode, action = "Maximized", "MaximizeRestoreButton"
	}
	const provider = "GFC_CtrlTheme_Bitmap_Control_Window_StyleId_"
	bar, err := s.reference(provider + "TitleBar_" + mode)
	if err != nil {
		return out, err
	}
	frame, err := s.reference(provider + "InFrameBorder_" + mode)
	if err != nil {
		return out, err
	}
	flag, exists, err := frame.registry.find(frame.Name, "GFC_Control_Renderer_Control")
	if err != nil {
		return out, err
	}
	if !exists {
		return out, fmt.Errorf("border %s has no renderer", frame.Name)
	}
	switch flag.name {
	case "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlEmpty":
	case "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlStandard":
		out.Frame, err = frame.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Border_Skin_Full_Default")
		if err != nil {
			return out, err
		}
	default:
		return out, fmt.Errorf("unsupported window border renderer %s", flag.name)
	}
	out.Inner, err = s.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Window_Skin_Inner_Default")
	if err != nil {
		return out, err
	}
	out.Bar, err = bar.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_TitleBar_Skin_Full_Default")
	if err != nil {
		return out, err
	}
	out.Font, err = bar.registry.fontFace(bar.Name, "GFC_Control_TitleBar_Font_Text")
	if err != nil {
		return out, err
	}
	for _, item := range []struct {
		role string
		dest *Style
	}{
		{"Text", &out.Label}, {"CloseButton", &out.Close}, {action, &out.MaxRestore},
	} {
		*item.dest, err = bar.reference("GFC_Control_TitleBar_StyleId_" + item.role)
		if err != nil {
			return out, err
		}
	}
	v, err := bar.registry.resolve(bar.Name, "GFC_Control_TitleBar_Size_BarThickness")
	if err != nil {
		return out, err
	}
	out.barStyle, out.maximizeRole = bar, action
	out.BarHeight, err = integer(v)
	if err != nil || out.BarHeight <= 0 || out.BarHeight > math.MaxInt32 {
		return out, fmt.Errorf("invalid title thickness in %s", bar.Name)
	}
	for _, item := range []struct {
		style    Style
		property string
		dest     *[4]int
	}{
		{bar, "GFC_Control_TitleBar_Size_Margin", &out.BarMargin},
		{frame, "GFC_Control_Border_Size_Margin", &out.FrameMargin},
	} {
		raw, e := item.style.registry.resolve(item.style.Name, item.property)
		if e != nil {
			return out, e
		}
		*item.dest, e = margin(raw)
		if e != nil {
			return out, e
		}
	}
	return out, nil
}

type ChooserTitleMetrics struct {
	ImageSpacing, LabelSpacing, ActionSpacing, ActionWidth, CloseWidth int32
}

func (p TitledWindowPaint) ChooserTitleMetrics() (ChooserTitleMetrics, error) {
	return p.titleMetrics([]string{"Image", "Label", p.maximizeRole, "CloseButton"})
}

func (p TitledWindowPaint) DialogCloseMetrics() (ChooserTitleMetrics, error) {
	return p.titleMetrics([]string{"Label", "CloseButton"})
}

func (s Style) collapsedTitle(p *TitledWindowPaint) error {
	const provider = "GFC_CtrlTheme_Bitmap_Control_Window_StyleId_"
	border, err := s.reference(provider + "InFrameBorder_Collapsed")
	if err != nil {
		return err
	}
	flag, ok, err := border.registry.find(border.Name, "GFC_Control_Renderer_Control")
	if err != nil {
		return err
	}
	if !ok || flag.name != "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlEmpty" {
		return fmt.Errorf("collapsed window %s keeps a frame", s.Name)
	}
	bar, err := s.reference(provider + "TitleBar_Collapsed")
	if err != nil {
		return err
	}
	p.barStyle = bar
	p.Bar, err = bar.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_TitleBar_Skin_Full_Default")
	return err
}

func (s Style) DialogCollapsePaint(collapsed bool) (p TitledWindowPaint, box TitleBox, err error) {
	if p, err = s.DialogWindowPaint(); err != nil {
		return p, box, err
	}
	role := "CollapseButton"
	if collapsed {
		if err = s.collapsedTitle(&p); err != nil {
			return p, box, err
		}
		role = "CollapseRestoreButton"
	}
	if box.Style, err = p.barStyle.reference("GFC_Control_TitleBar_StyleId_" + role); err != nil {
		return p, box, err
	}
	p.maximizeRole = role
	m, err := p.titleMetrics([]string{"Label", role, "CloseButton"})
	box.Width, box.Spacing, box.LabelSpacing = m.ActionWidth, m.ActionSpacing, m.LabelSpacing
	return p, box, err
}

type TitleBox struct {
	Style                        Style
	Width, Spacing, LabelSpacing int32
}

func (p TitledWindowPaint) titleMetrics(roles []string) (ChooserTitleMetrics, error) {
	bar := p.barStyle
	var out ChooserTitleMetrics
	if bar.registry == nil {
		return out, fmt.Errorf("missing active TitleBar style")
	}
	const prefix = "GFC_CtrlTheme_Bitmap_Control_TitleBar_"
	last := -1
	for _, item := range []struct {
		role, alignment string
		width, space    *int32
	}{
		{"Image", "LEFT", nil, &out.ImageSpacing},
		{"Label", "LEFT", nil, &out.LabelSpacing},
		{p.maximizeRole, "RIGHT", &out.ActionWidth, &out.ActionSpacing},
		{"CloseButton", "RIGHT", &out.CloseWidth, nil},
	} {
		if !slices.Contains(roles, item.role) {
			continue
		}
		align, e := bar.registry.resolve(bar.Name, prefix+"Flag_"+item.role+"_Align")
		if e != nil {
			return out, e
		}
		flags, e := atoms(align, "GFlags")
		if e != nil || len(flags) < 2 || flags[0] != "GBitmapThemeAlign" || !slices.Contains(flags, "GFC_BITMAPTHEME_ALIGN_"+item.alignment) {
			return out, fmt.Errorf("unsupported TitleBar %s alignment", item.role)
		}
		metric := func(name string) (int, error) {
			key := prefix + "Size_" + item.role + "_" + name
			v, e := bar.registry.resolve(bar.Name, key)
			if e != nil {
				return 0, e
			}
			n, e := integer(v)
			if e != nil || n < 0 || n > math.MaxInt32 {
				return 0, fmt.Errorf("invalid %s in %s", key, bar.Name)
			}
			return n, nil
		}
		index, e := metric("Index")
		if e != nil {
			return out, e
		}
		if index <= last {
			return out, fmt.Errorf("unsupported TitleBar order at %s", item.role)
		}
		last = index
		width, e := metric("Width")
		if e != nil {
			return out, e
		}
		if item.width == nil {
			if width != 0 {
				return out, fmt.Errorf("explicit TitleBar %s width", item.role)
			}
		} else {
			if width == 0 {
				return out, fmt.Errorf("missing TitleBar %s width", item.role)
			}
			*item.width = int32(width)
		}
		if item.space != nil {
			gap, e := metric("Spacing")
			if e != nil {
				return out, e
			}
			*item.space = int32(gap)
		}
	}
	return out, nil
}
