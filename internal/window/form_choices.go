//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"fmt"
	"math"
	"strings"
)

const popupIconSize = 32

func (s *scene) formCaption(label nodeRef, text string, align int32, style theme.Style, literal bool) {
	if literal {
		s.set(label, "set_text", strings.ReplaceAll(text, "[", "[lb]"))
		return
	}
	s.setFaceCaption(label, text, align, style)
}

func (s *scene) wrappedFormHeight(font *titleFont, text string, width int, style theme.Style, literal bool) int {
	probe := font.probe
	s.set(probe, "set_autowrap_mode", 3)
	s.set(probe, "set_size", vec2{float32(width), 600})
	s.formCaption(probe, text, 1, style, literal)
	height := s.integer(probe, "get_content_height")
	s.set(probe, "set_autowrap_mode", 0)
	return height
}

func (s *scene) fitFormColumn(q gfc.PopupForm, surface *formSurface, m theme.FormFlowMetrics, footer *formFooter, capWidth, capHeight int) (*formFlow, error) {
	out := &formFlow{metrics: m}
	in := surface.skin.Content

	savedWidth := capWidth - in[0] - in[2]
	if q.HasSize {

		b := surface.skin.Border
		savedWidth = max(m.ScrollWidth+1, int(max(q.Size[0], 0))-(in[0]-b[0])-(in[2]-b[2]))
	}
	if savedWidth <= 0 {
		return nil, fmt.Errorf("popup has no header width")
	}
	if q.HasHeader() {
		out.header = "<font=4>" + q.Header + "</font>"
		face, err := m.Body.NumericFont(4, "")
		if err != nil {
			return nil, err
		}
		out.headerFont, err = s.w.titleFont(face)
		if err != nil {
			return nil, err
		}
	}
	hasEdit, hasBody := false, false
	out.partHeights = make([]int, len(q.Content))
	out.pullDowns = make(map[int]formPullDownMeasure)
	for i, part := range q.Content {
		switch part.Kind {
		case "Edit":
			hasEdit = true
		case "Body":
			hasBody = true
		case "Image":
			if part.Height > 0 {
				out.partHeights[i] = int(part.Height)
			} else {

				image, e := s.attachButtonArt(nil, part.Art)
				if e != nil {
					return nil, e
				}
				out.partHeights[i] = image.naturalImageSize()[1]
			}
		case "PullDown":
			if part.PullDown == nil {
				return nil, fmt.Errorf("popup PullDown %d has no choices", i)
			}
			measured, e := s.measureFormPullDown(q, part)
			if e != nil {
				return nil, e
			}
			out.pullDowns[i] = measured
			savedWidth = max(savedWidth, int(measured.width))
		case "CheckBoxes", "ListBox", "RadioButtons":
			if part.Choice == nil {
				return nil, fmt.Errorf("popup %s %d has no choice group", part.Kind, i)
			}
			if part.Kind != "ListBox" {
				if out.toggles == nil {
					out.toggles = make(map[int][]formToggleRow)
				}
				for row := int32(0); row < part.Choice.Count; row++ {
					caption, preferred, e := s.prepareToggleCaption(part.Choice.Style, part.Choice.Rows[row].Text, nil)
					if e != nil {
						return nil, e
					}
					if preferred.Y > math.MaxInt32-out.partHeights[i] {
						return nil, fmt.Errorf("popup %s height exceeds native coordinates", part.Kind)
					}
					out.partHeights[i] += preferred.Y
					out.toggles[i] = append(out.toggles[i], formToggleRow{caption, preferred})
				}
			}
		case "SpinBox":
			if part.Spin == nil {
				return nil, fmt.Errorf("popup SpinBox %d has no model", i)
			}
		}
	}
	out.width = savedWidth + in[0] + in[2]
	if q.HasSize {
		out.width = capWidth
	}
	if hasEdit {
		edit, face, err := q.NamedStyle.StandardEdit()
		if err != nil {
			return nil, err
		}
		geometry, err := edit.EditGeometry()
		if err != nil {
			return nil, err
		}
		font, err := s.w.measureFileField(face, "", "")
		if err != nil {
			return nil, err
		}
		_, height := geometry.Preferred(0, int64(font.Height))
		if height <= 0 || height > math.MaxInt32 {
			return nil, fmt.Errorf("invalid StandardEdit height %d", height)
		}
		out.editHeight = int(height)
	}
	if hasBody || q.HasHeader() {
		var err error
		out.bodyCaption, err = m.Body.TitleCaption("Default")
		if err != nil {
			return nil, err
		}
	}
	if hasBody {
		var err error
		out.bodyFont, err = s.w.titleFont(out.bodyCaption.Face)
		if err != nil {
			return nil, err
		}
	}
	for _, button := range q.Buttons {
		style := button.NamedStyle
		face, size, err := style.FormButtonSize()
		if err != nil {
			return nil, err
		}
		font, err := s.w.titleFont(face)
		if err != nil {
			return nil, err
		}
		margin, err := style.ButtonBorder()
		if err != nil {
			return nil, err
		}
		row := formRowMeasure{font: font, margin: margin, minimum: int(size[1])}
		if q.HasSize && button.Default && footer != nil {

			s.setFaceCaption(font.probe, button.Text, 1, style)
			w := int64(s.integer(font.probe, "get_content_width")) + int64(margin[0]) + int64(margin[2])
			if w < 0 || w > math.MaxInt32 {
				return nil, fmt.Errorf("invalid popup footer width")
			}
			row.minWidth = int(w)
			savedWidth = max(savedWidth, row.minWidth)
		}
		if button.Icon != "" {
			row.iconGap, err = style.ButtonItemSpace()
			if err != nil {
				return nil, err
			}
		}
		out.rows = append(out.rows, row)
	}
	for pass := 0; pass < 2; pass++ {
		width := savedWidth
		if pass == 1 {
			out.overflow = true
			width -= m.ScrollWidth
		}
		if width <= 0 {
			return nil, fmt.Errorf("popup scroll bar exhausts content width")
		}
		out.contentWidth = width
		total := int64(in[1]) + int64(in[3])
		if footer != nil {
			total += int64(footer.geometry.Minimum()[1]) + 2*int64(footer.gap)
		}
		if out.headerFont != nil {

			if q.Header != "" {
				out.headerHeight = s.wrappedFormHeight(out.headerFont, out.header, width, m.Body, false)
			}
			total += int64(out.headerHeight) + int64(m.Gap)
		}
		for i, part := range q.Content {
			switch part.Kind {
			case "Body":
				out.partHeights[i] = s.wrappedFormHeight(out.bodyFont, part.Text, width, m.Body, part.Literal)
			case "Image":
			case "Separator":
				out.partHeights[i] = int(out.separatorHeight(part))
			case "Edit":
				out.partHeights[i] = out.editHeight
			case "PullDown":
				out.partHeights[i] = int(out.pullDowns[i].height)
			case "ListBox":
				h, e := s.formListHeight(part, width)
				if e != nil {
					return nil, e
				}
				out.partHeights[i] = h
			case "CheckBoxes", "RadioButtons":
			case "SpinBox":
				m, e := s.measureSpinBox(q.NamedStyle, part.Spin, spinFormat{})
				if e != nil {
					return nil, e
				}
				out.partHeights[i] = int(m.height)
			case "Button":
				continue
			default:
				return nil, fmt.Errorf("unknown popup element %q", part.Kind)
			}
			total += int64(out.partHeights[i])
			total += int64(out.gapAfter(q.Content, i))
		}
		for i, button := range q.Buttons {
			row := &out.rows[i]
			rowWidth := width
			if button.Default && footer != nil {

				rowWidth = savedWidth
			}
			textWidth := rowWidth - int(row.margin[0]) - int(row.margin[2])
			icon := 0
			if button.Icon != "" {
				icon = popupIconSize
				textWidth -= icon + row.iconGap
			}
			if textWidth <= 0 {
				return nil, fmt.Errorf("popup row %d has no caption width", i)
			}
			row.textHeight = s.wrappedFormHeight(row.font, button.Text, textWidth, button.NamedStyle, false)
			row.height = max(row.minimum, max(icon, row.textHeight)+int(row.margin[1])+int(row.margin[3]))
			total += int64(row.height)
		}
		if s.err != nil {
			return nil, s.err
		}
		out.height = capHeight
		if !q.HasSize {
			out.height = int(min(int64(capHeight), max(int64(m.Minimum[1]), total)))
		}
		if total <= int64(capHeight) {
			break
		}
	}
	return out, s.err
}
