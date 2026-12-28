//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type horizontalProgress struct {
	node, art                       nodeRef
	innerClip, innerImage, fillClip nodeRef
	style                           theme.Style
	size                            vec2
	active                          bool
	inner                           gfc.Rect
	lastFill                        int32
}

func (v *horizontalProgress) mount(s *scene, parent nodeRef, style theme.Style) error {
	v.style = style
	paint, err := style.HorizontalProgress(true, false)
	if err != nil {
		return err
	}
	v.node = s.add(parent, "Control")
	s.set(v.node, "set_mouse_filter", 2)
	s.set(v.node, "set_custom_minimum_size", vec2{float32(max(int(paint.Preferred[0]), paint.Margin[0]+paint.Margin[2])), float32(max(int(paint.Preferred[1]), paint.Margin[1]+paint.Margin[3]))})
	return s.err
}

func (v *horizontalProgress) paint(s *scene, value, maximum uint32) error {
	size := s.vector2(v.node, "get_size")
	if s.err != nil || size.X <= 0 || size.Y <= 0 {
		return s.err
	}
	active := s.integer(s.borrowedNode(v.node, "get_window"), "has_focus") != 0
	if v.art == nil || v.size != size || v.active != active {
		paint, err := v.style.HorizontalProgress(active, false)
		if err != nil {
			return err
		}
		full := gfc.Rect{Width: int32(size.X), Height: int32(size.Y)}
		m := paint.Margin
		inner := gfc.Rect{X: int32(m[0]), Y: int32(m[1]), Width: full.Width - int32(m[0]+m[2]), Height: full.Height - int32(m[1]+m[3])}
		if inner.Width <= 0 || inner.Height <= 0 {
			return fmt.Errorf("Progress margin exceeds allocated client %v", full)
		}
		next := s.add(v.node, "Control")
		s.set(next, "set_mouse_filter", 2)
		var clip, img, fill nodeRef
		for i, material := range [][]theme.PanelLayer{paint.Track, paint.Inner, paint.Fill, paint.Border} {
			part := full
			parent := next
			if i == 1 || i == 2 {
				part = inner
				parent = s.add(next, "Control")
				s.set(parent, "set_mouse_filter", 2)
				s.set(parent, "set_clip_contents", true)
				if i == 1 {
					clip = parent
				} else {
					fill = parent
				}
			}
			plans, why, err := s.planLayers(material, int(part.Width), int(part.Height), 0)
			if err == nil && why != "" {
				err = fmt.Errorf("Progress bitmap: %s", why)
			}
			if err == nil {
				var image nodeRef
				image, err = s.paintLayers(parent, plans, &SceneReport{})
				if i == 1 {
					img = image
				}
			}
			if err != nil || s.err != nil {
				s.w.destroySceneNode(next)
				if err != nil {
					return err
				}
				return s.err
			}
		}
		if v.art != nil {
			s.w.destroySceneNode(v.art)
		}
		v.art, v.innerClip, v.innerImage, v.fillClip = next, clip, img, fill
		v.inner, v.size, v.active = inner, size, active
		v.lastFill = -1
	}
	var filled int32
	switch {
	case value > maximum:
		return fmt.Errorf("Progress value exceeds range")
	case value == 0:
	case value == maximum:
		filled = v.inner.Width
	default:

		filled = min(v.inner.Width, int32(float32(v.inner.Width)*(float32(value)/float32(maximum)))+1)
	}
	if v.lastFill == filled {
		return s.err
	}
	v.lastFill = filled
	s.place(v.fillClip, gfc.Rect{X: v.inner.X, Y: v.inner.Y, Width: filled, Height: v.inner.Height})
	s.place(v.innerClip, gfc.Rect{X: v.inner.X + filled, Y: v.inner.Y, Width: v.inner.Width - filled, Height: v.inner.Height})
	s.set(v.innerImage, "set_position", vec2{-float32(filled), 0})
	return s.err
}
