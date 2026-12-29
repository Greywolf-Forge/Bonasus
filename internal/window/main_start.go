//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
#include "font.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/gfc/theme"
)

type MainStart struct {
	PlaySound     func(string) error
	captionWindow *Window
	theme         theme.MainStartTheme
	layout        gfc.MainStartMetrics
	normal, large caption.FontMetrics
	body          screenFont
	raw           []byte
	faceIndex     int
	widths        map[rune]int32
	arrows        [2]mainArrowBank
	colors        theme.ButtonCaptionPalette
}

func (w *Window) NewMainStart(source theme.MainStartTheme, normal theme.FontFace) (*MainStart, error) {
	m := &MainStart{theme: source, widths: map[rune]int32{}}
	m.layout = gfc.MainStartMetrics{Border: source.Border, Default: source.Default, HSpacing: source.HSpacing, VSpacing: source.VSpacing}
	var e error
	m.body, m.raw, m.faceIndex, e = w.loadCaptionFont(source.Font)
	if e != nil {
		return nil, e
	}
	fail := func(e error) (*MainStart, error) { m.Close(); return nil, e }
	var device caption.AlphaDevice
	m.large, device, e = caption.DeviceAlphaMetrics(m.raw, m.body.sfntFace, source.Font.Size)
	if e != nil {
		return fail(e)
	}
	if e = w.bindDeviceFont(&m.body, m.raw, m.faceIndex, m.large, device); e != nil {
		return fail(e)
	}

	m.normal, e = caption.FontDeviceMetrics(m.raw, m.body.sfntFace, normal.Size)
	if normal.Family != source.Font.Family || normal.Style != source.Font.Style || normal.File != source.Font.File {
		base, raw, _, err := w.loadCaptionFont(normal)
		if err != nil {
			return fail(err)
		}
		m.normal, e = caption.FontDeviceMetrics(raw, base.sfntFace, normal.Size)
		base.close()
	}
	if e != nil {
		return fail(e)
	}
	m.colors, e = source.Button.ButtonCaptionPalette()
	if e != nil {
		return fail(e)
	}
	if e := m.loadArrows(w); e != nil {
		return fail(e)
	}
	return m, nil
}

func (m *MainStart) Close() {
	if w := m.captionWindow; w != nil {
		C.x5_scene_destroy(w.native, unsafe.Pointer(w.menuCaption.node))
		w.menuCaption = nil
	}
	m.body.close()
	*m = MainStart{}
}

func mainStartText(s string) string {
	upper := func(r rune) rune {
		switch {
		case r > 0xffff:
			return r
		case r >= 0x100:
			return unicode.ToUpper(r)
		case r >= 'a' && r <= 'z' || r >= 0xe0 && r <= 0xfe && r != 0xf7:
			return r - 0x20
		case r == 0xff:
			return 0x9f
		default:
			return r
		}
	}
	var out strings.Builder
	for len(s) > 0 {
		p := strings.IndexByte(s, '<')
		if p < 0 {
			out.WriteString(strings.Map(upper, s))
			break
		}
		out.WriteString(strings.Map(upper, s[:p]))
		q := strings.IndexByte(s[p:], '>')
		if q < 0 {
			out.WriteString(strings.Map(upper, s[p:]))
			break
		}

		out.WriteString(s[p : p+q+1])
		s = s[p+q+1:]
	}
	return out.String()
}

func (m *MainStart) richLabel(s *scene, parent nodeRef, text string, justify int32) nodeRef {
	n := s.add(parent, "RichTextLabel")
	s.set(n, "set_mouse_filter", 2)
	s.set(n, "set_use_bbcode", true)
	s.set(n, "set_fit_content", true)
	s.set(n, "set_autowrap_mode", 0)
	s.set(n, "set_scroll_active", false)
	s.set(n, "set_vertical_alignment", 0)
	if m.body.info.Face.Alpha {
		s.set(n, "set_texture_filter", 1)
	}
	s.set(n, "add_theme_font_override", "normal_font", nodeRef(C.x5_font_ref(s.w.native, m.body.resource)))
	s.set(n, "add_theme_font_size_override", "normal_font_size", m.theme.Font.Size)
	s.setFaceCaption(n, text, justify, m.theme.Button)
	return n
}

