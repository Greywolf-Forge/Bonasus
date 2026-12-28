//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"fmt"
)

type scrollMiddleVisual struct {
	node, grip          nodeRef
	rect, gripRect      gfc.Rect
	placed, gripPresent bool
	keepGrip            bool
	shaft               [3]resizeSkin
	gripSkin            resizeSkin
	style               theme.ScrollMiddle
	retireGrip          func(*scene, nodeRef) error
}

func (m *scrollMiddleVisual) ownsHover(hover nodeRef) bool {
	return hover != nil && (hover == m.node || hover == m.grip)
}

func (s *scene) newScrollMiddle(parent nodeRef, axis int, cross int32, style theme.ScrollMiddle, geometry gfc.ScrollGeometry, mouseFilter int) (*scrollMiddleVisual, error) {
	m := &scrollMiddleVisual{node: s.add(parent, "Control"), style: style}
	s.set(m.node, "set_mouse_filter", mouseFilter)
	s.set(m.node, "set_focus_mode", 0)
	initial := scrollAxisRect(axis, 0, 0, cross)
	prefix := "H"
	if axis == 1 {
		prefix = "V"
	}
	for i := range m.shaft {
		skin, err := s.newResizeSkin(m.node, initial, axis, func(state string) ([]theme.PanelLayer, error) {
			return style.Style.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Scroll_Skin_" + prefix + "Shaft_" + state)
		})
		if err != nil {
			return nil, err
		}
		m.shaft[i] = skin
	}
	if geometry.GripPresent {
		if err := m.createGrip(s, axis, cross, geometry.Grip, mouseFilter); err != nil {
			return nil, err
		}
	}
	return m, s.err
}

func (m *scrollMiddleVisual) createGrip(s *scene, axis int, cross, length int32, mouseFilter int) error {
	m.grip = s.add(m.node, "Control")
	s.set(m.grip, "set_mouse_filter", mouseFilter)
	s.set(m.grip, "set_focus_mode", 0)
	backgrounds, err := m.style.GripStyle.ButtonBackgrounds()
	if err != nil {
		return err
	}
	m.gripSkin, err = s.newResizeSkin(m.grip, scrollAxisRect(axis, 0, length, cross), axis,
		func(state string) ([]theme.PanelLayer, error) { return backgrounds.Resolve(state, state == "Rollover") })
	m.gripRect = gfc.Rect{}
	return err
}

func (m *scrollMiddleVisual) place(s *scene, axis int, cross int32, g gfc.ScrollGeometry, r gfc.ScrollRange, shaft [3]string, grip string) error {
	if m == nil || s.err != nil {
		return s.err
	}
	place := func(node nodeRef, rect gfc.Rect, old *gfc.Rect) {
		if !m.placed || rect.X != old.X || rect.Y != old.Y {
			s.set(node, "set_position", vec2{float32(rect.X), float32(rect.Y)})
		}
		if !m.placed || rect.Width != old.Width || rect.Height != old.Height {
			s.set(node, "set_size", vec2{float32(rect.Width), float32(rect.Height)})
		}
		if s.checkNativeGuard() {
			*old = rect
		}
	}
	place(m.node, scrollAxisRect(axis, g.Start, g.Track, cross), &m.rect)
	if !s.checkNativeGuard() {
		return s.err
	}
	newGrip := false
	if m.keepGrip {
		if !m.placed || g.GripPresent != m.gripPresent {
			s.set(m.grip, "set_visible", g.GripPresent)
		}
	} else if g.GripPresent && m.grip == nil {

		if err := m.createGrip(s, axis, cross, g.Grip, 2); err != nil {
			return err
		}
		newGrip = true
	} else if !g.GripPresent && m.grip != nil {
		if m.retireGrip == nil {
			return fmt.Errorf("Scroll owner has no Grip retirement adapter")
		}
		node := m.grip
		m.grip, m.gripSkin, m.gripRect = nil, resizeSkin{}, gfc.Rect{}
		if err := m.retireGrip(s, node); err != nil {
			return err
		}
	}
	if g.GripPresent {
		if newGrip {
			s.place(m.grip, scrollAxisRect(axis, r.Pixel, g.Grip, cross))
			if !s.checkNativeGuard() {
				return s.err
			}
			m.gripRect = scrollAxisRect(axis, r.Pixel, g.Grip, cross)
		} else {
			place(m.grip, scrollAxisRect(axis, r.Pixel, g.Grip, cross), &m.gripRect)
		}
	}
	pixel, length := r.Pixel, g.Grip
	if !g.GripPresent {

		pixel, length = m.style.Inset[0], 0
	}
	rects := [3]gfc.Rect{
		scrollAxisRect(axis, 0, pixel, cross),
		scrollAxisRect(axis, pixel, length, cross),

		scrollAxisRect(axis, pixel+length, g.Track-pixel-length+1, cross),
	}
	for i, rect := range rects {

		if i == 0 && pixel <= 0 || i == 2 && pixel+length > g.Track {
			if active := m.shaft[i].active; active != nil {
				s.set(active.root, "set_visible", false)
				if !s.checkNativeGuard() {
					return s.err
				}
				m.shaft[i].active = nil
			}
			continue
		}
		name := shaft[i]
		if name == "" {
			name = "Default"
		}
		if err := m.shaft[i].show(s, name, rect); err != nil {
			return err
		}
	}
	if g.GripPresent {
		if grip == "" {
			grip = "Default"
		}
		if err := m.gripSkin.show(s, grip, scrollAxisRect(axis, 0, g.Grip, cross)); err != nil {
			return err
		}
	}
	if !s.checkNativeGuard() {
		return s.err
	}
	m.placed, m.gripPresent = true, g.GripPresent
	return s.err
}
