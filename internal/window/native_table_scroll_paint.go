//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pointer.h"
#include "texture.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

func (b *nativeTableScroll) paint(active bool, hover nodeRef) error {
	if !b.live() || !b.input || !b.ready || !b.visible {
		return nil
	}
	if b.painting || b.refreshing {
		return errors.New("reentrant passive Scroll paint")
	}
	b.painting = true
	defer func() { b.painting = false }()
	w := b.table.window
	enabled := b.enabled()
	return b.table.view.scrollState.effects(func(s *scene) error {
		s.retainChild = b.retain
		for end, arrow := range b.arrows {
			state := "Default"
			if !active {
				state = "Winoff"
				if !enabled {
					state = "WinoffDisable"
				}
			} else if !enabled {
				state = "Disable"
			} else if hover == arrow.node {
				state = "Rollover"
				if p := w.staticArrowPress; p != nil && p.table == b && p.end == end {
					state = "Press"
				}
			}
			b.arrowState[end] = state
			arrow.skin.show(s, state)
		}
		if !s.checkNativeGuard() {
			return s.err
		}
		m := b.middle
		hoverGrip := m.grip != nil && hover == m.grip
		p := w.staticScrollPress
		ours := p != nil && p.table == b
		if !ours || p.drag != nil {
			over := m.ownsHover(hover)
			point := int32(0)
			if over {
				var xy [2]C.float
				var hit C.int
				var failure C.x5_win_error
				if C.x5_ground_hover(w.native, unsafe.Pointer(hover), &hit, &xy[0], &failure) == 0 {
					return errors.New(C.GoString(&failure.text[0]))
				}
				if hit != 0 {
					var err error
					point, _, err = scrollPoint(1, float32(xy[0]), float32(xy[1]))
					if err != nil {
						return err
					}
					if hoverGrip {
						point += b.rangeState.Pixel
					}
				} else {
					over = false
				}
			}
			b.scrollHover(over, point)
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
			if ours && p.drag != nil && (b.metrics.BarMiddle[1].GripTrackedPress || hoverGrip) {
				grip = "Press"
			} else if hoverGrip {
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
		return m.place(s, 1, b.metrics.Scroll[0], b.geometry, b.rangeState, names, grip)
	})
}

func (b *nativeTableScroll) refreshStates(fallback string, disabled, active bool) ([3]string, string, [2]string) {
	names := [3]string{fallback, fallback, fallback}
	grip := fallback
	arrows := [2]string{fallback, fallback}
	if b.input && !disabled && active {
		if b.gripState != "" {
			names, grip = b.shaftState, b.gripState
		}
		for i := range arrows {
			if b.arrowState[i] != "" {
				arrows[i] = b.arrowState[i]
			}
		}
	}
	return names, grip, arrows
}

func (b *nativeTableScroll) heldPage(p *staticEditScrollPress) error {
	if !p.pageActive {
		return nil
	}
	if !b.pageTickEligible(p) {
		p.pageActive = false
		return nil
	}
	command := uint32(3)
	if p.forward {
		command = 4
	}
	return b.command(command, 1)
}