func (m *MainStart) needsShaping(s string) bool {
	if strings.Contains(s, "<") {
		return true
	}
	for _, r := range s {
		if m.widths[r] < 0 {
			return true
		}
	}
	return false
}

func (m *MainStart) measure(s *scene, root nodeRef, text []string) ([]gfc.MainStartContent, error) {
	wanted := map[rune]bool{}
	var codes []uint32
	for _, label := range text {
		for _, r := range label {
			if _, in := m.widths[r]; !in && !wanted[r] {
				wanted[r] = true
				codes = append(codes, uint32(r))
			}
		}
	}
	if len(codes) > 0 {
		out, err := s.w.hintedAdvances(m.raw, m.faceIndex, m.theme.Font.Size, codes)
		if err != nil {
			return nil, err
		}
		for i, r := range codes {
			m.widths[rune(r)] = out[i]
		}
	}
	sizes := make([]gfc.MainStartContent, len(text))
	for i, label := range text {
		if m.needsShaping(label) {
			n := m.richLabel(s, root, label, 1)
			width, height := s.integer(n, "get_content_width"), s.integer(n, "get_content_height")
			if n != nil {
				C.x5_scene_destroy(s.w.native, unsafe.Pointer(n))
			}
			if s.err != nil {
				return nil, s.err
			}
			if width < 0 || width > math.MaxInt32 || height < 0 || height > math.MaxInt32 {
				return nil, errors.New("shaped MainStart extent outside GFC coordinates")
			}
			sizes[i] = gfc.MainStartContent{Preferred: [2]int32{int32(width), max(int32(height), m.large.Height())}, Minimum: [2]int32{m.normal.MaxWidth, m.normal.Height()}}
			continue
		}
		var line, width int64
		height := int64(m.large.Height())
		for _, r := range label {
			if r == '\n' {
				height += int64(m.large.Height())
				width = max(width, line)
				line = 0
				continue
			}
			n := m.widths[r]
			line += int64(n)
		}
		width = max(width, line)
		if width > math.MaxInt32 || height > math.MaxInt32 {
			return nil, fmt.Errorf("MainStart label exceeds GFC coordinates")
		}
		sizes[i] = gfc.MainStartContent{Preferred: [2]int32{int32(width), int32(height)}, Minimum: [2]int32{m.normal.MaxWidth, m.normal.Height()}}
	}
	return sizes, nil
}

type MenuDocumentBounds struct {
	RootID                  uint64
	Bounds, Track           [4]float32
	Offset, Client, Content [2]int32
	Text                    string
	FontSize                int
	BBCode                  bool
}
type MainStartBounds struct {
	CivilizationValue string                `json:",omitempty"`
	LeaderRows        [][4]float32          `json:",omitempty"`
	LeaderValue       string                `json:",omitempty"`
	Description       *MenuDocumentBounds   `json:",omitempty"`
	RadioTable        *MenuRadioTableBounds `json:",omitempty"`
	Title             [4]float32
	TitleFontSize     int
	Heading           string `json:",omitempty"`
	SelectedName      string `json:",omitempty"`
	SelectedDetail    string `json:",omitempty"`
	NameBounds        [4]float32
	NameFontSize      int         `json:",omitempty"`
	Details           *[4]float32 `json:",omitempty"`
	Columns           [][4]float32

	Panel, Footer [4]float32
	Rows          [][4]float32
	Back, Accept  [4]float32
}

func (s *scene) observedRect(n nodeRef) (v [4]float32) {
	var f C.x5_win_error
	if s.checkNativeGuard() && C.x5_control_rect(s.w.native, unsafe.Pointer(n), (*C.float)(unsafe.Pointer(&v[0])), &f) == 0 {
		s.err = errors.New(C.GoString(&f.text[0]))
	}
	return
}

type menuConfirmation struct {
	caption string
	enabled bool
}

func (m *MainStart) sound(name string) error {
	if m.PlaySound == nil {
		return nil
	}
	return m.PlaySound(name)
}

