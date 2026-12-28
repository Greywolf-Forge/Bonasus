//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "font.h"
#include "scene.h"
*/
import "C"

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/gfc/theme"
	"errors"
	"fmt"
	"math"
	"unicode/utf16"
	"unsafe"
)

type titleFont struct {
	probeBusy   bool
	sourceData  []byte
	sourceIndex int
	inkX        *int32
	metrics     caption.FontMetrics
	face        screenFont
	probe       nodeRef
	numericPath string
}

func (s *scene) titleLabel(parent nodeRef, face *screenFont) nodeRef {
	n := s.add(parent, "RichTextLabel")
	s.styleTitleLabel(n, face)
	return n
}
func (s *scene) styleTitleLabel(n nodeRef, face *screenFont) {
	if !s.checkNativeGuard() {
		return
	}
	s.set(n, "set_mouse_filter", 2)
	if face.info.Face.Alpha {
		s.set(n, "set_texture_filter", 1)
	}
	s.set(n, "set_use_bbcode", true)
	s.set(n, "set_fit_content", true)
	s.set(n, "set_scroll_active", false)
	s.set(n, "set_autowrap_mode", 0)
	if !s.checkNativeGuard() {
		return
	}
	s.set(n, "add_theme_font_override", "normal_font", nodeRef(C.x5_font_ref(s.w.native, face.resource)))
	s.set(n, "add_theme_font_size_override", "normal_font_size", face.info.Face.Size)
}
func (w *Window) titleFont(face theme.FontFace) (*titleFont, error) {
	if f := w.titleFonts[face]; f != nil {
		return f, nil
	}
	loaded, data, index, e := w.loadCaptionFont(face)
	if e != nil {
		return nil, e
	}
	var fail C.x5_win_error
	metrics, device, e := caption.DeviceAlphaMetrics(data, loaded.sfntFace, face.Size)
	if e != nil {
		loaded.close()
		return nil, e
	}
	if C.x5_font_line_metrics(w.native, loaded.resource, C.int(face.Size), C.int(metrics.Ascent), C.int(metrics.Descent), &fail) == 0 {
		loaded.close()
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	if e := w.bindDeviceFont(&loaded, data, index, metrics, device); e != nil {
		loaded.close()
		return nil, e
	}
	var root unsafe.Pointer
	if C.x5_scene_parent(w.native, &root, &fail) == 0 {
		loaded.close()
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	s := scene{w: w}
	probe := s.titleLabel(nodeRef(root), &loaded)
	s.set(probe, "hide")
	if s.err != nil {
		if probe != nil {
			C.x5_scene_destroy(w.native, unsafe.Pointer(probe))
		}
		loaded.close()
		return nil, s.err
	}
	if w.titleFonts == nil {
		w.titleFonts = make(map[theme.FontFace]*titleFont)
	}
	f := &titleFont{face: loaded, probe: probe, metrics: metrics, sourceData: data, sourceIndex: index}
	w.titleFonts[face] = f
	return f, nil
}
func (s *scene) measurePanelCaption(v gfc.ScreenWidget, label theme.Style, state string) (prepared theme.PanelTitleCaption, font *titleFont, width, height int, err error) {
	if label.Name == "" || v.Text == "" {
		return
	}
	prepared, err = label.TitleCaption(state)
	if err != nil {
		return
	}
	font, err = s.w.titleFont(prepared.Face)
	if err != nil {
		return
	}
	s.setFaceCaption(font.probe, v.Text, 1, label)
	width, height = s.integer(font.probe, "get_content_width"), s.integer(font.probe, "get_content_height")
	err = s.err
	if err == nil && (width < 0 || height < 0 || width > math.MaxInt32 || height > math.MaxInt32) {
		err = fmt.Errorf("%s unrepresentable panel title", v.Name)
	}
	return
}

func (s *scene) titledPanel(parent nodeRef, v gfc.ScreenWidget, report *SceneReport, titleHeight *int) (nodeRef, error) {
	return s.panelControl(parent, v, report, titleHeight, true)
}

func (s *scene) panelControl(parent nodeRef, v gfc.ScreenWidget, report *SceneReport, titleHeight *int, titleChild bool) (nodeRef, error) {
	g, e := v.NamedStyle.PanelTitleGeometry()
	if e != nil {
		return nil, e
	}
	if !titleChild {
		if v.Text != "" {
			return nil, fmt.Errorf("panel %q has caption text without a title child", v.Name)
		}
		g.Label = theme.Style{}
	}
	state, off := "Default", "Winoff"
	if v.Disabled {
		state, off = "Disable", "WinoffDisable"
	}
	prepared, font, width, height, e := s.measurePanelCaption(v, g.Label, state)
	if e != nil {
		return nil, e
	}
	if font != nil {
		inactive, e := g.Label.TitleCaption(off)
		if e != nil {
			return nil, e
		}
		if prepared != inactive {
			report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s title depends on logical window activation", v.Name))
		}
	}
	if titleHeight != nil {
		*titleHeight = height
	}
	in, e := g.Insets(height)
	if e != nil {
		return nil, e
	}
	root := s.add(parent, "Control")
	s.set(root, "set_mouse_filter", 2)
	dx, dy := max(0, int(v.Rect.Width)-in[0]-in[2]), max(0, int(v.Rect.Height)-in[1]-in[3])
	if !g.NoInner && dx > 0 && dy > 0 {
		layers, e := v.NamedStyle.PanelInner(state)
		if e != nil {
			return nil, e
		}
		plans, why, e := s.planLayers(layers, dx, dy, 0)
		if e != nil {
			return nil, e
		}
		if why != "" {
			report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s (%s inner: %s)", v.Name, v.NamedStyle.Name, why))
		}
		if len(plans) > 0 {
			inner, e := s.paintLayers(root, plans, report)
			if e != nil {
				return nil, e
			}
			s.place(inner, gfc.Rect{X: int32(in[0]), Y: int32(in[1]), Width: int32(dx), Height: int32(dy)})
		}
	}

	text := v.Text
	var x, y, availW, availH int
	var regionErr error
	if font != nil {
		x, y, availW, availH, regionErr = g.TitleRegion(int(v.Rect.Width), int(v.Rect.Height))
		if regionErr == nil && width > availW {
			title, w, err := s.cropPanelTitle(v, font, width, availW)
			if err != nil {
				report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s panel title: %v", v.Name, err))
			} else {
				text, width = title, w
			}
		}
	}
	if g.Border.Name != "" && !g.EmptyBorder {
		if e := s.paintPanelBorder(root, v, g, width, height, state, report); e != nil {
			return nil, e
		}
	}
	if font == nil {
		return root, s.err
	}
	if regionErr != nil {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s: %v", v.Name, regionErr))
		return root, s.err
	}
	if height > availH {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s panel title vertical overflow", v.Name))
	}
	cw, ch := min(width, availW), min(height, availH)
	clip := s.add(root, "Control")
	s.set(clip, "set_mouse_filter", 2)
	s.set(clip, "set_clip_contents", true)
	s.place(clip, gfc.Rect{X: int32(x), Y: int32(y), Width: int32(cw), Height: int32(ch)})
	label := s.titleLabel(clip, &font.face)
	s.setFaceCaption(label, text, 1, g.Label)
	s.titleColors(label, prepared)
	s.place(label, gfc.Rect{X: int32(prepared.Offset[0]), Y: int32(prepared.Offset[1]), Width: int32(width), Height: int32(height)})
	return root, s.err
}

func (s *scene) titleColors(label nodeRef, prepared theme.PanelTitleCaption) {
	col := func(a [4]uint8) rgba {
		return rgba{float32(a[0]) / 255, float32(a[1]) / 255, float32(a[2]) / 255, float32(a[3]) / 255}
	}
	s.set(label, "add_theme_color_override", "default_color", col(prepared.Foreground))
	if prepared.ShadowDraw {
		s.set(label, "add_theme_color_override", "font_shadow_color", col(prepared.Shadow))
		s.set(label, "add_theme_constant_override", "shadow_offset_x", 1)
		s.set(label, "add_theme_constant_override", "shadow_offset_y", 1)
	}
}

func (s *scene) setFaceCaption(label nodeRef, text string, justify int32, style theme.Style) string {
	return s.setStyledCaption(label, text, justify, s.faceSpan(style))
}
func (s *scene) faceSpan(style theme.Style) caption.FontSpan {
	return func(role int, suffix string) (string, string) {
		if s.err != nil {
			return "", ""
		}
		face, err := style.NumericFont(role, suffix)
		if err != nil {
			s.err = err
			return "", ""
		}
		font, err := s.w.titleFont(face)
		if err != nil {
			s.err = err
			return "", ""
		}
		if font.numericPath == "" {
			resource := nodeRef(C.x5_font_ref(s.w.native, font.face.resource))
			id := s.integer(resource, "get_instance_id")
			path := fmt.Sprintf("res://bonasusx5-gfc-font-%d.tres", uint64(id))
			s.set(resource, "take_over_path", path)
			if s.err != nil {
				return "", ""
			}
			font.numericPath = path
		}
		return fmt.Sprintf("[font=%s][font_size=%d]", font.numericPath, face.Size), "[/font_size][/font]"
	}
}

func (s *scene) cropPanelTitle(v gfc.ScreenWidget, font *titleFont, natural, available int) (string, int, error) {
	mode, enabled, err := v.NamedStyle.PanelTitleCrop()
	if err != nil || !enabled {
		return v.Text, natural, err
	}
	_, plain := screenCaption(v.Text, 1)
	if plain != v.Text || s.w.glyphForeground(v.Text, -1) != v.Text {
		return "", 0, fmt.Errorf("overflow needs measured multi-run text")
	}
	units := utf16.Encode([]rune(v.Text))
	plan, err := s.boundCaptionCrop(font, units, available, mode)
	if err != nil {
		return "", 0, err
	}
	if !plan.Cropped {
		return v.Text, natural, nil
	}
	return croppedCaption(units, plan), int(math.Ceil(plan.Width)), nil
}
