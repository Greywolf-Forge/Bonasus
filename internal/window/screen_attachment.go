//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
	"math"
)

type screenAttachment struct {
	widget        gfc.ScreenWidget
	button        *attachedButtonContent
	buttonNatural [2]int
	node, content nodeRef
	natural       [2]int
	inset         [4]int
	floor, offset [2]int
	minimum       [2]int
	image, expand bool
}

func (a screenAttachment) preferred() (size [2]int, err error) {
	for axis := range 2 {
		n := int64(a.natural[axis]) + int64(a.inset[axis]) + int64(a.inset[axis+2])
		if n < 0 || n > math.MaxInt32 {
			return size, fmt.Errorf("attached control preferred extent outside GFC coordinates")
		}
		n = max(n, int64(a.floor[axis]))
		if n > math.MaxInt32 {
			return size, fmt.Errorf("attached control preferred floor outside GFC coordinates")
		}
		size[axis] = int(n)
	}
	return size, nil
}

type screenAttachmentBox struct {
	node     nodeRef
	client   gfc.Rect
	vertical bool
	scroll   bool
	bar      [2]int
	entries  []screenAttachment
}

func (s *scene) attachmentBox(parent nodeRef, screen uint64, w gfc.ScreenWidget, height int) *screenAttachmentBox {
	a := &screenAttachmentBox{node: parent, client: gfc.Rect{Width: w.Rect.Width, Height: w.Rect.Height}, vertical: w.Vertical}
	if w.Kind != "Panel" {
		return a
	}
	m, err := w.NamedStyle.PanelClientInsets(height)
	if err != nil {
		s.err = err
		return a
	}
	width := max(0, int(w.Rect.Width)-m[0]-m[2])
	h := max(0, int(w.Rect.Height)-m[1]-m[3])
	r := gfc.Rect{X: int32(m[0]), Y: int32(m[1]), Width: int32(width), Height: int32(h)}
	if w.Scroll {
		scroll := s.add(parent, "ScrollContainer")
		s.set(scroll, "set_force_pass_scroll_events", false)
		if w.Vertical {
			s.set(scroll, "set_horizontal_scroll_mode", 0)
		} else {
			s.set(scroll, "set_vertical_scroll_mode", 0)
		}
		s.place(scroll, r)
		s.trackScroll(scroll, screen, w, 0, 0)
		a.scroll = true
		a.node = s.add(scroll, "Control")
		s.set(a.node, "set_h_size_flags", 3)
		s.set(a.node, "set_v_size_flags", 3)
		s.set(a.node, "set_mouse_filter", 1)
	} else {
		a.node = s.add(parent, "Control")
		s.place(a.node, r)
		s.set(a.node, "set_clip_contents", true)

		s.set(a.node, "set_mouse_filter", 2)
	}
	a.client = gfc.Rect{Width: r.Width, Height: r.Height}
	return a
}

func (b *screenAttachmentBox) arrange() (rects []gfc.Rect, extent [2]int, err error) {
	axis := 0
	if b.vertical {
		axis = 1
	}
	cross := 1 - axis
	measures := make([]gfc.BoxMeasure, len(b.entries))
	expanding := false
	positions := make([][2]int, len(b.entries))
	for i, a := range b.entries {
		positions[i], err = a.preferred()
		if err != nil {
			return nil, extent, err
		}
		preferred := int32(positions[i][axis])
		measures[i] = gfc.BoxMeasure{Minimum: preferred, Preferred: preferred, Maximum: preferred}
		if a.expand {

			expanding = true
			measures[i].Minimum, measures[i].Maximum, measures[i].Expand = int32(a.minimum[axis]), math.MaxInt32, true
			if b.scroll && (a.widget.Kind == "Panel" || a.widget.Kind == "MultilineText") {

				extent[axis] += positions[i][axis]
				extent[cross] = max(extent[cross], positions[i][cross])
			}
		} else {
			extent[axis] += positions[i][axis]
			extent[cross] = max(extent[cross], positions[i][cross])
		}
		if extent[axis] > math.MaxInt32 {
			return nil, extent, fmt.Errorf("attached control sequence exceeds GFC coordinates")
		}
	}
	client := [2]int{int(b.client.Width), int(b.client.Height)}
	size := [2]int{max(client[0], extent[0]), max(client[1], extent[1])}
	if b.scroll && extent[axis] > client[axis] {
		size[cross] = max(extent[cross], client[cross]-b.bar[cross])
	}
	if expanding {
		allocated, err := gfc.AllocateBoxAxis(measures, int32(size[axis]))
		if err != nil {
			return nil, extent, err
		}
		for i, n := range allocated {
			positions[i][axis] = int(n)
		}
	}
	cursor := 0
	rects = make([]gfc.Rect, len(b.entries))
	for i := range b.entries {
		pos := [2]int{}
		outer := positions[i]
		pos[axis] = cursor

		if b.scroll && !expanding {
			pos[cross] = size[cross]/2 - extent[cross]/2
			outer[cross] = extent[cross]
		} else {
			outer[cross] = max(size[cross], b.entries[i].minimum[cross])
		}
		cursor += outer[axis]
		rects[i] = gfc.Rect{X: int32(pos[0]), Y: int32(pos[1]), Width: int32(outer[0]), Height: int32(outer[1])}
	}
	return rects, extent, nil
}

func (b *screenAttachmentBox) layout(s *scene, screen uint64, report *SceneReport, paint bool) {
	rects, extent, err := b.arrange()
	if err != nil {
		s.err = err
		return
	}
	if b.scroll {
		s.set(b.node, "set_custom_minimum_size", vec2{float32(extent[0]), float32(extent[1])})
	}
	for i, a := range b.entries {
		r := rects[i]
		s.place(a.node, r)
		if a.button != nil {
			if paint {
				v := a.widget
				v.Rect = gfc.Rect{Width: r.Width, Height: r.Height}
				if e := s.drawButtonSkinContent(a.node, screen, 0, v, report, a.button); e != nil {
					s.err = e
					return
				}
			}
			continue
		}
		outer := [2]int{int(r.Width), int(r.Height)}
		inner := [2]int{outer[0] - a.inset[0] - a.inset[2], outer[1] - a.inset[1] - a.inset[3]}
		x := a.inset[0] + a.offset[0]
		y := a.inset[1] + a.offset[1] + (inner[1]+1)/2 - (a.natural[1]+1)/2
		if a.image {
			x += (inner[0]+1)/2 - (a.natural[0]+1)/2
		}
		if paint && a.image && a.widget.NamedStyle.Name != "" {
			v := a.widget
			v.Rect = gfc.Rect{Width: int32(outer[0]), Height: int32(outer[1])}
			if e := s.drawButtonSkin(a.node, screen, 0, v, report); e != nil {
				s.err = e
				return
			}
			if a.content != nil {
				s.set(a.node, "move_child", a.content, -1)
			}
		}
		if a.content != nil {
			s.place(a.content, gfc.Rect{X: int32(x), Y: int32(y), Width: int32(a.natural[0]), Height: int32(a.natural[1])})
		}
	}
}