func (m *MainStart) activate(index int, footerOnly bool) error {
	switch {
	case index < 0:
		return m.sound("AS2D_IF_SCREENBACK")
	case footerOnly:
		return m.sound("AS2D_IF_SCREENOK")
	default:
		return m.sound("AS2D_IF_SCREENSELECT")
	}
}

func (m *MainStart) present(s *scene, root nodeRef, page ChoicePage, confirm *menuConfirmation, listen func(nodeRef, string, func()), selectRow func(int)) func() {
	bodyRows := page.Rows
	footerOnly := confirm != nil
	hasNext := footerOnly && confirm.caption != ""
	if footerOnly {
		bodyRows = nil
	}
	disabled := func(i int) bool {
		if i < len(bodyRows) {
			return bodyRows[i].Disabled
		}
		return confirm != nil && i == len(bodyRows)+1 && !confirm.enabled
	}
	text := make([]string, 0, len(bodyRows)+1)
	for _, q := range bodyRows {
		text = append(text, mainStartText(q.Label))
	}
	text = append(text, mainStartText(page.Back))
	if hasNext {
		text = append(text, mainStartText(confirm.caption))
	}
	sizes, e := m.measure(s, root, text)
	if e != nil {
		s.err = e
		return nil
	}
	s.set(root, "set_anchors_and_offsets_preset", 15)

	var body, footer nodeRef
	activated := false
	controls := make([]nodeRef, len(text))
	captions := make([]nodeRef, len(text))
	for i, label := range text {
		n := s.add(root, "Button")
		controls[i] = n
		s.set(n, "set_flat", true)
		s.set(n, "set_accessibility_name", label)
		idx := i
		if i == len(bodyRows) {
			idx = -1
		}
		if disabled(i) {
			s.set(n, "set_disabled", true)
		}
		if disabled(i) || selectRow == nil {
			s.set(n, "set_focus_mode", 0)
		}
		if selectRow != nil {
			listen(n, "pressed", func() {
				if activated || s.err != nil || disabled(i) {
					return
				}
				activated = true

				if i >= len(bodyRows) || !bodyRows[i].OpensModal {
					s.err = m.activate(idx, footerOnly)
				}
				if s.err == nil {
					selectRow(idx)
				}
			})
		}
		if i < len(bodyRows) && page.PointedRow != nil {
			listen(n, "mouse_entered", func() { page.PointedRow(idx) })
		}
		if m.needsShaping(label) {
			captions[i] = m.richLabel(s, n, label, 4)
			continue
		}
		t := s.add(n, "Label")
		s.set(t, "set_text", label)
		s.set(t, "set_mouse_filter", 2)
		s.set(t, "set_horizontal_alignment", 1)
		s.set(t, "set_vertical_alignment", 0)
		if m.body.info.Face.Alpha {
			s.set(t, "set_texture_filter", 1)
		}
		s.set(t, "set_clip_text", true)
		s.set(t, "add_theme_font_override", "font", nodeRef(C.x5_font_ref(s.w.native, m.body.resource)))
		s.set(t, "add_theme_font_size_override", "font_size", m.theme.Font.Size)
		captions[i] = t
	}
	if page.footerFocus != nil {
		page.footerFocus(controls)
	}
	selection := mainSelection{scene: s, menu: m, parent: root, buttons: controls, captions: captions, state: make([]menuCaptionState, len(controls)), row: -1, footerStart: len(bodyRows)}
	for i := range controls {
		selection.state[i].rich = m.needsShaping(text[i])
		selection.state[i].disabled = disabled(i)
		selection.listen(i, listen)
		selection.queueCaption(i)
	}
	for i, row := range bodyRows {
		if selectRow != nil && row.InitialFocus && !row.Disabled {
			s.set(controls[i], "grab_focus")
			break
		}
	}
	dirty := true
	listen(root, "resized", func() { dirty = true })
	return func() {
		if !dirty {
			selection.paint(time.Now())
			return
		}
		if s.err != nil {
			return
		}
		dirty = false
		bounds := s.observedRect(root)
		if s.err != nil {
			return
		}
		var plan gfc.MainStartLayout
		var next gfc.Rect
		var e error
		width, height := int32(bounds[2]), int32(bounds[3])
		metrics := m.layout
		if h := s.w.engine.Int("FrontEndBottomBarHeight", 0); h > 0 && h <= int(height) {
			metrics.FooterHeight = int32(h)
		}
		if footerOnly {
			var footer gfc.MenuFooter
			var nextSize *gfc.MainStartContent
			if hasNext {
				nextSize = &sizes[1]
			}
			footer, e = gfc.LayoutMenuFooter(width, height, metrics, sizes[0], nextSize)
			plan.Footer, plan.Back, next = footer.Bar, footer.Back, footer.Next
		} else {
			plan, e = gfc.LayoutMainStart(width, height, metrics, sizes[:len(bodyRows)], sizes[len(bodyRows)])
		}
		if e != nil {
			s.err = e
			return
		}
		skin := func(old nodeRef, rect gfc.Rect, style theme.Style) nodeRef {
			if old != nil {
				C.x5_scene_destroy(s.w.native, unsafe.Pointer(old))
			}
			var report SceneReport
			n, err := s.panelControl(root, gfc.ScreenWidget{Rect: rect, NamedStyle: style}, &report, nil, false)
			if err != nil {
				s.err = err
				return nil
			}
			s.set(root, "move_child", n, 0)
			s.set(n, "set_mouse_filter", 2)
			s.place(n, rect)
			return n
		}
		selection.bounds = append(plan.Rows, plan.Back)
		selection.dirty = true
		if hasNext {
			selection.bounds = append(selection.bounds, next)
		} else if !footerOnly {
			body = skin(body, plan.Panel, m.theme.Panel)
		}
		footer = skin(footer, plan.Footer, m.theme.Footer)
		for i, n := range controls {
			r := selection.bounds[i]
			left, right := m.layout.Border[0], m.layout.Border[2]
			if i < len(plan.Rows) {
				if m.layout.LeftFrame > 0 {
					left += m.layout.LeftFrame*3 + 20
				}
				if m.layout.RightFrame > 0 {
					right += m.layout.RightFrame*3 + 20
				}
			} else if footerOnly && i == len(bodyRows)+1 {
				if m.layout.LeftFrame > 0 {
					right += m.layout.LeftFrame + 6
				}
			} else if m.layout.RightFrame > 0 {
				left += m.layout.RightFrame + 6
			}
			s.place(n, r)

			innerHeight := int64(r.Height) - int64(m.layout.Border[1]) - int64(m.layout.Border[3])
			contentHeight := int64(sizes[i].Preferred[1])
			x := int64(left) + int64(m.theme.TextOffset[0])
			y := int64(m.layout.Border[1]) + (innerHeight+1)/2 - (contentHeight+1)/2 + int64(m.theme.TextOffset[1])
			if x < math.MinInt32 || x > math.MaxInt32 || y < math.MinInt32 || y > math.MaxInt32 {
				s.err = fmt.Errorf("MainStart caption outside GFC coordinates")
				return
			}
			s.place(captions[i], gfc.Rect{X: int32(x), Y: int32(y), Width: max(0, r.Width-left-right), Height: int32(contentHeight)})
		}
		selection.paint(time.Now())
		if page.Mapped != nil && s.err == nil {
			actual := MainStartBounds{Footer: s.observedRect(footer), Rows: make([][4]float32, len(bodyRows)), Back: s.observedRect(controls[len(bodyRows)])}
			if hasNext {
				actual.Accept = s.observedRect(controls[len(bodyRows)+1])
			} else if !footerOnly {
				actual.Panel = s.observedRect(body)
			}
			for i := range actual.Rows {
				actual.Rows[i] = s.observedRect(controls[i])
			}
			if s.err == nil {
				page.Mapped(actual)
			}
		}
	}
}

