//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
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
	"strconv"
	"strings"
	"unsafe"
)

type menuImage struct {
	spec string
	side int
}

func richCaptionParts(source string) ([]string, []menuImage, string, error) {
	return captionParts(source, nil)
}
func captionParts(source string, project func(string, int) string) ([]string, []menuImage, string, error) {
	return styledCaptionParts(source, project, nil, caption.FormatStyled)
}

type captionFormatter func(string, int32, bool, func(string, int) string, caption.FontSpan) (string, string)

func styledCaptionParts(source string, project func(string, int) string, font caption.FontSpan, format captionFormatter) ([]string, []menuImage, string, error) {
	if strings.IndexByte(source, 0) >= 0 {
		return nil, nil, "", errors.New("NUL in GFC caption")
	}
	var text strings.Builder
	var images []menuImage
	for {
		a := strings.Index(source, "<img=")
		if a < 0 {
			break
		}
		text.WriteString(source[:a])
		source = source[a+5:]
		end := strings.IndexByte(source, '>')
		if end < 0 || strings.Contains(source[:end], "<") {
			return nil, nil, "", errors.New("invalid inline Civ image")
		}
		tag := source[:end]
		source = source[end+1:]
		body, empty := strings.CutSuffix(tag, "/")
		if empty {
			body = strings.TrimRight(body, " \t\r\n")
		}
		spec, n, sized := strings.Cut(body, " size=")
		rest, paired := strings.CutPrefix(source, "</img>")
		if spec == "" || strings.HasSuffix(spec, "/") || (empty && paired) {
			return nil, nil, "", fmt.Errorf("invalid inline image %q", tag)
		}
		var side int
		if sized {
			var err error
			side, err = strconv.Atoi(n)
			if err != nil || side <= 0 || side > math.MaxInt32 {
				return nil, nil, "", fmt.Errorf("invalid inline image %q", tag)
			}
		}
		source = rest
		images = append(images, menuImage{spec, side})
		text.WriteByte(0)
	}
	text.WriteString(source)
	formatted, plain := format(text.String(), 1, true, project, font)
	return strings.Split(formatted, "\x00"), images, plain, nil
}

func (s *scene) styleFlyoutLabel(n nodeRef, f *titleFont) {
	s.styleTitleLabel(n, &f.face)
	if !f.face.info.Face.Alpha {
		s.set(n, "set_texture_filter", 0)
	}
}

func (s *scene) flyoutCaption(row nodeRef, text string, style theme.Style, normal, selected *titleFont) (nodeRef, string, int, int) {
	label := s.add(row, "RichTextLabel")
	width, height := 0, 0
	shape := func(f *titleFont) string {
		s.styleFlyoutLabel(label, f)
		plain := s.setFaceCaption(label, text, 1, style)
		width = max(width, s.integer(label, "get_content_width"))
		height = max(height, s.integer(label, "get_content_height"))
		return plain
	}
	if normal != selected {
		shape(selected)
	}
	plain := shape(normal)
	return label, plain, width, height
}

func attachedScreenLabel(v gfc.ScreenWidget) bool {
	return v.AutoPlaced && v.Kind == "Label" && v.NamedStyle.Name != ""
}

func (s *scene) attachedLabelExtent(v gfc.ScreenWidget) (size [2]int, err error) {
	state := "Default"
	if v.Disabled {
		state = "Disable"
	}
	ink, err := v.NamedStyle.TitleCaption(state)
	if err != nil {
		return size, err
	}
	return s.faceTextExtent(ink.Face, v.NamedStyle, v.Text)
}

func (w *Window) MeasureGameCaption(style theme.Style, text string) (int32, error) {
	if err := w.check(); err != nil {
		return 0, err
	}
	if w.font.resource == nil || style.Name == "" {
		return 0, errors.New("caption measurement requires a mounted font and theme")
	}
	s := scene{w: w}
	size, err := s.faceTextExtent(w.font.info.Face, style, text)
	if err != nil {
		return 0, err
	}
	return int32(size[0]), nil
}

