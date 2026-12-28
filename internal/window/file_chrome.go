//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "font.h"
#include "texture.h"
*/
import "C"
import (
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

func (s *scene) filePaint(parent nodeRef, r gfc.Rect, layers []theme.PanelLayer) (nodeRef, error) {
	plans, why, err := s.planLayers(layers, int(r.Width), int(r.Height), 0)
	if err != nil {
		return nil, err
	}
	if why != "" {
		return nil, fmt.Errorf("file chooser paint: %s", why)
	}
	group, err := s.paintLayers(parent, plans, &s.tree.report)
	if err != nil {
		return nil, err
	}
	s.place(group, r)
	return group, s.err
}
func (s *scene) fileFont(n nodeRef, face theme.FontFace) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	f, err := s.w.titleFont(face)
	if err != nil {
		return err
	}
	s.set(n, "add_theme_font_override", "font", nodeRef(C.x5_font_ref(s.w.native, f.face.resource)))
	s.set(n, "add_theme_font_size_override", "font_size", face.Size)
	if face.Alpha {
		s.set(n, "set_texture_filter", 1)
	}
	return s.err
}

func (s *scene) styledLabel(parent nodeRef, r gfc.Rect, text string, face theme.FontFace, align int, colors theme.PanelTitleCaption) error {
	_, err := s.styledLabelNode(parent, r, text, face, align, colors)
	return err
}
func (s *scene) styledLabelNode(parent nodeRef, r gfc.Rect, text string, face theme.FontFace, align int, colors theme.PanelTitleCaption) (nodeRef, error) {
	n := s.add(parent, "Label")
	s.set(n, "set_text", text)
	s.set(n, "set_mouse_filter", 2)
	s.set(n, "set_clip_text", true)
	s.set(n, "set_vertical_alignment", 1)
	s.set(n, "set_horizontal_alignment", align)
	if err := s.fileFont(n, face); err != nil {
		return n, err
	}
	s.styledLabelColors(n, colors)
	s.place(n, r)
	return n, s.err
}

func (m *fileModal) drawFrame(s *scene, panel nodeRef, width, height int32) (gfc.ChooserFrame, error) {
	world := m.prompt.Mode != gfc.MenuLoad
	full := gfc.Rect{Width: width, Height: height}
	var frame gfc.ChooserFrame
	if !world {
		f, err := m.w.titleFont(m.styles.MainTitle)
		if err != nil {
			return frame, err
		}
		frame, err = gfc.MainChooserFrame(full, f.metrics.Height())
		if err != nil {
			return frame, err
		}
		body, e := m.styles.Main.Panel("Default")
		if e != nil {
			return frame, e
		}
		if _, e = s.filePaint(panel, full, body.Layers); e != nil {
			return frame, e
		}
		face, e := m.styles.Label.TitleCaption("Default")
		if e != nil {
			return frame, e
		}
		return frame, s.styledLabel(panel, frame.TitleArea, m.prompt.Text.Title, m.styles.MainTitle, 1, face)
	}
	skin, err := m.styles.Window.TitledWindowPaint(m.maximized)
	if err != nil {
		return frame, err
	}
	items, err := skin.ChooserTitleMetrics()
	if err != nil {
		return frame, err
	}
	folder, _, _, e := m.prompt.Styles.ChooserIcons()
	if e != nil {
		return frame, e
	}
	tex, e := s.w.themeImage(folder)
	if e != nil {
		return frame, e
	}
	tw, th := int(tex.info.Width), int(tex.info.Height)
	if folder.Columns <= 0 || folder.Rows <= 0 || tw%folder.Columns != 0 || th%folder.Rows != 0 {
		return frame, fmt.Errorf("invalid title image grid for %s", folder.Path)
	}
	frame, err = gfc.WorldChooserFrame(full, skin, items, int32(tw/folder.Columns), int32(th/folder.Rows))
	if err != nil {
		return frame, err
	}
	if e = s.paintTitledWindow(panel, skin, width, height, frame.Client); e != nil {
		return frame, e
	}
	if _, e = s.filePaint(panel, frame.Image, []theme.PanelLayer{folder}); e != nil {
		return frame, e
	}
	if e = s.paintWindowTitle(panel, frame.TitleArea, m.prompt.Text.Title, skin.Label); e != nil {
		return frame, e
	}
	for _, action := range []struct {
		r   gfc.Rect
		sty theme.Style
		fn  func()
	}{
		{frame.Close, skin.Close, func() { m.finish("") }}, {frame.MaxRestore, skin.MaxRestore, func() { m.maximized = !m.maximized; m.dirty = true }},
	} {
		n, e := s.titleButton(panel, action.sty, action.r)
		if e != nil {
			return frame, e
		}
		m.bind(s, n, "pressed", false, func(string) { m.deferAction(action.fn) })
	}
	return frame, s.err
}