type selectorBody struct {
	preview                           menuPreviewSurface
	title, name, details, detailLabel nodeRef
	labelStyle                        theme.Style
	nameArea, textArea                gfc.Rect
	detailArea                        gfc.Rect
	detailFont                        *titleFont
	listArea                          gfc.Rect
	columns                           [2]nodeRef
	rects                             [2]gfc.Rect
}

func (s *scene) selectorPanel(parent nodeRef, style theme.Style, r gfc.Rect) (nodeRef, error) {
	return s.menuPanel(parent, style, r, "")
}

func (s *scene) menuPanel(parent nodeRef, style theme.Style, r gfc.Rect, title string) (nodeRef, error) {
	var report SceneReport
	n, err := s.panelControl(parent, gfc.ScreenWidget{NamedStyle: style, Rect: r, Text: title}, &report, nil, title != "")
	if err != nil {
		return nil, err
	}
	if len(report.PendingGraphics) != 0 {
		return nil, fmt.Errorf("selector panel %s: %v", style.Name, report.PendingGraphics)
	}
	s.place(n, r)
	s.set(n, "set_clip_contents", true)
	s.set(n, "set_mouse_filter", 2)
	return n, s.err
}

func selectorBoxClient(style theme.Style, width, height int32) (gfc.Rect, error) {
	return menuBoxClient(style, width, height, [4]int{-1, -1, -1, -1})
}

