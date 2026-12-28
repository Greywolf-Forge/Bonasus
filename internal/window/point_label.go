//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/gfc"
)

func pointLabel(v gfc.ScreenWidget) bool {
	return v.Kind == "Label" && (v.NamedStyle.Name != "" || v.HelpLabel) && !v.AutoPlaced && !v.EndTurnText
}

func (s *scene) pointLabelRect(label nodeRef, v gfc.ScreenWidget) (gfc.Rect, error) {
	state := "Default"
	if v.Disabled {
		state = "Disable"
	}
	ink, err := v.NamedStyle.TitleCaption(state)
	if err != nil {
		return gfc.Rect{}, err
	}
	margins, _, _, err := v.NamedStyle.AttachmentBox(false)
	if err != nil {
		return gfc.Rect{}, err
	}
	font, err := s.w.titleFont(ink.Face)
	if err != nil {
		return gfc.Rect{}, err
	}
	s.styleTitleLabel(label, &font.face)
	s.titleColors(label, ink)
	s.setScreenLabelCaption(label, v)

	s.set(font.probe, "set_autowrap_mode", 0)
	probe := v
	probe.Justify = 1
	s.setScreenLabelCaption(font.probe, probe)
	width, height := s.integer(font.probe, "get_content_width"), s.integer(font.probe, "get_content_height")
	if width < 0 || height < 0 || margins[0] > math.MaxInt32 || margins[1] > math.MaxInt32 || margins[2] > math.MaxInt32 || margins[3] > math.MaxInt32 {
		return gfc.Rect{}, errors.New("invalid point label extent")
	}
	box, err := v.PointCaptionBounds(v.Rect, width+margins[0]+margins[2], height+margins[1]+margins[3])
	if err != nil {
		return gfc.Rect{}, err
	}
	x, y := margins[0]+ink.Offset[0], margins[1]+ink.Offset[1]
	if x > math.MaxInt32 || y > math.MaxInt32 {
		return gfc.Rect{}, fmt.Errorf("point label %q offset exceeds GFC coordinates", v.Name)
	}
	s.place(label, gfc.Rect{X: int32(x), Y: int32(y), Width: int32(width), Height: int32(height)})
	return box, s.err
}

func passivePointLabel(v gfc.ScreenWidget) bool {
	state, off := "Default", "Winoff"
	if v.Disabled {
		state, off = "Disable", "WinoffDisable"
	}
	a, err := v.NamedStyle.TitleCaption(state)
	if err != nil {
		return false
	}
	b, err := v.NamedStyle.TitleCaption(off)
	if err != nil || a != b {
		return false
	}
	for _, name := range []string{"Default", "Disable", "Inactive", "InactiveDisable", "Winoff", "WinoffDisable"} {
		layers, err := v.NamedStyle.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Label_Skin_" + name)
		if err != nil || len(layers) != 0 {
			return false
		}
	}
	return true
}

func (s *scene) refreshScreenLabel(label nodeRef, v gfc.ScreenWidget) {
	if !pointLabel(v) {
		s.setScreenLabelCaption(label, v)
		return
	}
	box, err := s.pointLabelRect(label, v)
	if err != nil {
		s.err = err
		return
	}
	s.place(s.borrowedNode(label, "get_parent"), box)
}