func (m *fileModal) drawFields(s *scene, panel nodeRef, b gfc.ChooserFields) error {
	text := m.prompt.Text
	path, name, kind := text.FieldCaptions()
	style, err := m.styles.Label.TitleCaption("Default")
	if err != nil {
		return err
	}
	for _, v := range []struct {
		text string
		r    gfc.Rect
	}{{path, b.PathLabel}, {name, b.NameLabel}, {kind, b.TypeLabel}} {
		if err = s.styledLabel(panel, v.r, v.text, style.Face, 0, style); err != nil {
			return err
		}
	}
	field := func(r gfc.Rect, value string) (nodeRef, error) {
		n := s.add(panel, "LineEdit")
		if err := s.standardEdit(n, m.styles.Edit, m.styles.EditFace); err != nil {
			return nil, err
		}
		s.set(n, "set_text", value)
		s.place(n, r)
		return n, s.err
	}
	m.path, err = field(b.PathEdit, m.folderText())
	if err != nil {
		return err
	}
	m.name, err = field(b.NameEdit, m.selected)
	if err != nil {
		return err
	}
	m.bind(s, m.path, "text_submitted", true, func(v string) { m.deferAction(func() { m.navigate(m.prompt.Folders.Typed(v)) }) })
	m.bind(s, m.name, "text_submitted", true, func(v string) { m.deferAction(func() { m.choose(v) }) })
	m.bind(s, m.name, "text_changed", true, func(v string) {
		m.selected = v
		s.set(m.confirm, "set_disabled", v == "")
		if s.err != nil {
			m.failure = s.err
		}
	})
	button := func(r gfc.Rect, word string, use func()) (nodeRef, error) {
		n := s.add(panel, "Button")
		s.place(n, r)
		s.set(n, "set_text", word)
		face, _, e := m.styles.Button.FormButtonSize()
		if e != nil {
			return nil, e
		}
		if e = s.fileFont(n, face); e != nil {
			return nil, e
		}
		if e = s.flowButton(n, n, m.styles.Button, word, nil); e != nil {
			return nil, e
		}
		m.bind(s, n, "pressed", false, func(string) { m.deferAction(use) })
		return n, s.err
	}
	m.confirm, err = button(b.OK, text.Confirm, func() { m.choose(m.selected) })
	if err != nil {
		return err
	}
	s.set(m.confirm, "set_disabled", m.selected == "")
	if _, err = button(b.Cancel, text.Cancel, func() { m.finish("") }); err != nil {
		return err
	}
	filter := s.add(panel, "Button")
	s.place(filter, b.Filter)

	s.set(filter, "set_disabled", true)
	face, err := s.newComboFace(filter, m.styles.Combo, true, [2]int32{b.Filter.Width, b.Filter.Height}, nil)
	if err != nil {
		return err
	}
	s.set(face.caption, "set_text", text.Filter)
	s.set(filter, "set_accessibility_name", text.Filter)
	return s.err
}

func (s *scene) styledLabelColors(n nodeRef, colors theme.PanelTitleCaption) {
	color := func(c [4]uint8) rgba {
		return rgba{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255, float32(c[3]) / 255}
	}
	s.set(n, "add_theme_color_override", "font_color", color(colors.Foreground))
	if colors.ShadowDraw {
		s.set(n, "add_theme_color_override", "font_shadow_color", color(colors.Shadow))
		s.set(n, "add_theme_constant_override", "shadow_offset_x", 1)
		s.set(n, "add_theme_constant_override", "shadow_offset_y", 1)
	} else {
		s.set(n, "add_theme_color_override", "font_shadow_color", rgba{})
	}
}

func (s *scene) paintWindowTitle(panel nodeRef, bounds gfc.Rect, text string, style theme.Style) error {
	clip := s.add(panel, "Control")
	s.set(clip, "set_mouse_filter", 2)
	s.set(clip, "set_clip_contents", true)
	s.place(clip, bounds)
	frame := s.add(clip, "Control")
	s.set(frame, "set_mouse_filter", 2)
	s.set(frame, "set_anchors_and_offsets_preset", 15)
	l := tabLabel{frame: frame, caption: s.add(frame, "RichTextLabel"), titleBar: true, text: text, style: style}
	l.paint(s)
	return l.refreshTitle(s, float32(bounds.Width))
}

func (s *scene) paintTitledWindow(panel nodeRef, skin theme.TitledWindowPaint, width, height int32, client gfc.Rect) error {
	barH := int32(skin.BarHeight)
	for _, v := range []struct {
		r      gfc.Rect
		layers []theme.PanelLayer
	}{
		{client, skin.Inner}, {gfc.Rect{Y: barH, Width: width, Height: height - barH}, skin.Frame}, {gfc.Rect{Width: width, Height: barH}, skin.Bar},
	} {
		if _, e := s.filePaint(panel, v.r, v.layers); e != nil {
			return e
		}
	}
	return s.err
}

func (s *scene) titleButton(parent nodeRef, style theme.Style, r gfc.Rect) (nodeRef, error) {
	n := s.add(parent, "Button")
	s.place(n, r)
	s.set(n, "set_focus_mode", 0)
	item := gfc.ScreenWidget{Name: style.Name, Kind: "ArtButton", NamedStyle: style, Rect: gfc.Rect{Width: r.Width, Height: r.Height}}
	return n, s.drawButtonSkin(n, 0, 0, item, &s.tree.report)
}