func menuBoxClient(style theme.Style, width, height int32, edges [4]int) (gfc.Rect, error) {
	inset, err := menuBoxInsets(style, edges)
	if err != nil {
		return gfc.Rect{}, err
	}
	w, h := int(width)-inset[0]-inset[2], int(height)-inset[1]-inset[3]
	if w < 0 || h < 0 {
		return gfc.Rect{}, fmt.Errorf("selector box %s exceeds %dx%d", style.Name, width, height)
	}
	return gfc.Rect{X: int32(inset[0]), Y: int32(inset[1]), Width: int32(w), Height: int32(h)}, nil
}

func menuBoxInsets(style theme.Style, edges [4]int) ([4]int, error) {
	inset, err := style.PanelClientInsets(-1)
	if err != nil {
		return [4]int{}, err
	}
	margin, err := style.FormMargin()
	if err != nil {
		return [4]int{}, err
	}
	for i, size := range margin {
		if edges[i] >= 0 {
			size = edges[i]
		}
		if size < 0 || size > math.MaxInt32 {
			return [4]int{}, fmt.Errorf("invalid selector margin %d", size)
		}
		inset[i] += size
	}
	return inset, nil
}

type menuHeading struct {
	clip, label   nodeRef
	width, height int32
}

func (s *scene) menuHeading(parent nodeRef, text string, style theme.MenuHeading) (menuHeading, error) {
	return s.updateMenuHeading(menuHeading{}, parent, text, style)
}

func (s *scene) updateMenuHeading(h menuHeading, parent nodeRef, text string, style theme.MenuHeading) (menuHeading, error) {
	font, err := s.w.titleFont(style.Caption.Face)
	if err != nil {
		return h, err
	}
	s.setFaceCaption(font.probe, text, 1, style.Label)
	width := s.integer(font.probe, "get_content_width")
	height := max(s.integer(font.probe, "get_content_height"), int(font.metrics.Height()))
	inset, _, offset, err := style.Label.AttachmentBox(false)
	if err != nil {
		return h, err
	}
	for _, n := range inset {
		if n < 0 || n > math.MaxInt32 {
			return h, fmt.Errorf("invalid menu title margin %d", n)
		}
	}
	for i, n := range offset {
		if n < math.MinInt32 || n > math.MaxInt32 || inset[i]+n > math.MaxInt32 {
			return h, fmt.Errorf("invalid menu title offset %d", n)
		}
	}
	if width < 0 || height < 0 || width > math.MaxInt32-inset[0]-inset[2] || height > math.MaxInt32-inset[1]-inset[3] {
		return h, fmt.Errorf("menu title exceeds GFC coordinates")
	}
	h.width, h.height = int32(width+inset[0]+inset[2]), int32(height+inset[1]+inset[3])
	if h.clip == nil {
		h.clip = s.add(parent, "Control")
		s.set(h.clip, "set_clip_contents", true)
		s.set(h.clip, "set_mouse_filter", 2)
		h.label = s.titleLabel(h.clip, &font.face)
		s.titleColors(h.label, style.Caption)
	}
	s.setFaceCaption(h.label, text, 1, style.Label)
	s.place(h.label, gfc.Rect{X: int32(inset[0] + offset[0]), Y: int32(inset[1] + offset[1]), Width: int32(width), Height: int32(height)})
	return h, s.err
}

