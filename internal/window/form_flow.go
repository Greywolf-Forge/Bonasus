//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"fmt"
	"math"
	"strings"
)

type formRowMeasure struct {
	font                                 *titleFont
	margin                               [4]int32
	height, minimum, iconGap, textHeight int
	minWidth                             int
}

type formFlow struct {
	header                    string
	fixed, overflow           bool
	metrics                   theme.FormFlowMetrics
	headerFont, bodyFont      *titleFont
	headerHeight              int
	editHeight                int
	contentWidth              int
	pullDowns                 map[int]formPullDownMeasure
	partHeights               []int
	toggles                   map[int][]formToggleRow
	bodyCaption               theme.PanelTitleCaption
	rows                      []formRowMeasure
	width, height, bodyHeight int
}

func (f *formFlow) separatorHeight(part gfc.PopupElement) int32 {
	if part.Height == 0 {
		return int32(f.metrics.Gap)
	}
	return part.Height
}

func (f *formFlow) gapAfter(parts []gfc.PopupElement, i int) int {
	if i+1 == len(parts) {
		return 0
	}
	switch parts[i].Kind {
	case "Edit", "Button", "Separator":
		return 0
	case "Image":
		if f.partHeights == nil {
			return 0
		}
	}
	return f.metrics.Gap
}

type formOrigin struct {
	x, y   int32
	set    bool
	scroll *tabScrollClient
}

func simpleFormColumn(q gfc.PopupForm) bool {
	if (!q.SDKBuilt && !q.ResolutionDecision) || q.HasHeader() || len(q.Buttons) == 0 || len(q.Content) < 2 {
		return false
	}
	start := 1
	switch q.Content[0].Kind {
	case "Body":
	case "Image":
		if len(q.Content) < 3 || q.Content[1].Kind != "Separator" || q.Content[0].Width <= 0 || q.Content[0].Height <= 0 {
			return false
		}
		start = 2
	default:
		return false
	}
	if len(q.Content)-start != len(q.Buttons) {
		return false
	}
	for i, row := range q.Buttons {
		part := q.Content[start+i]
		if part.Kind != "Button" || part.Button != i || row.Icon != "" || row.Default || row.NamedStyle.Name == "" {
			return false
		}
	}
	return true
}

func (s *scene) fitForm(q gfc.PopupForm, surface *formSurface, footer *formFooter) (*formFlow, error) {
	capWidth, capHeight := 400, 480
	out := new(formFlow)
	m, e := q.NamedStyle.FormFlowMetrics()
	if e != nil {
		return nil, e
	}
	if q.HasSize {
		frame, err := m.PopupWindowSize(q.Size, surface.skin)
		if err != nil {
			return nil, err
		}
		return s.fitFormColumn(q, surface, m, footer, frame[0], frame[1])
	}
	if !simpleFormColumn(q) {
		return s.fitFormColumn(q, surface, m, footer, capWidth, capHeight)
	}
	out.metrics = m
	in := surface.skin.Content
	if q.ResolutionDecision {
		edge := surface.skin.Border
		capWidth = 350 + edge[0] + edge[2]
		capHeight = 140 + edge[1] + edge[3]
		out.fixed = true
	}
	savedWidth := capWidth - in[0] - in[2]
	if savedWidth <= 0 {
		return nil, fmt.Errorf("window margins exceed CvPopup width")
	}
	prefix := q.Content[0]
	prefWidth, prefHeight := int(prefix.Width), int(prefix.Height)
	gap := m.Gap
	switch prefix.Kind {
	case "Body":
		out.bodyCaption, e = m.Body.TitleCaption("Default")
		if e != nil {
			return nil, e
		}
		out.bodyFont, e = s.w.titleFont(out.bodyCaption.Face)
		if e != nil {
			return nil, e
		}
		probe := out.bodyFont.probe
		s.set(probe, "set_autowrap_mode", 3)
		s.set(probe, "set_size", vec2{float32(savedWidth), 600})
		text := prefix.Text
		if gfc.EditUnits(text) > 500 {
			text += strings.Repeat(" ", savedWidth)
		}
		s.formCaption(probe, text, 1, m.Body, prefix.Literal)
		out.bodyHeight = s.integer(probe, "get_content_height")
		s.set(probe, "set_autowrap_mode", 0)
		prefWidth, prefHeight = savedWidth, out.bodyHeight
	case "Image":
		gap = int(out.separatorHeight(q.Content[1]))
	}
	totalHeight := int64(prefHeight) + int64(gap)
	buttonWidth := 0
	for _, row := range q.Buttons {
		st := row.NamedStyle
		standard, e := st.StandardButtonPaint()
		if e != nil {
			return nil, e
		}
		if !standard {
			return s.fitFormColumn(q, surface, m, footer, capWidth, capHeight)
		}
		face, defaultSize, e := st.FormButtonSize()
		if e != nil {
			return nil, e
		}
		font, e := s.w.titleFont(face)
		if e != nil {
			return nil, e
		}
		s.setFaceCaption(font.probe, row.Text, 1, st)
		tw, th := s.integer(font.probe, "get_content_width"), s.integer(font.probe, "get_content_height")
		b, e := st.ButtonBorder()
		if e != nil {
			return nil, e
		}
		if s.err != nil {
			return nil, s.err
		}
		width := int64(tw) + int64(b[0]) + int64(b[2])
		height := int64(th) + int64(b[1]) + int64(b[3])
		if tw < 0 || th < 0 || width > math.MaxInt32 || height > math.MaxInt32 {
			return nil, fmt.Errorf("invalid popup caption size")
		}
		buttonWidth = max(buttonWidth, int(defaultSize[0]), int(width))
		totalHeight += height
		out.rows = append(out.rows, formRowMeasure{font: font, margin: b, height: int(height)})
	}

	available := savedWidth
	if totalHeight+int64(in[1])+int64(in[3]) > int64(capHeight) {
		out.overflow = true
		available -= m.ScrollWidth
	}
	if !out.fixed && buttonWidth > available {
		return s.fitFormColumn(q, surface, m, footer, capWidth, capHeight)
	}
	prefWidth = max(prefWidth, buttonWidth)
	out.width = min(capWidth, max(m.Minimum[0], prefWidth+m.ScrollWidth+in[0]+in[2]))
	out.height = int(min(int64(capHeight), max(int64(m.Minimum[1]), totalHeight+int64(in[1])+int64(in[3]))))
	if out.fixed {
		out.width, out.height = capWidth, capHeight
	}
	out.contentWidth = out.width - in[0] - in[2]
	if out.overflow {
		out.contentWidth -= m.ScrollWidth
	}
	return out, s.err
}

func (f *formSurface) arrange(s *scene) bool {
	if f.hasPosition {

		f.position.x = f.requestedPosition[0] + int32(f.flow.metrics.Parent[0])
		f.position.y = f.requestedPosition[1] + int32(f.flow.metrics.Parent[1])
		f.position.set = true
		return true
	}
	if f.position.set {
		return true
	}
	viewport := s.observedRect(f.shield)
	if s.err != nil || viewport[2] <= 0 {
		return false
	}
	if f.flow.fixed {
		f.position.x = int32(viewport[2])/2 - 125 + int32(f.flow.metrics.Parent[0])
		f.position.y = int32(viewport[3])/2 - 70 + int32(f.flow.metrics.Parent[1])
		f.position.set = true
		return true
	}
	f.position.x = int32(viewport[2]) - int32(f.flow.width) - 20 + int32(f.flow.metrics.Parent[0])
	f.position.y = 75 + int32(f.flow.metrics.Parent[1])
	f.position.set = true
	return true
}
