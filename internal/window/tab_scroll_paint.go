//go:build libgodot && linux && amd64 && cgo

package window

import "slices"

func (w *Window) hidePopupBar(c *tabScrollClient) {
	if c == nil {
		return
	}
	c.presence.Vertical = false
	if p := w.staticArrowPress; p != nil && p.panel != nil && p.panel.client == c {
		w.staticArrowPress = nil
	}
	if p := w.staticScrollPress; p != nil && p.panel != nil && p.panel.client == c {
		w.staticScrollPress = nil
	}
	w.popupBars = slices.DeleteFunc(w.popupBars, func(v *tabScrollClient) bool { return v == c })
}

func (w *Window) livePopupBars() []*tabScrollClient {
	for i := len(w.popupBars) - 1; i >= 0; i-- {
		c := w.popupBars[i]
		if c.current() == nil || !c.presence.Vertical {
			w.hidePopupBar(c)
		}
	}
	return w.popupBars
}

func (w *Window) currentTabScrollBars() []*tabScrollBar {
	var bars []*tabScrollBar
	for _, c := range w.livePopupBars() {
		bars = append(bars, c.presentation[1])
	}
	if t := w.menuScrollOwner; t.alive() {
		for _, v := range t.menuScrolls {
			if c := v.client; c.popup == nil && c.current() == t && c.configured {
				for _, b := range c.presentation {
					if b != nil {
						bars = append(bars, b)
					}
				}
			}
		}
	}
	t := w.gui
	if !t.alive() {
		return bars
	}
	for _, owner := range []*DialogTree{t, t.popup} {
		if owner.alive() {
			for _, v := range owner.screenScrolls {
				if c := v.client; c.current() == owner && c.configured {
					for _, b := range c.presentation {
						if b != nil {
							bars = append(bars, b)
						}
					}
				}
			}
		}
	}
	for _, list := range t.textListScrolls {
		if c := list.client; c.current() == t && c.configured {
			bars = append(bars, c.presentation[1])
		}
	}
	if t.tabMount == nil {
		return bars
	}
	for _, v := range t.tabMount.sourceScrolls {
		c := v.client
		if c == nil || c.current() != t {
			continue
		}
		for _, b := range c.presentation {
			if b != nil {
				bars = append(bars, b)
			}
		}
	}
	return bars
}

func (b *tabScrollBar) hoverAt(hover nodeRef) (kind int, point int32, err error) {
	if hover != b.hit {
		return 0, 0, nil
	}
	s := b.client.scene()
	xy := s.vector2(b.hit, "get_local_mouse_position")
	if s.err != nil {
		return 0, 0, s.err
	}
	point, cross, err := scrollPoint(b.axis, xy.X, xy.Y)
	if err != nil {
		return 0, 0, err
	}
	return b.hitPart(point, cross), point - b.geometry.Start, nil
}

func (b *tabScrollBar) paint(active bool, hover nodeRef) error {
	c := b.client
	if c.current() == nil || !b.visible || !b.ready {
		return nil
	}
	kind, point, err := b.hoverAt(hover)
	if err != nil {
		return err
	}
	s := c.scene()
	enabled := b.enabled()
	if b.axis == 0 && c.corner != nil && c.presence.Vertical {
		name := "Default"
		if !enabled || !c.presentation[1].enabled() {
			name = "Disable"
		}
		if !active {
			if name == "Default" {
				name = "Winoff"
			} else {
				name = "WinoffDisable"
			}
		}
		c.cornerSkin.show(&s, name)
	}
	w := c.window
	for end, a := range b.arrows {
		if a == nil {
			continue
		}
		state := "Default"
		if !active {
			state = "Winoff"
			if !enabled {
				state = "WinoffDisable"
			}
		} else if !enabled {
			state = "Disable"
		} else if kind == 1+end {
			state = "Rollover"
			if p := w.staticArrowPress; p != nil && p.panel == b && p.end == end {
				state = "Press"
			}
		}
		b.arrowState[end] = state
		a.skin.show(&s, state)
	}
	p := w.staticScrollPress
	ours := p != nil && p.panel == b
	if !ours || p.drag != nil {
		b.scrollHover(kind == 3 || kind == 4, point)
	}
	names := [3]string{"Default", "Default", "Default"}
	grip := "Default"
	if !enabled {
		names = [3]string{"Disable", "Disable", "Disable"}
		grip = "Disable"
	} else {
		if ours && p.drag == nil && p.pageActive {
			i := 0
			if p.forward {
				i = 2
			}
			names[i] = "Press"
		} else if b.hoverSide >= 0 {
			i := 0
			if b.hoverSide == 1 {
				i = 2
			}
			names[i] = "Rollover"
		}
		if ours && p.drag != nil && (c.metrics.Bars.BarMiddle[b.axis].GripTrackedPress || kind == 4) {
			grip = "Press"
		} else if kind == 4 {
			grip = "Rollover"
		}
	}
	if !active {
		off := func(name string) string {
			if name == "Default" {
				return "Winoff"
			}
			return "Winoff" + name
		}
		for i := range names {
			names[i] = off(names[i])
		}
		grip = off(grip)
	}
	b.shaftState, b.gripState = names, grip
	return b.middle.place(&s, b.axis, c.metrics.Bars.Scroll[1-b.axis], b.geometry, b.rangeState, names, grip)
}