func (h menuHeading) place(s *scene, row gfc.Rect) int {
	width, height := min(row.Width, h.width), min(row.Height, h.height)
	s.place(h.clip, gfc.Rect{X: row.X + row.Width/2 - width/2, Y: row.Y, Width: width, Height: height})
	return int(height)
}

func (s *scene) pickerHeading(panel nodeRef, text string, style theme.MenuPanelHeading) (nodeRef, gfc.Rect, error) {
	frame := s.w.setupPanel(0, 0)
	for _, margins := range [][4]int{style.Margin, style.RowMargin} {
		for _, n := range margins {
			if n < 0 || n > math.MaxInt32 {
				return nil, gfc.Rect{}, fmt.Errorf("invalid selector margin %d", n)
			}
		}
	}
	left, right := style.Margin[0]+style.RowMargin[0], style.Margin[2]+style.RowMargin[2]
	y := style.Margin[1] + style.RowMargin[1]
	available := max(0, int(frame.Width)-left-right)
	if left > math.MaxInt32 || y > math.MaxInt32 {
		return nil, gfc.Rect{}, fmt.Errorf("map title exceeds GFC coordinates")
	}
	heading, err := s.menuHeading(panel, text, style.MenuHeading)
	if err != nil {
		return nil, gfc.Rect{}, err
	}
	area := gfc.Rect{X: int32(left), Y: int32(y), Width: int32(available), Height: max(0, frame.Height-int32(y))}
	area.Height = int32(heading.place(s, area))
	return heading.label, area, s.err
}

type selectorSplit struct {
	styles  [2]theme.Style
	weights [2]uint8
}

func (m *MainStart) CivilizationSelector(page ChoicePage) (ChoicePage, error) {
	return m.recordSelector(page, nativeCivButtonName)
}

func (m *MainStart) IndependentLeaderSelector(page ChoicePage) (ChoicePage, error) {
	return m.recordSelector(page, nativeLeaderButtonName)
}

func (m *MainStart) recordSelector(page ChoicePage, event string) (ChoicePage, error) {
	page.primaryEvent = event
	styles, err := m.theme.PanelColumns("Panel_TanPanel_Style")
	if err != nil {
		return page, err
	}
	radio, err := m.theme.RadioTable()
	if err != nil {
		return page, err
	}
	page.radioTable = &radio
	page.MenuPanel = m
	page.split = &selectorSplit{styles, [2]uint8{30, 70}}
	return page, nil
}
func (s *scene) selectorClient(area gfc.Rect, style theme.MenuPanelHeading) (gfc.Rect, error) {
	top := int(area.Y) + int(area.Height) + style.RowMargin[3] + style.RowMargin[1]
	bottom := int(s.w.setupPanel(0, 0).Height) - style.Margin[3] - style.RowMargin[3]
	if top > bottom || area.Width <= 0 {
		return gfc.Rect{}, fmt.Errorf("selector has no client space")
	}
	area.Y = int32(top)
	area.Height = int32(bottom - top)
	return area, nil
}

func (m *MainStart) splitSelector(s *scene, panel nodeRef, area gfc.Rect, style theme.MenuPanelHeading, spec selectorSplit, body *selectorBody) error {
	client, err := s.selectorClient(area, style)
	if err != nil {
		return err
	}
	available := int(client.Width)

	gap, err := m.theme.Panel.BoxSpacing(true)
	if err != nil {
		return err
	}
	if gap < 0 || gap > available {
		return fmt.Errorf("map selector has no space for columns")
	}
	widths, err := gfc.AllocateBoxAxis([]gfc.BoxMeasure{
		{Maximum: math.MaxInt32, Weight: spec.weights[0], Expand: true},
		{Maximum: math.MaxInt32, Weight: spec.weights[1], Expand: true},
	}, int32(available-gap))
	if err != nil {
		return err
	}
	x := client.X
	for i, width := range widths {
		r := gfc.Rect{X: x, Y: client.Y, Width: width, Height: client.Height}
		n, err := s.selectorPanel(panel, spec.styles[i], r)
		if err != nil {
			return err
		}
		body.columns[i], body.rects[i] = n, r
		x += width + int32(gap)
	}
	return s.err
}

