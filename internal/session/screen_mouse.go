//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/gamecore"
	"unsafe"
)

type ScreenMouse uint8

const (
	ScreenOverPlot ScreenMouse = iota
	ScreenLeftDown
	ScreenRightDown
)

func RefreshMousePlot(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	return h.applyMousePlot(p, h.currentHover())
}
func (h *services) mouseCoordinates(p gamecore.Provider) (int, int, error) {
	x, y, e := h.plotCoordinates(p, true)
	return int(x), int(y), e
}

func (h *services) applyMousePlot(p gamecore.Provider, s *GroundHover) error {
	st := &h.pointer
	if s == nil || st.mouseCallback || s == st.mouseProjection {
		return nil
	}
	st.mouseProjection = s
	var next unsafe.Pointer
	if s.Active {
		hit, e := h.pickHover(p, s)
		if e != nil {
			return e
		}
		if hit == nil {
			return nil
		}
		next = hit
	}
	return h.setMousePlot(next)
}

func (h *services) setMousePlot(next unsafe.Pointer) error {
	st := &h.pointer
	if next == st.mousePlot {
		return nil
	}
	st.mousePlot = next
	h.setDirty(16, true)
	if h.screenMouse != nil {
		st.mouseCallback = true
		defer func() { st.mouseCallback = false }()
		if _, e := h.screenMouse(ScreenOverPlot, false, false, false); e != nil {
			return e
		}
	}
	h.setDirty(26, true)
	return nil
}