func (s *scene) faceTextExtent(face theme.FontFace, style theme.Style, text string) (size [2]int, err error) {
	font, err := s.w.titleFont(face)
	if err != nil {
		return size, err
	}
	err = s.withFontProbe(font, true, func(p fontProbe) error {
		p.set(s, "set_autowrap_mode", 0)
		n := p.node(s)
		s.setFaceCaption(n, text, 1, style)
		size = [2]int{s.integer(n, "get_content_width"), s.integer(n, "get_content_height")}
		if s.err != nil {
			return s.err
		}
		if size[0] < 0 || size[1] < 0 || size[0] > math.MaxInt32 || size[1] > math.MaxInt32 {
			return fmt.Errorf("invalid GFC caption extent %v", size)
		}
		return nil
	})
	return size, err
}

func (s *scene) setLabelCaption(label nodeRef, text string, justify int32, style theme.Style, state string) string {
	source, err := style.LabelSourceAlpha(state)
	if err != nil {
		s.err = err
		return ""
	}
	if source {
		return s.setFormattedCaption(label, text, justify, s.faceSpan(style), caption.FormatSourceAlpha)
	}
	return s.setFaceCaption(label, text, justify, style)
}

func (s *scene) setScreenLabelCaption(label nodeRef, v gfc.ScreenWidget) string {
	if pointLabel(v) || attachedScreenLabel(v) {
		state := "Default"
		if v.Disabled {
			state = "Disable"
		}
		if attachedScreenLabel(v) {
			ink, err := v.NamedStyle.TitleCaption(state)
			if err != nil {
				s.err = err
				return ""
			}
			font, err := s.w.titleFont(ink.Face)
			if err != nil {
				s.err = err
				return ""
			}
			s.styleTitleLabel(label, &font.face)
			s.titleColors(label, ink)
		}
		return s.setLabelCaption(label, v.Text, v.Justify, v.NamedStyle, state)
	}
	if !v.EndTurnText && v.NamedStyle.Name != "" {
		return s.setFaceCaption(label, v.Text, v.Justify, v.NamedStyle)
	}
	return s.setCaption(label, v.Text, v.Justify)
}

func (s *scene) setCaption(label nodeRef, text string, justify int32) string {
	return s.setStyledCaption(label, text, justify, nil)
}
func (s *scene) setStyledCaption(label nodeRef, text string, justify int32, font caption.FontSpan) string {
	return s.setFormattedCaption(label, text, justify, font, caption.FormatStyled)
}
func (s *scene) setFormattedCaption(label nodeRef, text string, justify int32, font caption.FontSpan, format captionFormatter) string {
	if s.err != nil {
		return ""
	}
	if !strings.Contains(text, "<img=") {
		bb, plain := format(text, justify, false, s.w.glyphForeground, font)
		s.set(label, "set_text", bb)
		return plain
	}
	chunks, icons, plain, err := styledCaptionParts(text, s.w.glyphForeground, font, format)
	if err != nil {
		s.err = err
		return ""
	}
	s.set(label, "set_text", "")
	aligned := justify&6 != 0
	if aligned {
		alignment := 2
		if justify&4 != 0 {
			alignment = 1
		}
		s.set(label, "push_paragraph", alignment)
	}
	for i, chunk := range chunks {
		if chunk != "" {
			s.set(label, "append_text", chunk)
		}
		if i >= len(icons) {
			break
		}
		image := s.make("TextureRect")
		if s.err != nil {
			return ""
		}
		_, e := s.attachButtonArt(image, icons[i].spec)
		if e == nil {
			var f C.x5_win_error
			if C.x5_rich_image(s.w.native, unsafe.Pointer(label), unsafe.Pointer(image), C.int(icons[i].side), &f) == 0 {
				e = errors.New(C.GoString(&f.text[0]))
			}
		}
		C.x5_scene_destroy(s.w.native, unsafe.Pointer(image))
		if e != nil {
			s.err = e
			return ""
		}
	}
	if aligned {
		s.set(label, "pop")
	}
	return plain
}