type selectorIllustration struct {
	path          string
	width, height int32
}

func (m *MainStart) ModSelector(page ChoicePage) ChoicePage {
	page.MapSelector = m
	page.primaryEvent = nativeModButtonName
	page.illustration = &selectorIllustration{"Resource/Temp/temp_world.tga", 300, 300}
	return page
}

func (m *MainStart) selectorBody(s *scene, panel nodeRef, text string, detailsOnly bool, illustration *selectorIllustration) (selectorBody, error) {
	var body selectorBody
	text = strings.ToUpper(text)
	style, err := m.theme.SelectorTitle()
	if err != nil {
		return body, err
	}

	var area gfc.Rect
	body.title, area, err = s.pickerHeading(panel, text, style.MenuPanelHeading)
	if err != nil {
		return body, err
	}

	if err = m.splitSelector(s, panel, area, style.MenuPanelHeading, selectorSplit{style.Columns, [2]uint8{40, 60}}, &body); err != nil {
		return body, err
	}

	left := body.rects[0]
	body.listArea, err = menuBoxClient(style.Columns[0], left.Width, left.Height, [4]int{0, -1, -1, -1})
	if err != nil {
		return body, err
	}

	nameFont, err := s.w.titleFont(style.NameFace)
	if err != nil {
		return body, err
	}
	body.labelStyle = style.Label
	parent := body.columns[1]
	{
		col := body.rects[1]
		r, err := selectorBoxClient(style.Columns[1], col.Width, col.Height)
		if err != nil {
			return body, err
		}
		inset, _, off, err := style.Label.AttachmentBox(false)
		if err != nil {
			return body, err
		}
		height := int(nameFont.metrics.Height()) + inset[1] + inset[3]
		detailGap, err := style.Details.BoxSpacing(false)
		if err != nil {
			return body, err
		}
		var detailFont *titleFont
		var detailCaption theme.PanelTitleCaption
		if illustration != nil {
			gap, e := style.Columns[1].BoxSpacing(false)
			if e != nil {
				return body, e
			}

			normal, e := m.theme.SectionHeading()
			if e != nil {
				return body, e
			}
			face, e := s.w.titleFont(normal.Caption.Face)
			if e != nil {
				return body, e
			}
			dock, e := menuBoxInsets(style.Details, [4]int{-1, -1, -1, -1})
			if e != nil {
				return body, e
			}
			detailFont, detailCaption = face, normal.Caption
			natural := dock[1] + dock[3] + height + detailGap + int(face.metrics.Height()) + inset[1] + inset[3]
			available := int(r.Height) - natural - gap
			if gap < 0 || available < int(illustration.height) || r.Width < illustration.width {
				return body, fmt.Errorf("selector illustration does not fit %v", r)
			}
			view := gfc.Rect{X: r.X + (r.Width-illustration.width)/2, Y: r.Y + (int32(available)-illustration.height)/2, Width: illustration.width, Height: illustration.height}
			image := s.add(parent, "TextureRect")
			s.set(image, "set_expand_mode", 1)
			s.set(image, "set_mouse_filter", 2)
			s.place(image, view)
			if _, e = s.attachTexture(image, illustration.path); e != nil {
				return body, e
			}
			r.Y += int32(available + gap)
			r.Height = int32(natural)
		} else if !detailsOnly {

			gap, e := style.Columns[1].BoxSpacing(false)
			if e != nil {
				return body, e
			}
			_, border, e := previewFrame(m.theme)
			if e != nil {
				return body, e
			}
			width := int(r.Width) - border[0] - border[2]
			dock, err := menuBoxInsets(style.Details, [4]int{-1, -1, -1, -1})
			if err != nil {
				return body, err
			}
			editHeight, err := s.selectorEditHeight(m.theme)
			if err != nil {
				return body, err
			}
			detailHeight := dock[1] + dock[3] + height + detailGap + editHeight
			_, previewHeight := s.w.worldPreviewSize()
			imageHeight, err := selectorPreviewHeight(int(r.Height), int(previewHeight), gap, border[1]+border[3], detailHeight)
			if err != nil {
				return body, err
			}
			used := int(imageHeight) + border[1] + border[3] + gap
			if used >= int(r.Height) || width <= 0 {
				return body, fmt.Errorf("invalid WorldPicker allocation in %v", r)
			}
			view := gfc.Rect{X: r.X + int32(border[0]), Y: r.Y + int32(border[1]), Width: int32(width), Height: imageHeight}
			if body.preview, e = s.menuPreviewSurface(parent, m.theme, view, true); e != nil {
				return body, e
			}
			r.Y += int32(used)
			r.Height -= int32(used)
		}
		parent, err = s.selectorPanel(parent, style.Details, r)
		if err != nil {
			return body, err
		}
		body.details = parent
		client, err := selectorBoxClient(style.Details, r.Width, r.Height)
		if err != nil {
			return body, err
		}
		if int(client.Width) < inset[0]+inset[2] || detailGap < 0 || height+detailGap > int(client.Height) {
			return body, fmt.Errorf("selector details exceed panel %v", r)
		}
		body.nameArea = gfc.Rect{X: client.X + int32(inset[0]+off[0]), Y: client.Y + int32(inset[1]+off[1]), Width: client.Width - int32(inset[0]+inset[2]), Height: nameFont.metrics.Height()}
		body.textArea = client
		body.textArea.Y += int32(height + detailGap)
		body.textArea.Height -= int32(height + detailGap)
		if detailFont != nil {

			body.detailLabel = s.titleLabel(parent, &detailFont.face)
			s.titleColors(body.detailLabel, detailCaption)
			body.detailFont = detailFont
			body.detailArea = gfc.Rect{X: body.nameArea.X, Y: body.textArea.Y + int32(inset[1]+off[1]), Width: body.nameArea.Width, Height: detailFont.metrics.Height()}
			s.place(body.detailLabel, body.detailArea)
		}
	}
	body.name = s.titleLabel(parent, &nameFont.face)
	s.titleColors(body.name, style.Caption)

	return body, s.err
}

func selectorPreviewHeight(height, preview, spacing, border, details int) (int32, error) {
	if spacing < 0 || spacing > height || height > math.MaxInt32 ||
		border < 0 || border > math.MaxInt32-preview ||
		details < 0 || details > math.MaxInt32 {
		return 0, fmt.Errorf("WorldPicker VBox outside available space %d spacing %d border %d details %d", height, spacing, border, details)
	}
	image := int32(preview + border)
	parts, err := gfc.AllocateBoxAxis([]gfc.BoxMeasure{
		{Minimum: image, Preferred: image, Maximum: math.MaxInt32, Expand: true},
		{Minimum: int32(details), Preferred: int32(details), Maximum: math.MaxInt32, Expand: true},
	}, int32(height-spacing))
	if err != nil {
		return 0, err
	}
	return parts[0] - int32(border), nil
}

func (s *scene) selectorEditHeight(menu theme.MainStartTheme) (int, error) {
	edit, face, err := menu.MapDescription()
	if err != nil {
		return 0, err
	}

	return s.menuDocumentHeight(edit, face, 2)
}

func (s *scene) menuDocumentHeight(edit theme.Style, face theme.FontFace, lines uint32) (int, error) {
	metrics, err := edit.StaticEditMetrics()
	if err != nil {
		return 0, err
	}
	font, err := s.w.titleFont(face)
	if err != nil {
		return 0, err
	}
	ink, err := s.w.staticEditInkX(font)
	if err != nil {
		return 0, err
	}
	if lines > 0 {
		metrics.Lines = lines
	}
	editSize, _, err := metrics.Queries(ink, font.metrics.Height(), font.metrics.MaxWidth)
	if err != nil {
		return 0, err
	}
	return int(editSize[1]), nil
}
